package aevumair

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/UranusLin/errand-pay/core/commerce"
	"github.com/UranusLin/errand-pay/merchants/duffel"
)

const maxOffers = 10

var (
	rateRE     = regexp.MustCompile(`^(0|[1-9][0-9]*)(\.[0-9]{0,5}[1-9])?$`)
	totalRE    = regexp.MustCompile(`^(0|[1-9][0-9]{0,11})(\.[0-9]{1,6})?$`)
	markdownRE = regexp.MustCompile(`^0(\.[0-9]{1,6})?$`)
	localRE    = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}(:[0-9]{2})?$`)

	errZeroPrice = errors.New("price rounds to zero")
	million      = big.NewInt(1_000_000)
)

// scaled6 parses a non-negative decimal with at most 6 fractional digits into
// an integer number of millionths.
func scaled6(s string) *big.Int {
	whole, frac, _ := strings.Cut(s, ".")
	n, _ := new(big.Int).SetString(whole+frac+strings.Repeat("0", 6-len(frac)), 10)
	return n
}

func parseMarkdown(m string) (*big.Int, error) {
	if !markdownRE.MatchString(m) {
		return nil, errors.New("must be a decimal from 0 (inclusive) to 1 (exclusive) with at most 6 fractional digits")
	}
	return scaled6(m), nil
}

// markdownPrice returns total x (1 - markdown) in USD rounded half up to cents,
// e.g. ("268.00", "0.15") -> "227.80". Exact integer arithmetic, no floats.
func markdownPrice(total, markdown string) (string, error) {
	if !totalRE.MatchString(total) {
		return "", fmt.Errorf("offer total %q is not a plain decimal", total)
	}
	m, err := parseMarkdown(markdown)
	if err != nil {
		return "", err
	}
	// cents = total_micro * (1e6 - m_micro) / 1e10, rounded half up.
	num := new(big.Int).Mul(scaled6(total), new(big.Int).Sub(million, m))
	den := big.NewInt(10_000_000_000)
	num.Mul(num, big.NewInt(2)).Add(num, den)
	cents := num.Quo(num, den.Mul(den, big.NewInt(2)))
	return formatCents(cents), nil
}

func formatCents(c *big.Int) string {
	s := c.String()
	if len(s) < 3 {
		s = strings.Repeat("0", 3-len(s)) + s
	}
	return s[:len(s)-2] + "." + s[len(s)-2:]
}

// itemTime renders a segment time for a FlightItem. Duffel gives airport-local
// wall time without an offset; we label it Z (we have no airport time zones),
// which keeps the local calendar date for Satisfies. An explicit offset, when
// present, is kept as is.
func itemTime(t time.Time, local string) (rfc string, date string, err error) {
	if !t.IsZero() {
		return t.Format(time.RFC3339), t.Format("2006-01-02"), nil
	}
	if !localRE.MatchString(local) {
		return "", "", fmt.Errorf("segment time %q is not a local date-time", local)
	}
	if len(local) == len("2006-01-02T15:04") {
		local += ":00"
	}
	if _, err := time.Parse("2006-01-02T15:04:05", local); err != nil {
		return "", "", fmt.Errorf("segment time %q: %w", local, err)
	}
	return local + "Z", local[:10], nil
}

// offerToItem expresses a Duffel offer as the FlightItem we commit to in a
// cart: one-way, USD only, at most 4 adults, priced at the Duffel total minus
// the markdown. Any offer that cannot be expressed as a valid item is an error.
func offerToItem(o duffel.Offer, rate, markdown string) (commerce.FlightItem, error) {
	if len(o.Slices) != 1 {
		return commerce.FlightItem{}, fmt.Errorf("offer %s: %d slices, want one-way", o.ID, len(o.Slices))
	}
	if o.Currency != "USD" {
		return commerce.FlightItem{}, fmt.Errorf("offer %s: currency %q (only USD offers are used)", o.ID, o.Currency)
	}
	if n := len(o.PassengerIDs); n < 1 || n > 4 {
		return commerce.FlightItem{}, fmt.Errorf("offer %s: %d passengers", o.ID, n)
	}
	s := o.Slices[0]
	dep, date, err := itemTime(s.DepartAt, s.LocalDepartAt)
	if err != nil {
		return commerce.FlightItem{}, fmt.Errorf("offer %s: %w", o.ID, err)
	}
	arr, _, err := itemTime(s.ArriveAt, s.LocalArriveAt)
	if err != nil {
		return commerce.FlightItem{}, fmt.Errorf("offer %s: %w", o.ID, err)
	}
	price, err := markdownPrice(o.TotalAmount, markdown)
	if err != nil {
		return commerce.FlightItem{}, fmt.Errorf("offer %s: %w", o.ID, err)
	}
	amount, err := commerce.ToBaseUnits(price, rate)
	if err != nil {
		return commerce.FlightItem{}, fmt.Errorf("offer %s: %w", o.ID, err)
	}
	if amount.Sign() == 0 {
		return commerce.FlightItem{}, fmt.Errorf("offer %s: %w", o.ID, errZeroPrice)
	}
	item := commerce.FlightItem{
		OfferID: o.ID, Origin: s.Origin, Destination: s.Destination, Date: date, Cabin: o.Cabin,
		Adults: len(o.PassengerIDs), Stops: s.Stops, DepartAt: dep, ArriveAt: arr,
		Carrier: s.Carrier, FlightNumber: s.FlightNumber, PriceUSD: price, Rate: rate,
	}
	if err := item.Validate(); err != nil {
		return commerce.FlightItem{}, fmt.Errorf("offer %s: %w", o.ID, err)
	}
	return item, nil
}

// OfferView is one search result.
type OfferView struct {
	OfferID   string              `json:"offerId"`
	Item      commerce.FlightItem `json:"item"`
	PriceUSD  string              `json:"priceUsd"`
	Amount    string              `json:"amount"` // tUSD8 base units, decimal string
	Display   string              `json:"display"`
	ExpiresAt string              `json:"expiresAt,omitempty"` // Duffel offer expiry, RFC 3339
}

func viewOf(item commerce.FlightItem, expires time.Time) (OfferView, *big.Int, error) {
	amount, err := commerce.ToBaseUnits(item.PriceUSD, item.Rate)
	if err != nil {
		return OfferView{}, nil, err
	}
	v := OfferView{
		OfferID: item.OfferID, Item: item, PriceUSD: item.PriceUSD, Amount: amount.String(),
		Display: commerce.FormatDual(item.PriceUSD, amount, item.Rate),
	}
	if !expires.IsZero() {
		v.ExpiresAt = expires.UTC().Format(time.RFC3339)
	}
	return v, amount, nil
}

// Skipped counts search offers not sold, by reason.
type Skipped struct {
	NotBookable int `json:"notBookable"` // owner not in AIR_BOOKABLE_OWNERS (in test mode only ZZ books)
	Invalid     int `json:"invalid"`     // not expressible as a valid FlightItem
	NonUSD      int `json:"nonUsd"`      // priced in another currency (no FX in the demo)
}

// mapOffers turns Duffel offers into at most 10 views, cheapest first. Offers
// of non-bookable owners, in other currencies or not expressible as a valid
// item are counted in skipped; valid ones that do not satisfy the search
// constraints (stops, cabin, adults) are dropped.
func mapOffers(offers []duffel.Offer, c commerce.Constraints, rate, markdown string, bookable func(string) bool) (views []OfferView, skipped Skipped) {
	type ranked struct {
		v      OfferView
		amount *big.Int
	}
	var rs []ranked
	for _, o := range offers {
		if !bookable(o.OwnerIATA) {
			skipped.NotBookable++
			continue
		}
		if o.Currency != "USD" {
			skipped.NonUSD++
			continue
		}
		item, err := offerToItem(o, rate, markdown)
		if err != nil {
			skipped.Invalid++
			continue
		}
		if item.Satisfies(c) != nil {
			continue
		}
		v, amt, err := viewOf(item, o.ExpiresAt)
		if err != nil {
			skipped.Invalid++
			continue
		}
		rs = append(rs, ranked{v, amt})
	}
	sort.SliceStable(rs, func(i, j int) bool {
		if c := rs[i].amount.Cmp(rs[j].amount); c != 0 {
			return c < 0
		}
		return rs[i].v.OfferID < rs[j].v.OfferID
	})
	for i, r := range rs {
		if i == maxOffers {
			break
		}
		views = append(views, r.v)
	}
	return views, skipped
}
