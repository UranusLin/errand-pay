package aevumair

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/UranusLin/errand-pay/core/commerce"
	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/merchants/duffel"
)

// maxLiveQuotesPerVault bounds unpaid, unexpired quotes per vault so a caller
// cannot fill the table.
const maxLiveQuotesPerVault = 20

var offerIDRE = regexp.MustCompile(`^[A-Za-z0-9_\-:.]{1,128}$`)

// apiError is a handler-level failure rendered as problem+json.
type apiError struct {
	status int
	slug   string
	detail string
	err    error
}

func (e *apiError) Error() string {
	if e.err != nil {
		return e.slug + ": " + e.detail + ": " + e.err.Error()
	}
	return e.slug + ": " + e.detail
}

func (e *apiError) Unwrap() error { return e.err }

func badRequest(detail string) *apiError {
	return &apiError{http.StatusBadRequest, "validation", detail, nil}
}

func upstream(what string, err error) *apiError {
	return &apiError{http.StatusBadGateway, "upstream", what + " is unavailable", err}
}

// search validates the request like an owner's constraints, asks Duffel and
// re-shapes the offers.
func (s *Service) search(ctx context.Context, req SearchRequest) (SearchResponse, error) {
	if req.Adults == 0 {
		req.Adults = 1
	}
	if req.Cabin == "" {
		req.Cabin = "economy"
	}
	c := commerce.NormalizeConstraints(commerce.Constraints{
		Kind: commerce.KindFlight, Origin: req.Origin, Destination: req.Destination, Date: req.Date,
		Cabin: req.Cabin, Adults: req.Adults, MaxStops: req.MaxStops,
	})
	if err := c.Validate(); err != nil {
		return SearchResponse{}, badRequest(err.Error())
	}
	// "Past" in every time zone: before the UTC date twelve hours ago.
	if c.Date < s.now().UTC().Add(-12*time.Hour).Format("2006-01-02") {
		return SearchResponse{}, badRequest("date " + c.Date + " is in the past")
	}
	offers, err := s.duffel.SearchOffers(ctx, duffel.OfferQuery{
		Origin: c.Origin, Destination: c.Destination, Date: c.Date, Cabin: c.Cabin, Adults: c.Adults,
	})
	if err != nil {
		s.log.Warn("duffel search failed", "err", err)
		return SearchResponse{}, upstream("flight search", err)
	}
	views, skipped := mapOffers(offers, c, s.cfg.Rate, s.cfg.Markdown, s.cfg.bookable)
	if views == nil {
		views = []OfferView{}
	}
	return SearchResponse{Offers: views, Skipped: skipped}, nil
}

