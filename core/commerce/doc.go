// Package commerce holds the small, pure pieces the owner, the merchant and the vault must
// agree on byte for byte: the constraints an owner approves (hashed into the on-chain
// Intent.constraintsHash), the flight item a merchant commits to (hashed into Cart.itemsHash),
// the USD to tUSD8 demo conversion, and how order ids are derived. It does no I/O.
//
// # Canonical JSON
//
// Used by Constraints.Hash and FlightItem.Hash: UTF-8, no insignificant whitespace, object keys
// in the struct's declared field order using the JSON tags as names, strings escaped as
// encoding/json does by default except that HTML escaping is disabled (<, > and & stay
// literal), no trailing newline, integers as plain decimals. The hash is keccak256 of those
// bytes. CanonicalJSON on each type returns exactly what is hashed.
//
// JavaScript recipe: build a plain object inserting the keys in the order below, then
// JSON.stringify(obj) (no spacer, no replacer) and keccak256 its UTF-8 bytes. For values that
// pass Validate the two encoders agree, because Validate bans every character on which they
// differ: control characters (Cc), U+2028 and U+2029 (Go escapes, JS does not), format
// characters (Cf), invalid UTF-8 / lone surrogates, and leading or trailing whitespace; and
// numbers are small integers. Go's HTML escaping is switched off to match JS. Do not
// re-format DepartAt, ArriveAt, PriceUSD or Rate: they are opaque strings, hashed as given.
//
// Key order, Constraints: kind, origin, destination, date, cabin, adults, maxStops, note.
// Key order, FlightItem: offerId, origin, destination, date, cabin, adults, stops, departAt,
// arriveAt, carrier, flightNumber, priceUsd, rate.
//
// Golden vector, Constraints:
//
//	{"kind":"flight","origin":"TPE","destination":"NRT","date":"2026-12-20","cabin":"economy","adults":1,"maxStops":0,"note":"window seat if possible"}
//	keccak256 = 0x7782a8e977dd1e1bba1a7b42c8c75c5a45796facc79b358d064670951987917e
//
// Golden vector, FlightItem:
//
//	{"offerId":"off_123","origin":"TPE","destination":"NRT","date":"2026-12-20","cabin":"economy","adults":1,"stops":0,"departAt":"2026-12-20T08:30:00+08:00","arriveAt":"2026-12-20T12:45:00+09:00","carrier":"JL","flightNumber":"JL802","priceUsd":"268.00","rate":"0.01"}
//	keccak256 = 0xb3a05ca7d1f2eafa20cba644c6f6071b3fb5e61eb3aaeaa8cead8947902c04e5
//
// # Validation
//
// Normalisation (trimming, case folding) happens in NormalizeConstraints and in Validate's
// strictness, never silently inside Hash: Hash is pure, so callers Validate first. Every
// free-text string that enters a hash passes one shared predicate (valid UTF-8, no Cc, no
// U+2028/U+2029, no Cf, no leading/trailing whitespace). FlightItem timestamps must be RFC 3339
// with no fractional seconds and an explicit Z or numeric offset; PriceUSD and Rate must be in
// canonical decimal form.
//
// Money is never a float. Amounts are uint128 base units (6 decimals for tUSD8) held as
// *big.Int, and USD/rate values travel as decimal strings.
package commerce
