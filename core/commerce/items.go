package commerce

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

var (
	offerIDRE      = regexp.MustCompile(`^[A-Za-z0-9_\-:.]+$`)
	carrierRE      = regexp.MustCompile(`^[A-Z0-9]{2,3}$`)
	flightNumberRE = regexp.MustCompile(`^[A-Z0-9]{1,8}$`)
)

// isCanonicalDecimal rejects leading zeros (a single 0 before the point is fine).
func isCanonicalDecimal(s string) bool {
	whole, _, ok := splitDecimal(s)
	return ok && (whole == "0" || whole[0] != '0')
}

// FlightItem is what the merchant commits to in a cart. Its Hash goes on chain as
// Cart.itemsHash. Field order is the canonical JSON key order; do not reorder.
type FlightItem struct {
	OfferID      string `json:"offerId"`
	Origin       string `json:"origin"`
	Destination  string `json:"destination"`
	Date         string `json:"date"` // YYYY-MM-DD, local departure date
	Cabin        string `json:"cabin"`
	Adults       int    `json:"adults"`
	Stops        int    `json:"stops"`
	DepartAt     string `json:"departAt"` // RFC 3339
	ArriveAt     string `json:"arriveAt"` // RFC 3339
	Carrier      string `json:"carrier"`
	FlightNumber string `json:"flightNumber"`
	PriceUSD     string `json:"priceUsd"` // decimal, exactly 2 fractional digits
	Rate         string `json:"rate"`     // tUSD8 per USD, positive decimal, <= 6 fractional digits
}

// CanonicalJSON returns the bytes that Hash covers.
func (i FlightItem) CanonicalJSON() ([]byte, error) { return canonicalJSON(i) }

// Hash is keccak256 of the canonical JSON. It is pure and works on invalid values too, so
// callers must Validate first.
func (i FlightItem) Hash() common.Hash {
	b, err := i.CanonicalJSON()
	if err != nil { // unreachable: only strings and ints
		panic(err)
	}
	return crypto.Keccak256Hash(b)
}

// ItemsHashMatches reports whether item hashes to itemsHash (the Cart.itemsHash check).
func ItemsHashMatches(item FlightItem, itemsHash common.Hash) bool {
	return item.Hash() == itemsHash
}

// Validate reports the first rule the item breaks.
func (i FlightItem) Validate() error {
	if err := checkText("offerId", i.OfferID); err != nil {
		return err
	}
	if !offerIDRE.MatchString(i.OfferID) || len(i.OfferID) > 128 {
		return fmt.Errorf("offerId %q: must be 1..128 characters of letters, digits, underscore, hyphen, colon or dot", i.OfferID)
	}
	if !carrierRE.MatchString(i.Carrier) {
		return fmt.Errorf("carrier %q: must be 2-3 characters of A-Z 0-9", i.Carrier)
	}
	if !flightNumberRE.MatchString(i.FlightNumber) {
		return fmt.Errorf("flightNumber %q: must be 1-8 characters of A-Z 0-9", i.FlightNumber)
	}
	if err := checkIATA("origin", i.Origin); err != nil {
		return err
	}
	if err := checkIATA("destination", i.Destination); err != nil {
		return err
	}
	if i.Origin == i.Destination {
		return fmt.Errorf("origin and destination are both %s", i.Origin)
	}
	if err := checkDate("date", i.Date); err != nil {
		return err
	}
	if err := checkCabin(i.Cabin); err != nil {
		return err
	}
	if err := checkRange("adults", i.Adults, 1, 4); err != nil {
		return err
	}
	if err := checkRange("stops", i.Stops, 0, 5); err != nil {
		return err
	}
	if err := checkRFC3339("departAt", i.DepartAt); err != nil {
		return err
	}
	if err := checkRFC3339("arriveAt", i.ArriveAt); err != nil {
		return err
	}
	if !isCanonicalDecimal(i.PriceUSD) || !isDecimal(i.PriceUSD, 2, 2) {
		return fmt.Errorf("priceUsd %q: must be a non-negative decimal with exactly 2 fractional digits", i.PriceUSD)
	}
	if !isCanonicalDecimal(i.Rate) || !isDecimal(i.Rate, 0, 6) || strings.HasSuffix(i.Rate, "0") && strings.Contains(i.Rate, ".") {
		return fmt.Errorf("rate %q: must be a canonical decimal (no leading zeros, no trailing fractional zeros) with at most 6 fractional digits", i.Rate)
	}
	if r, err := parseRate(i.Rate); err != nil || r.Sign() <= 0 {
		return fmt.Errorf("rate %q: must be positive", i.Rate)
	}
	return nil
}

// MismatchError names the first field where an item departs from the approved constraints.
type MismatchError struct {
	Field string
	Want  string
	Got   string
}

func (e *MismatchError) Error() string {
	return fmt.Sprintf("offer does not match approved constraints: %s want %s, got %s", e.Field, e.Want, e.Got)
}

// Satisfies checks the item against the owner's constraints: same route, date (the item's
// date field, and departAt must fall on that calendar date in the timestamp's own offset),
// cabin and adults, and stops <= MaxStops. It returns a *MismatchError for the first
// mismatching field, in that order.
func (i FlightItem) Satisfies(c Constraints) error {
	if i.Origin != c.Origin {
		return &MismatchError{"origin", c.Origin, i.Origin}
	}
	if i.Destination != c.Destination {
		return &MismatchError{"destination", c.Destination, i.Destination}
	}
	if i.Date != c.Date {
		return &MismatchError{"date", c.Date, i.Date}
	}
	dep, err := time.Parse(time.RFC3339, i.DepartAt)
	if err != nil {
		return &MismatchError{"departAt", c.Date, i.DepartAt}
	}
	if d := dep.Format("2006-01-02"); d != c.Date {
		return &MismatchError{"departAt", c.Date, i.DepartAt}
	}
	if i.Cabin != c.Cabin {
		return &MismatchError{"cabin", c.Cabin, i.Cabin}
	}
	if i.Adults != c.Adults {
		return &MismatchError{"adults", strconv.Itoa(c.Adults), strconv.Itoa(i.Adults)}
	}
	if i.Stops > c.MaxStops {
		return &MismatchError{"stops", "<= " + strconv.Itoa(c.MaxStops), strconv.Itoa(i.Stops)}
	}
	return nil
}
