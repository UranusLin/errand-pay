package eip712

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

var domainTypeHash = crypto.Keccak256Hash(
	[]byte("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"))

// Domain is an EIP-712 domain with the standard four fields.
type Domain struct {
	Name              string
	Version           string
	ChainID           uint64
	VerifyingContract common.Address
}

// Separator returns the EIP-712 domain separator.
func (d Domain) Separator() common.Hash {
	return words(
		wordHash(domainTypeHash),
		wordHash(crypto.Keccak256Hash([]byte(d.Name))),
		wordHash(crypto.Keccak256Hash([]byte(d.Version))),
		wordU64(d.ChainID),
		wordAddr(d.VerifyingContract),
	)
}

// VaultDomain is the AgentVault domain ("AgentVault", "1").
func VaultDomain(chainID uint64, vault common.Address) Domain {
	return Domain{Name: "AgentVault", Version: "1", ChainID: chainID, VerifyingContract: vault}
}

// ChannelDomain is the PaymentChannel domain ("EVM Payment Channel", "1").
func ChannelDomain(chainID uint64, channel common.Address) Domain {
	return Domain{Name: "EVM Payment Channel", Version: "1", ChainID: chainID, VerifyingContract: channel}
}

// TokenDomain is the tUSD8 domain ("tUSD8", "2").
func TokenDomain(chainID uint64, token common.Address) Domain {
	return Domain{Name: "tUSD8", Version: "2", ChainID: chainID, VerifyingContract: token}
}
