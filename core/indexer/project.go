package indexer

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/jackc/pgx/v5"

	"github.com/UranusLin/errand-pay/core/store"
)

func bigInt(n int64) *big.Int { return big.NewInt(n) }

// Order statuses as stored in orders.status.
const (
	orderCreated   = "created"
	orderFulfilled = "fulfilled"
	orderReleased  = "released"
	orderDisputed  = "disputed"
	orderRefunded  = "refunded"
)

type taskKey struct {
	vault common.Address
	task  common.Hash
}

// projector applies one batch's logs inside a DB transaction. Projections are
// only applied for events that were not stored before, so re-processing a range
// (cursor reset, crash recovery) changes nothing.
type projector struct {
	ctx context.Context
	tx  pgx.Tx
	i   *Indexer

	rules map[common.Address]bool // vaults whose rules() must be re-read
	tasks map[taskKey]bool        // tasks whose getTask() must be re-read
}

func newProjector(ctx context.Context, tx pgx.Tx, i *Indexer) *projector {
	return &projector{ctx: ctx, tx: tx, i: i, rules: map[common.Address]bool{}, tasks: map[taskKey]bool{}}
}

func (p *projector) kindOf(a common.Address) kind {
	dep := p.i.c.Dep
	switch a {
	case dep.Factory:
		return kindFactory
	case dep.Escrow:
		return kindEscrow
	case dep.PaymentChannel:
		return kindChannel
	default:
		return kindVault
	}
}

func (p *projector) exec(sql string, args ...any) error {
	if _, err := p.tx.Exec(p.ctx, sql, args...); err != nil {
		return fmt.Errorf("project: %w", err)
	}
	return nil
}

// optAddr scans a nullable single-column bytea query into an address.
func (p *projector) optAddr(sql string, args ...any) (*common.Address, error) {
	var b []byte
	err := p.tx.QueryRow(p.ctx, sql, args...).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && b == nil) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("project lookup: %w", err)
	}
	a := common.BytesToAddress(b)
	return &a, nil
}

func (p *projector) isVault(a common.Address) (bool, error) {
	var ok bool
	if err := p.tx.QueryRow(p.ctx, `SELECT EXISTS (SELECT 1 FROM vaults WHERE address = $1)`, a.Bytes()).Scan(&ok); err != nil {
		return false, fmt.Errorf("project lookup: %w", err)
	}
	return ok, nil
}

// attribute returns the vault an event belongs to, if any.
func (p *projector) attribute(k kind, lg types.Log, d decoded) (*common.Address, error) {
	switch k {
	case kindVault:
		a := lg.Address
		return &a, nil
	case kindFactory:
		if d.name == "VaultCreated" {
			v := d.addr("vault")
			return &v, nil
		}
	case kindEscrow:
		if d.name == "OrderCreated" {
			buyer := d.addr("buyer")
			if ok, err := p.isVault(buyer); err != nil || !ok {
				return nil, err
			}
			return &buyer, nil
		}
		if d.name != unknownEvent {
			return p.optAddr(`SELECT buyer FROM orders WHERE order_key = $1`, d.hash("orderKey").Bytes())
		}
	case kindChannel:
		if d.name == "Opened" {
			payer := d.addr("payer")
			if ok, err := p.isVault(payer); err != nil || !ok {
				return nil, err
			}
			return &payer, nil
		}
		if d.name != unknownEvent {
			return p.optAddr(`SELECT vault FROM channels WHERE channel_id = $1`, d.hash("channelId").Bytes())
		}
	}
	return nil, nil
}

