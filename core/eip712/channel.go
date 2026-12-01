package eip712

import (
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

var voucherTypeHash = crypto.Keccak256Hash(
	[]byte("Voucher(bytes32 channelId,uint128 cumulativeAmount)"))

// VoucherDigest equals channel.getVoucherDigest(channelId, cumulativeAmount).
func VoucherDigest(d Domain, channelID common.Hash, cumulative *big.Int) (common.Hash, error) {
	cum, err := u128("voucher.cumulative", cumulative)
	if err != nil {
		return common.Hash{}, err
	}
	return typed(d, words(wordHash(voucherTypeHash), wordHash(channelID), cum)), nil
}
