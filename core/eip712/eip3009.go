package eip712

import (
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

var (
	transferAuthTypeHash = crypto.Keccak256Hash([]byte(
		"TransferWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)"))
	receiveAuthTypeHash = crypto.Keccak256Hash([]byte(
		"ReceiveWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)"))
)

func authDigest(d Domain, typeHash common.Hash, from, to common.Address, value *big.Int, validAfter, validBefore uint64, nonce common.Hash) (common.Hash, error) {
	val, err := u256("auth.value", value)
	if err != nil {
		return common.Hash{}, err
	}
	return typed(d, words(
		wordHash(typeHash),
		wordAddr(from),
		wordAddr(to),
		val,
		wordU64(validAfter),
		wordU64(validBefore),
		wordHash(nonce),
	)), nil
}

// TransferAuthDigest is the EIP-3009 TransferWithAuthorization digest.
func TransferAuthDigest(d Domain, from, to common.Address, value *big.Int, validAfter, validBefore uint64, nonce common.Hash) (common.Hash, error) {
	return authDigest(d, transferAuthTypeHash, from, to, value, validAfter, validBefore, nonce)
}

// ReceiveAuthDigest is the EIP-3009 ReceiveWithAuthorization digest.
func ReceiveAuthDigest(d Domain, from, to common.Address, value *big.Int, validAfter, validBefore uint64, nonce common.Hash) (common.Hash, error) {
	return authDigest(d, receiveAuthTypeHash, from, to, value, validAfter, validBefore, nonce)
}