// apply stores one log and, when it is new, applies its projection.
func (p *projector) apply(lg types.Log, blockTime time.Time) (store.Event, bool, error) {
	k := p.kindOf(lg.Address)
	d := p.dec().decode(k, lg)
	vault, err := p.attribute(k, lg, d)
	if err != nil {
		return store.Event{}, false, err
	}
	var vb []byte
	if vault != nil {
		vb = vault.Bytes()
	}
	tag, err := p.tx.Exec(p.ctx, `
		INSERT INTO events (tx_hash, log_index, block, block_time, address, vault, name, payload)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (tx_hash, log_index) DO NOTHING`,
		lg.TxHash.Bytes(), int32(lg.Index), int64(lg.BlockNumber), blockTime, lg.Address.Bytes(), vb, d.name, []byte(d.payload))
	if err != nil {
		return store.Event{}, false, fmt.Errorf("insert event: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return store.Event{}, false, nil
	}
	ev := store.Event{
		Block: lg.BlockNumber, LogIndex: lg.Index, TxHash: lg.TxHash, BlockTime: blockTime,
		Address: lg.Address, Vault: vault, Name: d.name, Payload: d.payload,
	}
	if err := p.project(k, lg, d, ev); err != nil {
		return store.Event{}, false, fmt.Errorf("%s at block %d log %d: %w", d.name, lg.BlockNumber, lg.Index, err)
	}
	return ev, true, nil
}

func (p *projector) dec() *decoder { return p.i.dec }

func (p *projector) touchTask(vault common.Address, task common.Hash) {
	p.tasks[taskKey{vault, task}] = true
}

func (p *projector) project(k kind, lg types.Log, d decoded, ev store.Event) error {
	switch k {
	case kindFactory:
		return p.factory(lg, d)
	case kindVault:
		return p.vault(lg.Address, d)
	case kindEscrow:
		return p.escrow(d)
	default:
		return p.channel(d, ev)
	}
}

func (p *projector) factory(lg types.Log, d decoded) error {
	if d.name != "VaultCreated" {
		return nil
	}
	v := d.addr("vault")
	// Rules start at zero and are filled from rules() in refresh.
	if err := p.exec(`
		INSERT INTO vaults (address, owner, created_block) VALUES ($1, $2, $3)
		ON CONFLICT (address) DO NOTHING`, v.Bytes(), d.addr("owner").Bytes(), int64(lg.BlockNumber)); err != nil {
		return err
	}
	p.rules[v] = true
	return nil
}

func (p *projector) vault(v common.Address, d decoded) error {
	switch d.name {
	case "RulesUpdated", "Paused":
		p.rules[v] = true
	case "PayeeSet":
		return p.exec(`
			INSERT INTO payees (vault, payee, allowed) VALUES ($1, $2, $3)
			ON CONFLICT (vault, payee) DO UPDATE SET allowed = EXCLUDED.allowed`,
			v.Bytes(), d.addr("payee").Bytes(), d.args["allowed"])
	case "TaskCreated":
		id := d.hash("taskId")
		p.touchTask(v, id)
		return p.exec(`
			INSERT INTO tasks (vault, task_id, session_key, budget, expiry, intent_hash, status)
			VALUES ($1, $2, $3, $4::text::numeric, $5, $6, 'open')
			ON CONFLICT (vault, task_id) DO NOTHING`,
			v.Bytes(), id.Bytes(), d.addr("sessionKey").Bytes(), d.num("budget"), d.u64("expiry"), d.hash("intentHash").Bytes())
	case "TaskClosed":
		id := d.hash("taskId")
		p.touchTask(v, id)
		return p.exec(`UPDATE tasks SET status = 'closed', spent = $3::text::numeric WHERE vault = $1 AND task_id = $2`,
			v.Bytes(), id.Bytes(), d.num("spent"))
	case "TaskRevoked":
		id := d.hash("taskId")
		p.touchTask(v, id)
		return p.exec(`UPDATE tasks SET status = 'revoked' WHERE vault = $1 AND task_id = $2`, v.Bytes(), id.Bytes())
	case "ChannelOpened":
		id := d.hash("taskId")
		p.touchTask(v, id)
		return p.exec(`UPDATE channels SET vault = $2, task_id = $3 WHERE channel_id = $1`,
			d.hash("channelId").Bytes(), v.Bytes(), id.Bytes())
	case "HotFunded":
		p.touchTask(v, d.hash("taskId"))
	case "ApprovalRequested":
		id := d.hash("taskId")
		p.touchTask(v, id)
		return p.exec(`
			INSERT INTO approvals (vault, id, task_id, order_id, merchant, amount, status)
			VALUES ($1, $2::text::bigint, $3, $4, $5, $6::text::numeric, 1)
			ON CONFLICT (vault, id) DO NOTHING`,
			v.Bytes(), d.num("id"), id.Bytes(), d.hash("orderId").Bytes(), d.addr("merchant").Bytes(), d.num("amount"))
	case "ApprovalResolved":
		var task []byte
		err := p.tx.QueryRow(p.ctx, `
			UPDATE approvals SET status = $3 WHERE vault = $1 AND id = $2::text::bigint RETURNING task_id`,
			v.Bytes(), d.num("id"), int16(d.u64("status"))).Scan(&task)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("project: %w", err)
		}
		if task != nil {
			p.touchTask(v, common.BytesToHash(task)) // reject/expire hand the reservation back
		}
	case "CartPaid":
		id := d.hash("taskId")
		p.touchTask(v, id)
		return p.exec(`UPDATE orders SET task_id = $2 WHERE order_key = $1`, d.hash("orderKey").Bytes(), id.Bytes())
	}
	return nil
}

