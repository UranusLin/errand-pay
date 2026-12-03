package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5"
)

// Event is one decoded contract log as stored by the indexer.
type Event struct {
	Block     uint64
	LogIndex  uint
	TxHash    common.Hash
	BlockTime time.Time
	Address   common.Address
	// Vault is the vault the event belongs to, nil when it cannot be attributed
	// to a known vault.
	Vault   *common.Address
	Name    string
	Payload json.RawMessage
}

// EventPos is a position in the event log; the zero value is "from the start".
type EventPos struct {
	Block    uint64
	LogIndex uint
}

// Pos returns the event's position, for use as the next page's `after`.
func (e Event) Pos() EventPos { return EventPos{Block: e.Block, LogIndex: e.LogIndex} }

// Vault is a vault projection row.
type Vault struct {
	Address              common.Address
	Owner                common.Address
	DailyLimit           *big.Int
	AutoApproveThreshold *big.Int
	Paused               bool
	CreatedBlock         uint64
}

// Payee is a vault payee allowlist row.
type Payee struct {
	Vault   common.Address
	Payee   common.Address
	Allowed bool
}

// Task is a task projection row. Status is "open", "revoked" or "closed".
type Task struct {
	Vault      common.Address
	TaskID     common.Hash
	SessionKey common.Address
	Budget     *big.Int
	Spent      *big.Int
	Expiry     uint64
	IntentHash common.Hash
	Status     string
}

// Approval is an approval-queue row. Status follows the vault's ApprovalStatus
// enum: 0 None, 1 Pending, 2 Approved, 3 Rejected, 4 Expired.
type Approval struct {
	Vault    common.Address
	ID       uint64
	TaskID   common.Hash
	OrderID  common.Hash
	Merchant common.Address
	Amount   *big.Int
	Status   uint8
	// CreatedAt is the block time (unix seconds) of the ApprovalRequested
	// event, which is the contract's createdAt; 0 when the event is not indexed.
	CreatedAt uint64
}

// Order is an escrow order of one of our vaults (Buyer is the vault). Status is
// "created", "fulfilled", "released", "disputed" or "refunded". TaskID is the
// zero hash until the vault's CartPaid event is seen.
type Order struct {
	OrderKey  common.Hash
	Buyer     common.Address
	Merchant  common.Address
	OrderID   common.Hash
	Amount    *big.Int
	FulfillBy uint64
	Status    string
	ProofHash *common.Hash
	TaskID    common.Hash
	// FulfilledAt is the block time (unix seconds) of the OrderFulfilled event,
	// which is the escrow's fulfilledAt; 0 while not fulfilled.
	FulfilledAt uint64
}

// Channel is a payment channel row. Vault and TaskID are nil when the payer is
// not one of our vaults / the channel was not opened through a task.
type Channel struct {
	ChannelID        common.Hash
	Vault            *common.Address
	TaskID           *common.Hash
	Payer            common.Address
	Payee            common.Address
	Deposit          *big.Int
	Settled          *big.Int
	CloseRequestedAt *uint64
	Finalized        bool
}

// IndexCursor returns the last fully indexed block. ok is false when the
// indexer has not committed anything yet.
func (s *Store) IndexCursor(ctx context.Context) (block int64, ok bool, err error) {
	err = s.pool.QueryRow(ctx, `SELECT block FROM cursor WHERE id = 1`).Scan(&block)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("read cursor: %w", err)
	}
	return block, true, nil
}

