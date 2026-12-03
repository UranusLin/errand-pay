package aevumair

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UranusLin/errand-pay/core/commerce"
)

// Internal order states (air_orders.status).
const (
	stFunded     = "funded"
	stBooking    = "booking"
	stBooked     = "booked"
	stFulfilled  = "fulfilled"
	stReleased   = "released"
	stCancelling = "cancelling"
	stCancelled  = "cancelled"
	stStuck      = "stuck"
)

var errNotFound = errors.New("aevumair: not found")

// errConflict means a compare-and-swap update matched no row (another pass or
// instance moved it): reload and re-decide.
var errConflict = errors.New("aevumair: row changed concurrently")

// db is this merchant's slice of the shared database: every query filters by
// merchant.
type db struct {
	pool     *pgxpool.Pool
	merchant []byte
	now      func() time.Time
}

type quoteRow struct {
	QuoteID        string
	OrderID        common.Hash
	OrderKey       common.Hash
	Vault          common.Address
	TaskID         common.Hash
	IntentHash     common.Hash
	Cart           CartView
	Item           commerce.FlightItem
	Amount         *big.Int
	FulfillBy      uint64
	Expiry         uint64
	Sig            []byte
	OfferID        string
	DuffelTotal    string
	DuffelCurrency string
	PassengerIDs   []string
	Status         string
	ExpiresAt      time.Time
}

func (d *db) insertQuote(ctx context.Context, q quoteRow) error {
	cart, err := json.Marshal(q.Cart)
	if err != nil {
		return err
	}
	item, err := json.Marshal(q.Item)
	if err != nil {
		return err
	}
	pax, err := json.Marshal(q.PassengerIDs)
	if err != nil {
		return err
	}
	_, err = d.pool.Exec(ctx, `
		INSERT INTO air_quotes (merchant, quote_id, order_id, order_key, vault, task_id, intent_hash, cart, item, amount,
			fulfill_by, expiry, merchant_sig, duffel_offer_id, duffel_total, duffel_currency, passenger_ids, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::numeric, $11, $12, $13, $14, $15, $16, $17, $18)`,
		d.merchant, q.QuoteID, q.OrderID.Bytes(), q.OrderKey.Bytes(), q.Vault.Bytes(), q.TaskID.Bytes(), q.IntentHash.Bytes(),
		cart, item, q.Amount.String(), int64(q.FulfillBy), int64(q.Expiry), q.Sig, q.OfferID, q.DuffelTotal, q.DuffelCurrency,
		pax, q.ExpiresAt)
	return err
}

const quoteCols = `quote_id, order_id, order_key, vault, task_id, intent_hash, cart, item, amount::text, fulfill_by, expiry,
	merchant_sig, duffel_offer_id, duffel_total, duffel_currency, passenger_ids, status, expires_at`

func scanQuote(row pgx.Row) (quoteRow, error) {
	var (
		q                                   quoteRow
		oid, okey, vault, task, intent, sig []byte
		cart, item, pax                     []byte
		amount                              string
		fulfillBy, expiry                   int64
	)
	err := row.Scan(&q.QuoteID, &oid, &okey, &vault, &task, &intent, &cart, &item, &amount, &fulfillBy, &expiry,
		&sig, &q.OfferID, &q.DuffelTotal, &q.DuffelCurrency, &pax, &q.Status, &q.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return quoteRow{}, errNotFound
	}
	if err != nil {
		return quoteRow{}, err
	}
	q.OrderID, q.OrderKey, q.Vault = common.BytesToHash(oid), common.BytesToHash(okey), common.BytesToAddress(vault)
	q.TaskID, q.IntentHash, q.Sig = common.BytesToHash(task), common.BytesToHash(intent), sig
	q.FulfillBy, q.Expiry = uint64(fulfillBy), uint64(expiry)
	q.Amount, _ = new(big.Int).SetString(amount, 10)
	if err := json.Unmarshal(cart, &q.Cart); err != nil {
		return quoteRow{}, fmt.Errorf("quote %s cart: %w", q.QuoteID, err)
	}
	if err := json.Unmarshal(item, &q.Item); err != nil {
		return quoteRow{}, fmt.Errorf("quote %s item: %w", q.QuoteID, err)
	}
	if err := json.Unmarshal(pax, &q.PassengerIDs); err != nil {
		return quoteRow{}, fmt.Errorf("quote %s passengers: %w", q.QuoteID, err)
	}
	return q, nil
}

func (d *db) quoteByOrderID(ctx context.Context, q querier, orderID common.Hash) (quoteRow, error) {
	return scanQuote(q.QueryRow(ctx, `SELECT `+quoteCols+` FROM air_quotes WHERE merchant = $1 AND order_id = $2`, d.merchant, orderID.Bytes()))
}

func (d *db) quoteByID(ctx context.Context, id string) (quoteRow, error) {
	return scanQuote(d.pool.QueryRow(ctx, `SELECT `+quoteCols+` FROM air_quotes WHERE merchant = $1 AND quote_id = $2`, d.merchant, id))
}

