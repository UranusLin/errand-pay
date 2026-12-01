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

	vaults   map[common.Address]bool // vaults queried for this batch
	cur      pgx.Tx                  // savepoint of the event being applied
	curEv    string                  // its name, for warnings
	curVault *common.Address         // its vault attribution

	rules map[common.Address]bool // vaults whose rules() must be re-read
	tasks map[taskKey]bool        // tasks whose getTask() must be re-read
}

func newProjector(ctx context.Context, tx pgx.Tx, i *Indexer, vaults map[common.Address]bool) *projector {
	return &projector{ctx: ctx, tx: tx, cur: tx, i: i, vaults: vaults, rules: map[common.Address]bool{}, tasks: map[taskKey]bool{}}
}

// kindOf classifies a log's emitter. Addresses that are neither one of our
// singleton contracts nor a vault the batch queried are not decoded.
func (p *projector) kindOf(a common.Address) (kind, bool) {
	dep := p.i.c.Dep
	switch a {
	case dep.Factory:
		return kindFactory, true
	case dep.Escrow:
		return kindEscrow, true
	case dep.PaymentChannel:
		return kindChannel, true
	}
	return kindVault, p.vaults[a]
}

func (p *projector) exec(sql string, args ...any) error {
	if _, err := p.cur.Exec(p.ctx, sql, args...); err != nil {
		return fmt.Errorf("project: %w", err)
	}
	return nil
}

// update runs a projection UPDATE. A vault-attributed event that changes no row
// means the projection and the chain disagree, which is logged at WARN. Events of
// foreign orders and channels (no vault) legitimately match nothing.
func (p *projector) update(sql string, args ...any) error {
	tag, err := p.cur.Exec(p.ctx, sql, args...)
	if err != nil {
		return fmt.Errorf("project: %w", err)
	}
	p.warnIfNoRows(tag.RowsAffected())
	return nil
}

func (p *projector) warnIfNoRows(n int64) {
	if n == 0 && p.curVault != nil {
		p.i.log.Warn("projection update matched no row", "event", p.curEv, "vault", *p.curVault)
	}
}

// optAddr scans a nullable single-column bytea query into an address.
func (p *projector) optAddr(sql string, args ...any) (*common.Address, error) {
	var b []byte
	err := p.cur.QueryRow(p.ctx, sql, args...).Scan(&b)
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
	if err := p.cur.QueryRow(p.ctx, `SELECT EXISTS (SELECT 1 FROM vaults WHERE address = $1)`, a.Bytes()).Scan(&ok); err != nil {
		return false, fmt.Errorf("project lookup: %w", err)
	}
	return ok, nil
}