// ListEvents returns up to limit events of vault ordered by (block, log index),
// strictly after position `after` (zero value = from the start). Page by passing
// the last event's Pos().
func (s *Store) ListEvents(ctx context.Context, vault common.Address, after EventPos, limit int) ([]Event, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT block, log_index, tx_hash, block_time, address, vault, name, payload
		FROM events
		WHERE vault = $1 AND (block, log_index) > ($2, $3)
		ORDER BY block, log_index
		LIMIT $4`, vault.Bytes(), int64(after.Block), int32(after.LogIndex), limit)
	if err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var (
			e                    Event
			block                int64
			logIndex             int32
			txHash, addr, vaultB []byte
		)
		if err := rows.Scan(&block, &logIndex, &txHash, &e.BlockTime, &addr, &vaultB, &e.Name, &e.Payload); err != nil {
			return nil, err
		}
		e.Block, e.LogIndex = uint64(block), uint(logIndex)
		e.TxHash = common.BytesToHash(txHash)
		e.Address = common.BytesToAddress(addr)
		if vaultB != nil {
			v := common.BytesToAddress(vaultB)
			e.Vault = &v
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// bigFromText parses a numeric(39,0) rendered with ::text.
func bigFromText(s string) (*big.Int, error) {
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		return nil, fmt.Errorf("bad numeric %q", s)
	}
	return n, nil
}

const vaultCols = `address, owner, daily_limit::text, auto_approve_threshold::text, paused, created_block`

func scanVault(row pgx.Row) (Vault, error) {
	var (
		v           Vault
		addr, owner []byte
		dl, th      string
		created     int64
	)
	if err := row.Scan(&addr, &owner, &dl, &th, &v.Paused, &created); err != nil {
		return Vault{}, err
	}
	var err error
	if v.DailyLimit, err = bigFromText(dl); err != nil {
		return Vault{}, err
	}
	if v.AutoApproveThreshold, err = bigFromText(th); err != nil {
		return Vault{}, err
	}
	v.Address, v.Owner, v.CreatedBlock = common.BytesToAddress(addr), common.BytesToAddress(owner), uint64(created)
	return v, nil
}

// VaultByOwner returns the vault owned by owner (ErrNotFound when none).
func (s *Store) VaultByOwner(ctx context.Context, owner common.Address) (Vault, error) {
	v, err := scanVault(s.pool.QueryRow(ctx, `SELECT `+vaultCols+` FROM vaults WHERE owner = $1`, owner.Bytes()))
	if errors.Is(err, pgx.ErrNoRows) {
		return Vault{}, fmt.Errorf("vault of owner %s: %w", owner, ErrNotFound)
	}
	return v, err
}

// GetVault returns the vault at addr (ErrNotFound when unknown).
func (s *Store) GetVault(ctx context.Context, addr common.Address) (Vault, error) {
	v, err := scanVault(s.pool.QueryRow(ctx, `SELECT `+vaultCols+` FROM vaults WHERE address = $1`, addr.Bytes()))
	if errors.Is(err, pgx.ErrNoRows) {
		return Vault{}, fmt.Errorf("vault %s: %w", addr, ErrNotFound)
	}
	return v, err
}

// ListPayees returns the payee rows of a vault ordered by payee address.
func (s *Store) ListPayees(ctx context.Context, vault common.Address) ([]Payee, error) {
	rows, err := s.pool.Query(ctx, `SELECT payee, allowed FROM payees WHERE vault = $1 ORDER BY payee`, vault.Bytes())
	if err != nil {
		return nil, fmt.Errorf("list payees: %w", err)
	}
	defer rows.Close()
	var out []Payee
	for rows.Next() {
		p := Payee{Vault: vault}
		var b []byte
		if err := rows.Scan(&b, &p.Allowed); err != nil {
			return nil, err
		}
		p.Payee = common.BytesToAddress(b)
		out = append(out, p)
	}
	return out, rows.Err()
}

// ListTasks returns the tasks of a vault ordered by task id.
func (s *Store) ListTasks(ctx context.Context, vault common.Address) ([]Task, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT task_id, session_key, budget::text, spent::text, expiry, intent_hash, status
		FROM tasks WHERE vault = $1 ORDER BY task_id`, vault.Bytes())
	if err != nil {
		return nil, fmt.Errorf("list tasks: %w", err)
	}
	defer rows.Close()
	var out []Task
	for rows.Next() {
		t := Task{Vault: vault}
		var id, key, ih []byte
		var budget, spent string
		var expiry int64
		if err := rows.Scan(&id, &key, &budget, &spent, &expiry, &ih, &t.Status); err != nil {
			return nil, err
		}
		t.TaskID, t.SessionKey, t.IntentHash, t.Expiry = common.BytesToHash(id), common.BytesToAddress(key), common.BytesToHash(ih), uint64(expiry)
		if t.Budget, err = bigFromText(budget); err != nil {
			return nil, err
		}
		if t.Spent, err = bigFromText(spent); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ListApprovals returns the approvals of a vault ordered by id.
func (s *Store) ListApprovals(ctx context.Context, vault common.Address) ([]Approval, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, a.task_id, a.order_id, a.merchant, a.amount::text, a.status,
			(SELECT min(extract(epoch FROM e.block_time))::bigint FROM events e
			 WHERE e.vault = a.vault AND e.name = 'ApprovalRequested' AND e.payload->>'id' = a.id::text)
		FROM approvals a WHERE a.vault = $1 ORDER BY a.id`, vault.Bytes())
	if err != nil {
		return nil, fmt.Errorf("list approvals: %w", err)
	}
	defer rows.Close()
	var out []Approval
	for rows.Next() {
		a := Approval{Vault: vault}
		var id int64
		var tid, oid, merchant []byte
		var amount string
		var status int16
		var created *int64
		if err := rows.Scan(&id, &tid, &oid, &merchant, &amount, &status, &created); err != nil {
			return nil, err
		}
		if created != nil && *created > 0 {
			a.CreatedAt = uint64(*created)
		}
		a.ID, a.TaskID, a.OrderID, a.Merchant, a.Status = uint64(id), common.BytesToHash(tid), common.BytesToHash(oid), common.BytesToAddress(merchant), uint8(status)
		if a.Amount, err = bigFromText(amount); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ListOrders returns the escrow orders whose buyer is vault, ordered by order key.
func (s *Store) ListOrders(ctx context.Context, vault common.Address) ([]Order, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT o.order_key, o.merchant, o.order_id, o.amount::text, o.fulfill_by, o.status, o.proof_hash, o.task_id,
			(SELECT max(extract(epoch FROM e.block_time))::bigint FROM events e
			 WHERE e.vault = o.buyer AND e.name = 'OrderFulfilled' AND e.payload->>'orderKey' = '0x' || encode(o.order_key, 'hex'))
		FROM orders o WHERE o.buyer = $1 ORDER BY o.order_key`, vault.Bytes())
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	defer rows.Close()
	var out []Order
	for rows.Next() {
		o := Order{Buyer: vault}
		var key, merchant, oid, proof, tid []byte
		var amount string
		var fulfillBy int64
		var fulfilled *int64
		if err := rows.Scan(&key, &merchant, &oid, &amount, &fulfillBy, &o.Status, &proof, &tid, &fulfilled); err != nil {
			return nil, err
		}
		if fulfilled != nil && *fulfilled > 0 {
			o.FulfilledAt = uint64(*fulfilled)
		}
		o.OrderKey, o.Merchant, o.OrderID, o.FulfillBy = common.BytesToHash(key), common.BytesToAddress(merchant), common.BytesToHash(oid), uint64(fulfillBy)
		if proof != nil {
			h := common.BytesToHash(proof)
			o.ProofHash = &h
		}
		if tid != nil {
			o.TaskID = common.BytesToHash(tid)
		}
		if o.Amount, err = bigFromText(amount); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// ListChannels returns the channels opened by a vault ordered by channel id.
func (s *Store) ListChannels(ctx context.Context, vault common.Address) ([]Channel, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT channel_id, task_id, payer, payee, deposit::text, settled::text, close_requested_at, finalized
		FROM channels WHERE vault = $1 ORDER BY channel_id`, vault.Bytes())
	if err != nil {
		return nil, fmt.Errorf("list channels: %w", err)
	}
	defer rows.Close()
	var out []Channel
	for rows.Next() {
		v := vault
		c := Channel{Vault: &v}
		var id, tid, payer, payee []byte
		var deposit, settled string
		var closeAt *int64
		if err := rows.Scan(&id, &tid, &payer, &payee, &deposit, &settled, &closeAt, &c.Finalized); err != nil {
			return nil, err
		}
		c.ChannelID, c.Payer, c.Payee = common.BytesToHash(id), common.BytesToAddress(payer), common.BytesToAddress(payee)
		if tid != nil {
			h := common.BytesToHash(tid)
			c.TaskID = &h
		}
		if closeAt != nil {
			u := uint64(*closeAt)
			c.CloseRequestedAt = &u
		}
		if c.Deposit, err = bigFromText(deposit); err != nil {
			return nil, err
		}
		if c.Settled, err = bigFromText(settled); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
