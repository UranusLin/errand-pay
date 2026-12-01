package commerce

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// OrderID is keccak256(abi.encode(address merchant, bytes32 keccak256(utf8(quoteID)))): two
// 32-byte words, the address left-padded, then the quote id hash.
func OrderID(merchant common.Address, quoteID string) common.Hash {
	q := crypto.Keccak256Hash([]byte(quoteID))
	return crypto.Keccak256Hash(common.LeftPadBytes(merchant[:], 32), q[:])
}
