package aevumair

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"

	"github.com/UranusLin/errand-pay/core/commerce"
	"github.com/UranusLin/errand-pay/core/eip712"
)

// Wire types of the /air/* API, shared by the server and Client.

// TimeNote explains FlightItem times (also in GET /air/info).
const TimeNote = "departAt/arriveAt are the local time at the airport, labelled Z (no airport time zones are applied)"

// Info is GET /air/info.
type Info struct {
	Name     string         `json:"name"`
	Merchant common.Address `json:"merchant"`
	Rate     string         `json:"rate"`
	ChainID  uint64         `json:"chainId"`
	Markdown string         `json:"markdown"`
	TimeNote string         `json:"timeNote"`
}

// Health is GET /healthz.
type Health struct {
	Name     string         `json:"name"`
	Merchant common.Address `json:"merchant"`
	ChainID  uint64         `json:"chainId"`
	Head     uint64         `json:"head"`
	Cursor   int64          `json:"cursor"` // last block whose logs are stored
}

// SearchRequest is POST /air/search.
type SearchRequest struct {
	Origin      string `json:"origin"`
	Destination string `json:"destination"`
	Date        string `json:"date"`
	Cabin       string `json:"cabin"`
	Adults      int    `json:"adults"`
	MaxStops    int    `json:"maxStops"`
}

// SearchResponse lists at most 10 offers, cheapest first; Skipped counts the
// Duffel offers not sold, by reason.
type SearchResponse struct {
	Offers  []OfferView `json:"offers"`
	Skipped Skipped     `json:"skipped"`
}

// QuoteRequest is POST /air/quote.
type QuoteRequest struct {
	OfferID    string         `json:"offerId"`
	Vault      common.Address `json:"vault"`
	TaskID     common.Hash    `json:"taskId"`
	IntentHash common.Hash    `json:"intentHash"`
}

// CartView is the JSON form of eip712.Cart (amount as a decimal string).
type CartView struct {
	TaskID     common.Hash    `json:"taskId"`
	IntentHash common.Hash    `json:"intentHash"`
	OrderID    common.Hash    `json:"orderId"`
	Merchant   common.Address `json:"merchant"`
	Amount     string         `json:"amount"`
	ItemsHash  common.Hash    `json:"itemsHash"`
	FulfillBy  uint64         `json:"fulfillBy"`
	Expiry     uint64         `json:"expiry"`
}

// EIP712 converts the view back into the typed cart.
func (c CartView) EIP712() (eip712.Cart, error) {
	amt, ok := new(big.Int).SetString(c.Amount, 10)
	if !ok || amt.Sign() <= 0 {
		return eip712.Cart{}, fmt.Errorf("cart amount %q is not a positive integer", c.Amount)
	}
	return eip712.Cart{
		TaskID: c.TaskID, IntentHash: c.IntentHash, OrderID: c.OrderID, Merchant: c.Merchant,
		Amount: amt, ItemsHash: c.ItemsHash, FulfillBy: c.FulfillBy, Expiry: c.Expiry,
	}, nil
}

func cartView(c eip712.Cart) CartView {
	return CartView{
		TaskID: c.TaskID, IntentHash: c.IntentHash, OrderID: c.OrderID, Merchant: c.Merchant, Amount: c.Amount.String(),
		ItemsHash: c.ItemsHash, FulfillBy: c.FulfillBy, Expiry: c.Expiry,
	}
}

// QuoteResponse is a signed cart. MerchantSig is over
// eip712.CartDigest(eip712.VaultDomain(chainId, vault), cart).
type QuoteResponse struct {
	QuoteID     string              `json:"quoteId"`
	OrderKey    common.Hash         `json:"orderKey"` // keccak256(abi.encode(vault, cart.orderId))
	Cart        CartView            `json:"cart"`
	MerchantSig hexutil.Bytes       `json:"merchantSig"`
	Item        commerce.FlightItem `json:"item"`
	Display     string              `json:"display"`
	ExpiresAt   string              `json:"expiresAt"` // cart.expiry, RFC 3339
}

// OrderView is GET /air/orders/{orderKey}. Status is one of quoted, expired,
// funded, booking, fulfilled, disputed, released, cancelling, cancelled,
// refunded, stuck; State is the internal state (see the package docs).
type OrderView struct {
	OrderKey         common.Hash  `json:"orderKey"`
	Status           string       `json:"status"`
	State            string       `json:"state"`
	QuoteID          string       `json:"quoteId,omitempty"`
	BookingReference string       `json:"bookingReference,omitempty"`
	Hold             bool         `json:"hold,omitempty"`
	Failure          string       `json:"failure,omitempty"`     // code, see failures.go (stable vocabulary)
	FailureText      string       `json:"failureText,omitempty"` // fixed human sentence for the code
	FulfilTx         *common.Hash `json:"fulfilTx,omitempty"`
	ReleaseTx        *common.Hash `json:"releaseTx,omitempty"`
	CancelTx         *common.Hash `json:"cancelTx,omitempty"`
	QuotedOfferID    string       `json:"quotedOfferId,omitempty"` // item.offerId committed on chain (itemsHash)
	DuffelOfferID    string       `json:"duffelOfferId,omitempty"` // offer booked / being booked
	Rebooked         bool         `json:"rebooked,omitempty"`      // duffelOfferId comes from the one re-search (identical item)
}

// Problem is an RFC 9457 problem document; Client methods return it as error.
type Problem struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail,omitempty"`
}

func (p *Problem) Error() string {
	return fmt.Sprintf("aevumair %d %s: %s", p.Status, strings.TrimPrefix(p.Type, problemPrefix), p.Detail)
}

// Client calls a merchant's /air/* API (for the agent and tests).
type Client struct {
	base string
	hc   *http.Client
}

// NewClient returns a client for baseURL (e.g. http://localhost:8090). A nil
// hc uses a client with a 30 s timeout.
func NewClient(baseURL string, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{base: strings.TrimRight(baseURL, "/"), hc: hc}
}

// Info calls GET /air/info.
func (c *Client) Info(ctx context.Context) (Info, error) {
	var out Info
	return out, c.call(ctx, http.MethodGet, "/air/info", nil, &out)
}

// Search calls POST /air/search.
func (c *Client) Search(ctx context.Context, r SearchRequest) (SearchResponse, error) {
	var out SearchResponse
	return out, c.call(ctx, http.MethodPost, "/air/search", r, &out)
}

// Quote calls POST /air/quote.
func (c *Client) Quote(ctx context.Context, r QuoteRequest) (QuoteResponse, error) {
	var out QuoteResponse
	return out, c.call(ctx, http.MethodPost, "/air/quote", r, &out)
}

// Order calls GET /air/orders/{orderKey}.
func (c *Client) Order(ctx context.Context, orderKey common.Hash) (OrderView, error) {
	var out OrderView
	return out, c.call(ctx, http.MethodGet, "/air/orders/"+orderKey.Hex(), nil, &out)
}

func (c *Client) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		p := &Problem{}
		if json.Unmarshal(raw, p) != nil || p.Status == 0 {
			return &Problem{Type: problemPrefix + "http", Status: resp.StatusCode, Title: http.StatusText(resp.StatusCode)}
		}
		return p
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return errors.Join(errors.New("aevumair: decode response"), err)
	}
	return nil
}
