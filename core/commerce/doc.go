// Package commerce holds the small, pure pieces the owner, the merchant and the vault must
// agree on byte for byte: the constraints an owner approves (hashed into the on-chain
// Intent.constraintsHash), the flight item a merchant commits to (hashed into Cart.itemsHash),
// the USD to tUSD8 demo conversion, and how order ids are derived. It does no I/O.
//
// Canonical JSON rule (used by Constraints.Hash and FlightItem.Hash): UTF-8, no insignificant
// whitespace, object keys in the struct's declared field order using the JSON tags as names,
// strings escaped as encoding/json does by default except that HTML escaping is disabled
// (<, > and & stay literal), no trailing newline, integers as plain decimals. The hash is
// keccak256 of those bytes. Other implementations (the web client) must reproduce them; see
// CanonicalJSON on each type and the golden vectors in the tests.
//
// Normalisation (trimming, case folding) happens in NormalizeConstraints and in Validate's
// strictness, never silently inside Hash: Hash is pure, so callers Validate first.
//
// Money is never a float. Amounts are uint128 base units (6 decimals for tUSD8) held as
// *big.Int, and USD/rate values travel as decimal strings.
package commerce