func newQuoteID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// quote re-fetches the offer for a fresh price, builds the item and amount
// from that (never from a search response or the request), signs the cart for
// the buyer's vault and stores the quote.
func (s *Service) quote(ctx context.Context, req QuoteRequest) (QuoteResponse, error) {
	switch {
	case !offerIDRE.MatchString(req.OfferID):
		return QuoteResponse{}, badRequest("offerId must be 1-128 characters of letters, digits, _ - : .")
	case req.Vault == (common.Address{}):
		return QuoteResponse{}, badRequest("vault is required")
	case req.TaskID == (common.Hash{}):
		return QuoteResponse{}, badRequest("taskId must be a non-zero 32-byte hex value")
	case req.IntentHash == (common.Hash{}):
		return QuoteResponse{}, badRequest("intentHash must be a non-zero 32-byte hex value")
	}
	n, err := s.store.liveQuotes(ctx, req.Vault)
	if err != nil {
		return QuoteResponse{}, err
	}
	if n >= maxLiveQuotesPerVault {
		return QuoteResponse{}, &apiError{
			http.StatusTooManyRequests, "too-many-quotes",
			fmt.Sprintf("at most %d unpaid quotes per vault; wait for some to expire", maxLiveQuotesPerVault), nil,
		}
	}
	ok, err := s.chain.IsFactoryVault(ctx, req.Vault)
	if err != nil {
		return QuoteResponse{}, upstream("chain", err)
	}
	if !ok {
		return QuoteResponse{}, &apiError{http.StatusUnprocessableEntity, "unknown-vault", "vault is not an AgentVault created by the Errand factory", nil}
	}

	offer, err := s.duffel.GetOffer(ctx, req.OfferID)
	if err != nil {
		var ae *duffel.APIError
		switch {
		case duffel.IsOfferExpired(err):
			return QuoteResponse{}, &apiError{http.StatusConflict, "offer-expired", "the offer has expired; search again", nil}
		case errors.As(err, &ae) && (ae.Status == http.StatusNotFound || ae.Code == "not_found"):
			return QuoteResponse{}, &apiError{http.StatusNotFound, "offer-not-found", "unknown offer", nil}
		}
		s.log.Warn("duffel get offer failed", "err", err)
		return QuoteResponse{}, upstream("flight offers", err)
	}
	if !s.cfg.bookable(offer.OwnerIATA) {
		return QuoteResponse{}, &apiError{
			http.StatusUnprocessableEntity, "offer-not-bookable",
			"this airline cannot be booked by this merchant (AIR_BOOKABLE_OWNERS)", nil,
		}
	}
	now := s.now()
	if !offer.ExpiresAt.IsZero() && offer.ExpiresAt.Before(now.Add(time.Minute)) {
		return QuoteResponse{}, &apiError{http.StatusConflict, "offer-expired", "the offer has expired; search again", nil}
	}
	item, err := offerToItem(offer, s.cfg.Rate, s.cfg.Markdown)
	if err != nil {
		return QuoteResponse{}, &apiError{http.StatusUnprocessableEntity, "offer-unusable", "this offer cannot be sold as a cart", err}
	}
	amount, err := commerce.ToBaseUnits(item.PriceUSD, item.Rate)
	if err != nil {
		return QuoteResponse{}, err
	}
	head, err := s.cachedHead(ctx)
	if err != nil {
		return QuoteResponse{}, upstream("chain", err)
	}

	ttl := s.cfg.QuoteTTL
	if !offer.ExpiresAt.IsZero() {
		// Do not sell a cart that outlives the Duffel offer.
		if left := offer.ExpiresAt.Sub(now) - 30*time.Second; left < ttl {
			ttl = left
		}
	}
	quoteID, err := newQuoteID()
	if err != nil {
		return QuoteResponse{}, err
	}
	cart := eip712.Cart{
		TaskID: req.TaskID, IntentHash: req.IntentHash, OrderID: commerce.OrderID(s.merchant, quoteID), Merchant: s.merchant,
		Amount: amount, ItemsHash: item.Hash(),
		FulfillBy: head.Time + uint64(s.cfg.FulfilWindow/time.Second),
		Expiry:    head.Time + uint64(ttl/time.Second),
	}
	digest, err := eip712.CartDigest(eip712.VaultDomain(s.cfg.ChainID, req.Vault), cart)
	if err != nil {
		return QuoteResponse{}, err
	}
	sig, err := eip712.Sign(digest, s.key)
	if err != nil {
		return QuoteResponse{}, err
	}
	resp := QuoteResponse{
		QuoteID: quoteID, OrderKey: orderKeyOf(req.Vault, cart.OrderID), Cart: cartView(cart), MerchantSig: sig, Item: item,
		Display:   commerce.FormatDual(item.PriceUSD, amount, item.Rate),
		ExpiresAt: time.Unix(int64(cart.Expiry), 0).UTC().Format(time.RFC3339),
	}
	if err := s.store.insertQuote(ctx, quoteRow{
		QuoteID: quoteID, OrderID: cart.OrderID, OrderKey: resp.OrderKey, Vault: req.Vault, TaskID: req.TaskID,
		IntentHash: req.IntentHash, Cart: resp.Cart, Item: item, Amount: amount, FulfillBy: cart.FulfillBy, Expiry: cart.Expiry,
		Sig: sig, OfferID: offer.ID, DuffelTotal: offer.TotalAmount, DuffelCurrency: offer.Currency,
		PassengerIDs: offer.PassengerIDs, ExpiresAt: now.Add(ttl),
	}); err != nil {
		return QuoteResponse{}, err
	}
	s.log.Info("quoted", "quoteId", quoteID, "orderKey", resp.OrderKey.Hex(), "offer", offer.ID, "priceUsd", item.PriceUSD)
	return resp, nil
}

// orderView answers GET /air/orders/{orderKey} from this merchant's rows only.
func (s *Service) orderView(ctx context.Context, key common.Hash) (OrderView, error) {
	r, err := s.store.order(ctx, key)
	if errors.Is(err, errNotFound) {
		q, qerr := s.store.quoteByOrderKey(ctx, key)
		if qerr != nil {
			return OrderView{}, qerr
		}
		v := OrderView{OrderKey: key, Status: "quoted", State: "quoted", QuoteID: q.QuoteID, QuotedOfferID: q.Item.OfferID}
		if !q.ExpiresAt.After(s.now()) {
			v.Status = "expired"
		}
		return v, nil
	}
	if err != nil {
		return OrderView{}, err
	}
	v := OrderView{
		OrderKey: key, State: r.Status, Status: r.Status, BookingReference: r.BookingRef, Hold: r.Hold,
		Failure: r.Failure, FailureText: failureText(r.Failure),
		FulfilTx: r.FulfilTx, ReleaseTx: r.ReleaseTx, CancelTx: r.CancelTx, DuffelOfferID: r.OfferID, Rebooked: r.Rebook == "done",
	}
	if r.QuoteID != nil {
		v.QuoteID = *r.QuoteID
		if q, err := s.store.quoteByID(ctx, *r.QuoteID); err == nil {
			v.QuotedOfferID = q.Item.OfferID
		}
	}
	switch r.Status {
	case stBooked:
		v.Status = "booking" // booked with Duffel, fulfilment on chain pending
	case stFulfilled:
		if o, err := s.chain.EscrowOrder(ctx, key, 0); err == nil && o.Status == EscrowDisputed {
			v.Status = "disputed"
		}
	case stCancelled:
		if r.Refunded {
			v.Status = "refunded" // refunded on chain before we booked (deadline refund) or by the arbiter
		}
	}
	return v, nil
}