func (d *db) quoteByOrderKey(ctx context.Context, key common.Hash) (quoteRow, error) {
	return scanQuote(d.pool.QueryRow(ctx, `SELECT `+quoteCols+` FROM air_quotes WHERE merchant = $1 AND order_key = $2`, d.merchant, key.Bytes()))
}

// liveQuotes counts unpaid, unexpired quotes for a vault.
func (d *db) liveQuotes(ctx context.Context, vault common.Address) (int, error) {
	var n int
	err := d.pool.QueryRow(ctx, `SELECT count(*) FROM air_quotes WHERE merchant = $1 AND vault = $2 AND status = 'quoted' AND expires_at > $3`,
		d.merchant, vault.Bytes(), d.now()).Scan(&n)
	return n, err
}

// cursor returns the last stored block, or errNotFound before the first poll.
func (d *db) cursor(ctx context.Context) (int64, error) {
	var n int64
	err := d.pool.QueryRow(ctx, `SELECT last_block FROM air_cursor WHERE merchant = $1`, d.merchant).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, errNotFound
	}
	return n, err
}

// hasQuotes reports whether this merchant ever quoted in this database.
func (d *db) hasQuotes(ctx context.Context) (bool, error) {
	var ok bool
	err := d.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM air_quotes WHERE merchant = $1)`, d.merchant).Scan(&ok)
	return ok, err
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// newOrder is a row created from an OrderCreated log.
type newOrder struct {
	Log     OrderCreated
	QuoteID *string
	Status  string
	Failure string
}

// ingest stores the rows of one block range and advances the cursor in the
// same transaction. Inserts are idempotent on (merchant, order_key).
func (d *db) ingest(ctx context.Context, rows []newOrder, through uint64) error {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, r := range rows {
		l := r.Log
		if _, err := tx.Exec(ctx, `
			INSERT INTO air_orders (merchant, order_key, order_id, quote_id, buyer, amount, fulfill_by, block_number, log_tx, log_index, status, failure, next_attempt_at)
			VALUES ($1, $2, $3, $4, $5, $6::numeric, $7, $8, $9, $10, $11, $12, $13)
			ON CONFLICT (merchant, order_key) DO NOTHING`,
			d.merchant, l.OrderKey.Bytes(), l.OrderID.Bytes(), r.QuoteID, l.Buyer.Bytes(), l.Amount.String(), int64(l.FulfillBy),
			int64(l.Block), l.TxHash.Bytes(), int(l.LogIndex), r.Status, r.Failure, d.now()); err != nil {
			return fmt.Errorf("insert order: %w", err)
		}
		if r.QuoteID != nil && r.Status == stFunded {
			if _, err := tx.Exec(ctx, `UPDATE air_quotes SET status = 'ordered' WHERE merchant = $1 AND quote_id = $2`, d.merchant, *r.QuoteID); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO air_cursor (merchant, last_block) VALUES ($1, $2)
		ON CONFLICT (merchant) DO UPDATE SET last_block = GREATEST(air_cursor.last_block, EXCLUDED.last_block), updated_at = now()`,
		d.merchant, int64(through)); err != nil {
		return fmt.Errorf("advance cursor: %w", err)
	}
	return tx.Commit(ctx)
}

type orderRow struct {
	OrderKey      common.Hash
	OrderID       common.Hash
	QuoteID       *string
	Buyer         common.Address
	Amount        *big.Int
	FulfillBy     uint64
	Status        string
	CreateCalls   int
	LookupClear   bool
	LastCreateAt  *time.Time
	OfferID       string   // offer the next/last CreateOrder uses ("" = the quoted offer)
	Rebook        string   // '', pending, done
	PassengerIDs  []string // of OfferID when it differs from the quote's
	VerifyCancel  string
	BlockNumber   uint64
	OddStatus     string
	OddBlock      uint64
	CancelPending bool
	FollowupSince *time.Time
	FollowupTries int
	FollowupDone  bool
	Mode          string
	Hold          bool
	DuffelOrderID string
	BookingRef    string
	DuffelCancel  string
	Unresolved    bool
	Failure       string
	Attempts      int
	NextAttemptAt time.Time
	BookingSince  *time.Time
	FulfilTx      *common.Hash
	FulfilledAt   uint64
	ReleaseTx     *common.Hash
	CancelTx      *common.Hash
	Refunded      bool
}

const orderCols = `order_key, order_id, quote_id, buyer, amount::text, fulfill_by, status, create_calls, lookup_clear, last_create_at,
	coalesce(offer_id, ''), rebook, passenger_ids, verify_cancel, block_number, odd_status, odd_block, duffel_cancel_pending,
	followup_since, followup_attempts, followup_done, mode, hold,
	coalesce(duffel_order_id, ''), coalesce(booking_reference, ''), duffel_cancel, unresolved, failure, attempts, next_attempt_at,
	booking_since, fulfil_tx, coalesce(fulfilled_at, 0), release_tx, cancel_tx, escrow_refunded`