func (p *projector) escrow(d decoded) error {
	switch d.name {
	case "OrderCreated":
		buyer := d.addr("buyer")
		if ok, err := p.isVault(buyer); err != nil || !ok {
			return err // orders of foreign buyers are not projected
		}
		return p.exec(`
			INSERT INTO orders (order_key, buyer, merchant, order_id, amount, fulfill_by, status)
			VALUES ($1, $2, $3, $4, $5::text::numeric, $6, $7)
			ON CONFLICT (order_key) DO NOTHING`,
			d.hash("orderKey").Bytes(), buyer.Bytes(), d.addr("merchant").Bytes(), d.hash("orderId").Bytes(),
			d.num("amount"), d.u64("fulfillBy"), orderCreated)
	case "OrderFulfilled":
		return p.exec(`UPDATE orders SET status = $2, proof_hash = $3 WHERE order_key = $1`,
			d.hash("orderKey").Bytes(), orderFulfilled, d.hash("proofHash").Bytes())
	case "OrderReleased":
		return p.setOrder(d, orderReleased)
	case "OrderDisputed":
		return p.setOrder(d, orderDisputed)
	case "OrderRefunded":
		return p.setOrder(d, orderRefunded)
	}
	return nil
}

func (p *projector) setOrder(d decoded, status string) error {
	return p.exec(`UPDATE orders SET status = $2 WHERE order_key = $1`, d.hash("orderKey").Bytes(), status)
}

func (p *projector) channel(d decoded, ev store.Event) error {
	id := d.hash("channelId")
	switch d.name {
	case "Opened":
		var vb []byte
		if ev.Vault != nil {
			vb = ev.Vault.Bytes()
		}
		return p.exec(`
			INSERT INTO channels (channel_id, vault, payer, payee, deposit)
			VALUES ($1, $2, $3, $4, $5::text::numeric)
			ON CONFLICT (channel_id) DO NOTHING`,
			id.Bytes(), vb, d.addr("payer").Bytes(), d.addr("payee").Bytes(), d.num("deposit"))
	case "ToppedUp":
		// A top-up clears a pending close request (see PaymentChannel.topUp).
		var vb, tb []byte
		err := p.tx.QueryRow(p.ctx, `
			UPDATE channels SET deposit = $2::text::numeric, close_requested_at = NULL
			WHERE channel_id = $1 RETURNING vault, task_id`, id.Bytes(), d.num("newDeposit")).Scan(&vb, &tb)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("project: %w", err)
		}
		if vb != nil && tb != nil {
			p.touchTask(common.BytesToAddress(vb), common.BytesToHash(tb)) // top-ups are charged to the task
		}
	case "Settled":
		return p.exec(`UPDATE channels SET settled = $2::text::numeric WHERE channel_id = $1`, id.Bytes(), d.num("cumulativeAmount"))
	case "CloseRequested":
		return p.exec(`UPDATE channels SET close_requested_at = $2 WHERE channel_id = $1`, id.Bytes(), d.u64("at"))
	case "Closed":
		return p.exec(`UPDATE channels SET finalized = true, settled = $2::text::numeric WHERE channel_id = $1`, id.Bytes(), d.num("settled"))
	}
	return nil
}

// refresh re-reads on-chain state at the batch's last block for everything the
// batch touched: vault rules and task spend are read from the contract rather
// than re-derived from events.
func (p *projector) refresh(block int64) error {
	opts := callOpts(p.ctx, block)
	for v := range p.rules {
		vb, err := p.i.c.Vault(v)
		if err != nil {
			return err
		}
		r, err := vb.Rules(opts)
		if err != nil {
			return fmt.Errorf("rules of %s at block %d: %w", v, block, err)
		}
		if err := p.exec(`
			UPDATE vaults SET daily_limit = $2::text::numeric, auto_approve_threshold = $3::text::numeric, paused = $4
			WHERE address = $1`, v.Bytes(), r.DailyLimit.String(), r.AutoApproveThreshold.String(), r.Paused); err != nil {
			return err
		}
	}
	for tk := range p.tasks {
		vb, err := p.i.c.Vault(tk.vault)
		if err != nil {
			return err
		}
		t, err := vb.GetTask(opts, tk.task)
		if err != nil {
			return fmt.Errorf("task %s of %s at block %d: %w", tk.task, tk.vault, block, err)
		}
		if err := p.exec(`UPDATE tasks SET spent = $3::text::numeric WHERE vault = $1 AND task_id = $2`,
			tk.vault.Bytes(), tk.task.Bytes(), t.Spent.String()); err != nil {
			return err
		}
	}
	return nil
}