// attribute returns the vault an event belongs to, if any.
func (p *projector) attribute(k kind, lg types.Log, d decoded) (*common.Address, error) {
	switch k {
	case kindVault:
		if !p.vaults[lg.Address] {
			return nil, nil // not a vault we queried: never attribute
		}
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

// errMissingField reports that a projection asked for an event argument the
// decoded event does not have.
type errMissingField struct{ fields []string }

func (e *errMissingField) Error() string { return fmt.Sprintf("missing event fields %v", e.fields) }

// apply stores one log and, when it is new, applies its projection. Logs from
// addresses the batch did not ask for, and logs whose projection hits a missing
// or mistyped argument, are stored as "unknown" (the latter logged at WARN)
// instead of failing the batch: a renamed ABI field must never write zero
// values into a projection nor wedge the indexer.
func (p *projector) apply(lg types.Log, blockTime time.Time) (store.Event, bool, error) {
	k, known := p.kindOf(lg.Address)
	d := unknownLog(lg, "")
	if known {
		d = p.dec().decode(k, lg)
	}
	ev, isNew, err := p.applyDecoded(k, lg, d, blockTime)
	var mf *errMissingField
	if errors.As(err, &mf) {
		p.i.log.Warn("event stored as unknown: projection could not read its fields",
			"event", d.name, "block", lg.BlockNumber, "log", lg.Index, "fields", mf.fields)
		return p.applyDecoded(k, lg, unknownLog(lg, mf.Error()), blockTime)
	}
	return ev, isNew, err
}

// applyDecoded runs inside a savepoint so a missing-field error undoes the
// event row and any partial projection.
func (p *projector) applyDecoded(k kind, lg types.Log, d decoded, blockTime time.Time) (store.Event, bool, error) {
	sp, err := p.tx.Begin(p.ctx)
	if err != nil {
		return store.Event{}, false, fmt.Errorf("savepoint: %w", err)
	}
	p.cur = sp
	defer func() { p.cur = p.tx }()
	ev, isNew, err := p.store(k, lg, d, blockTime)
	if err == nil && len(*d.missing) > 0 {
		err = &errMissingField{fields: *d.missing}
	}
	if err != nil {
		_ = sp.Rollback(p.ctx)
		return store.Event{}, false, err
	}
	if err := sp.Commit(p.ctx); err != nil {
		return store.Event{}, false, fmt.Errorf("release savepoint: %w", err)
	}
	return ev, isNew, nil
}

func (p *projector) store(k kind, lg types.Log, d decoded, blockTime time.Time) (store.Event, bool, error) {
	vault, err := p.attribute(k, lg, d)
	if err != nil {
		return store.Event{}, false, err
	}
	var vb []byte
	if vault != nil {
		vb = vault.Bytes()
	}
	tag, err := p.cur.Exec(p.ctx, `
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
	p.curEv, p.curVault = d.name, vault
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
			v.Bytes(), d.addr("payee").Bytes(), d.flag("allowed"))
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
		return p.update(`UPDATE tasks SET status = 'closed', spent = $3::text::numeric WHERE vault = $1 AND task_id = $2`,
			v.Bytes(), id.Bytes(), d.num("spent"))
	case "TaskRevoked":
		id := d.hash("taskId")
		p.touchTask(v, id)
		return p.update(`UPDATE tasks SET status = 'revoked' WHERE vault = $1 AND task_id = $2`, v.Bytes(), id.Bytes())
	case "ChannelOpened":
		id := d.hash("taskId")
		p.touchTask(v, id)
		return p.update(`UPDATE channels SET vault = $2, task_id = $3 WHERE channel_id = $1`,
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
		err := p.cur.QueryRow(p.ctx, `
			UPDATE approvals SET status = $3 WHERE vault = $1 AND id = $2::text::bigint RETURNING task_id`,
			v.Bytes(), d.num("id"), int16(d.u64("status"))).Scan(&task)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("project: %w", err)
		}
		p.warnIfNoRows(int64(len(task) / 32))
		if task != nil {
			p.touchTask(v, common.BytesToHash(task)) // reject/expire hand the reservation back
		}
	case "CartPaid":
		id := d.hash("taskId")
		p.touchTask(v, id)
		return p.update(`UPDATE orders SET task_id = $2 WHERE order_key = $1`, d.hash("orderKey").Bytes(), id.Bytes())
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
		return p.update(`UPDATE orders SET status = $2, proof_hash = $3 WHERE order_key = $1`,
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
	return p.update(`UPDATE orders SET status = $2 WHERE order_key = $1`, d.hash("orderKey").Bytes(), status)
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
		err := p.cur.QueryRow(p.ctx, `
			UPDATE channels SET deposit = $2::text::numeric, close_requested_at = NULL
			WHERE channel_id = $1 RETURNING vault, task_id`, id.Bytes(), d.num("newDeposit")).Scan(&vb, &tb)
		if errors.Is(err, pgx.ErrNoRows) {
			p.warnIfNoRows(0)
		} else if err != nil {
			return fmt.Errorf("project: %w", err)
		}
		if vb != nil && tb != nil {
			p.touchTask(common.BytesToAddress(vb), common.BytesToHash(tb)) // top-ups are charged to the task
		}
	case "Settled":
		return p.update(`UPDATE channels SET settled = $2::text::numeric WHERE channel_id = $1`, id.Bytes(), d.num("cumulativeAmount"))
	case "CloseRequested":
		return p.update(`UPDATE channels SET close_requested_at = $2 WHERE channel_id = $1`, id.Bytes(), d.u64("at"))
	case "Closed":
		return p.update(`UPDATE channels SET finalized = true, settled = $2::text::numeric WHERE channel_id = $1`, id.Bytes(), d.num("settled"))
	}
	return nil
}

// refresh re-reads on-chain state at the batch's last block for everything the
// batch touched: vault rules and task spend are read from the contract rather
// than re-derived from events.
func (p *projector) refresh(block int64) error {
	p.curVault = nil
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
		if err := p.update(`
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
		if err := p.update(`UPDATE tasks SET spent = $3::text::numeric WHERE vault = $1 AND task_id = $2`,
			tk.vault.Bytes(), tk.task.Bytes(), t.Spent.String()); err != nil {
			return err
		}
	}
	return nil
}
