package commerce

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// KindFlight is the only task kind the main demo supports.
const KindFlight = "flight"

// Constraints is what the owner approves when creating a task. Its Hash goes on chain as
// Intent.constraintsHash. Field order is the canonical JSON key order; do not reorder.
type Constraints struct {
	Kind        string `json:"kind"`        // "flight"
	Origin      string `json:"origin"`      // IATA, upper case
	Destination string `json:"destination"` // IATA, upper case
	Date        string `json:"date"`        // YYYY-MM-DD
	Cabin       string `json:"cabin"`       // economy|premium_economy|business|first
	Adults      int    `json:"adults"`      // 1..4
	MaxStops    int    `json:"maxStops"`    // 0..2
	Note        string `json:"note"`        // free text shown to the owner, <= 280 runes
}

// ParseConstraints decodes JSON (keys in any order, unknown keys rejected). It does not
// validate; call Validate on the result.
func ParseConstraints(b []byte) (Constraints, error) {
	var c Constraints
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Constraints{}, fmt.Errorf("commerce: parse constraints: %w", err)
	}
	if dec.More() {
		return Constraints{}, errors.New("commerce: parse constraints: trailing data")
	}
	return c, nil
}

// NormalizeConstraints trims spaces, upper-cases IATA codes and lower-cases kind and cabin.
// Use it on user or LLM input before Validate; Hash never normalises.
func NormalizeConstraints(c Constraints) Constraints {
	c.Kind = strings.ToLower(strings.TrimSpace(c.Kind))
	c.Origin = strings.ToUpper(strings.TrimSpace(c.Origin))
	c.Destination = strings.ToUpper(strings.TrimSpace(c.Destination))
	c.Date = strings.TrimSpace(c.Date)
	c.Cabin = strings.ToLower(strings.TrimSpace(c.Cabin))
	c.Note = strings.TrimSpace(c.Note)
	return c
}

// Validate reports the first rule the constraints break. It is strict: it does not
// normalise (see NormalizeConstraints).
func (c Constraints) Validate() error {
	if c.Kind != KindFlight {
		return fmt.Errorf("kind %q: must be %q", c.Kind, KindFlight)
	}
	if err := checkIATA("origin", c.Origin); err != nil {
		return err
	}
	if err := checkIATA("destination", c.Destination); err != nil {
		return err
	}
	if c.Origin == c.Destination {
		return fmt.Errorf("origin and destination are both %s", c.Origin)
	}
	if err := checkDate("date", c.Date); err != nil {
		return err
	}
	if err := checkCabin(c.Cabin); err != nil {
		return err
	}
	if err := checkRange("adults", c.Adults, 1, 4); err != nil {
		return err
	}
	if err := checkRange("maxStops", c.MaxStops, 0, 2); err != nil {
		return err
	}
	if utf8.RuneCountInString(c.Note) > 280 {
		return errors.New("note: longer than 280 characters")
	}
	if !noControl(c.Note) {
		return errors.New("note: contains control characters or invalid UTF-8")
	}
	return nil
}

// CanonicalJSON returns the bytes that Hash covers.
func (c Constraints) CanonicalJSON() ([]byte, error) { return canonicalJSON(c) }

// Hash is keccak256 of the canonical JSON. It is pure and works on invalid values too, so
// callers must Validate first.
func (c Constraints) Hash() common.Hash {
	b, err := c.CanonicalJSON()
	if err != nil { // unreachable: only strings and ints
		panic(err)
	}
	return crypto.Keccak256Hash(b)
}