func optHash(b []byte) *common.Hash {
	if b == nil {
		return nil
	}
	h := common.BytesToHash(b)
	return &h
}

func scanOrder(row pgx.Row) (orderRow, error) {
	var (
		o                    orderRow
		key, oid, buyer      []byte
		ftx, rtx, ctxh       []byte
		amount               string
		fulfillBy, fulfilled int64
		blockNum, oddBlock   int64
	)
	err := row.Scan(&key, &oid, &o.QuoteID, &buyer, &amount, &fulfillBy, &o.Status, &o.CreateCalls, &o.LookupClear, &o.LastCreateAt, &o.OfferID, &o.Rebook, &o.PassengerIDs, &o.VerifyCancel, &blockNum, &o.OddStatus, &oddBlock, &o.CancelPending, &o.FollowupSince, &o.FollowupTries, &o.FollowupDone, &o.Mode, &o.Hold,
		&o.DuffelOrderID, &o.BookingRef, &o.DuffelCancel, &o.Unresolved, &o.Failure, &o.Attempts, &o.NextAttemptAt,
		&o.BookingSince, &ftx, &fulfilled, &rtx, &ctxh, &o.Refunded)
	if errors.Is(err, pgx.ErrNoRows) {
		return orderRow{}, errNotFound
	}
	if err != nil {
		return orderRow{}, err
	}
	o.OrderKey, o.OrderID, o.Buyer = common.BytesToHash(key), common.BytesToHash(oid), common.BytesToAddress(buyer)
	o.Amount, _ = new(big.Int).SetString(amount, 10)
	o.FulfillBy, o.FulfilledAt = uint64(fulfillBy), uint64(fulfilled)
	o.BlockNumber, o.OddBlock = uint64(blockNum), uint64(oddBlock)
	o.FulfilTx, o.ReleaseTx, o.CancelTx = optHash(ftx), optHash(rtx), optHash(ctxh)
	return o, nil
}

func (d *db) order(ctx context.Context, key common.Hash) (orderRow, error) {
	return scanOrder(d.pool.QueryRow(ctx, `SELECT `+orderCols+` FROM air_orders WHERE merchant = $1 AND order_key = $2`, d.merchant, key.Bytes()))
}

// ordersIn lists this merchant's rows in the given states that are due.
func (d *db) ordersIn(ctx context.Context, now time.Time, states ...string) ([]orderRow, error) {
	rows, err := d.pool.Query(ctx, `SELECT `+orderCols+` FROM air_orders
		WHERE merchant = $1 AND status = ANY($2) AND next_attempt_at <= $3 ORDER BY next_attempt_at, block_number, log_index LIMIT 200`,
		d.merchant, states, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []orderRow
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// update applies set (a SQL SET list using $3.. placeholders for args) to the
// row only if it is still in state from. Zero rows -> errConflict.
func (d *db) update(ctx context.Context, key common.Hash, from, set string, args ...any) error {
	all := append([]any{d.merchant, key.Bytes(), from}, args...)
	tag, err := d.pool.Exec(ctx, `UPDATE air_orders SET `+set+`, updated_at = now()
		WHERE merchant = $1 AND order_key = $2 AND status = $3`, all...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errConflict
	}
	return nil
}

// updateCalls is update for a booking row that also requires create_calls to
// still equal the value read: two workers holding a stale read can never
// both re-open the create guard. set uses $5.. for args.
func (d *db) updateCalls(ctx context.Context, key common.Hash, calls int, set string, args ...any) error {
	all := append([]any{d.merchant, key.Bytes(), stBooking, calls}, args...)
	tag, err := d.pool.Exec(ctx, `UPDATE air_orders SET `+set+`, updated_at = now()
		WHERE merchant = $1 AND order_key = $2 AND status = $3 AND create_calls = $4`, all...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errConflict
	}
	return nil
}

// followups lists rows in the follow-up sweep that are due: an unknown
// Duffel outcome after give-up, or a booking whose cancel has not succeeded.
func (d *db) followups(ctx context.Context, now time.Time) ([]orderRow, error) {
	rows, err := d.pool.Query(ctx, `SELECT `+orderCols+` FROM air_orders
		WHERE merchant = $1 AND followup_since IS NOT NULL AND NOT followup_done AND coalesce(followup_next_at, followup_since) <= $2
		ORDER BY followup_since LIMIT 100`, d.merchant, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []orderRow
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// authoriseCreate is the double-booking guard: it consumes the right to call
// CreateOrder once. Allowed only while still booking and either no call was
// ever made or a conclusive not-found / definite rejection cleared the way.
func (d *db) authoriseCreate(ctx context.Context, key common.Hash) error {
	tag, err := d.pool.Exec(ctx, `UPDATE air_orders SET create_calls = create_calls + 1, lookup_clear = false, last_create_at = $3, updated_at = now()
		WHERE merchant = $1 AND order_key = $2 AND status = 'booking' AND (create_calls = 0 OR lookup_clear)`,
		d.merchant, key.Bytes(), d.now())
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errConflict
	}
	return nil
}
