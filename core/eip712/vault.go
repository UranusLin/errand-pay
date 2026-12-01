package eip712

import (
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// Typehash strings are copied verbatim from contracts/src/libraries/VaultTypes.sol.
var (
	ownerOpTypeHash = crypto.Keccak256Hash(
		[]byte("OwnerOp(bytes32 dataHash,uint256 nonce,uint64 deadline)"))
	intentTypeHash = crypto.Keccak256Hash([]byte(
		"Intent(bytes32 taskId,address sessionKey,uint128 budget,uint128 hotAllowance,uint64 expiry,address[] merchants,uint128 maxPerPurchase,bytes32 constraintsHash)"))
	sessionOpTypeHash = crypto.Keccak256Hash(
		[]byte("SessionOp(bytes32 taskId,bytes32 actionHash,uint256 nonce,uint64 deadline)"))
	cartTypeHash = crypto.Keccak256Hash([]byte(
		"Cart(bytes32 taskId,bytes32 intentHash,bytes32 orderId,address merchant,uint128 amount,bytes32 itemsHash,uint64 fulfillBy,uint64 expiry)"))
)

// Function selectors of the AgentVault session ops (full signatures incl. the SessionAuth tuple).
var (
	selOpenChannel = selector("openChannel((bytes32,uint256,uint64,bytes),address,uint128,bytes32)")
	selTopUp       = selector("topUpChannel((bytes32,uint256,uint64,bytes),bytes32,uint128)")
	selFundHot     = selector("fundHot((bytes32,uint256,uint64,bytes),uint128)")
	selPayCart     = selector("payCart((bytes32,uint256,uint64,bytes),(bytes32,bytes32,bytes32,address,uint128,bytes32,uint64,uint64),bytes)")
)

// Intent mirrors VaultTypes.Intent.
type Intent struct {
	TaskID          common.Hash
	SessionKey      common.Address
	Budget          *big.Int // uint128
	HotAllowance    *big.Int // uint128
	Expiry          uint64
	Merchants       []common.Address
	MaxPerPurchase  *big.Int // uint128
	ConstraintsHash common.Hash
}

// Cart mirrors VaultTypes.Cart.
type Cart struct {
	TaskID, IntentHash, OrderID common.Hash
	Merchant                    common.Address
	Amount                      *big.Int // uint128
	ItemsHash                   common.Hash
	FulfillBy, Expiry           uint64
}

// IntentStructHash equals vault.intentHashOf(intent): the struct hash, without a domain.
func IntentStructHash(i Intent) (common.Hash, error) {
	budget, err := u128("intent.budget", i.Budget)
	if err != nil {
		return common.Hash{}, err
	}
	hot, err := u128("intent.hotAllowance", i.HotAllowance)
	if err != nil {
		return common.Hash{}, err
	}
	maxPer, err := u128("intent.maxPerPurchase", i.MaxPerPurchase)
	if err != nil {
		return common.Hash{}, err
	}
	// EIP-712 address[]: keccak256 of the concatenated 32-byte padded elements.
	var packed []byte
	for _, m := range i.Merchants {
		packed = append(packed, wordAddr(m)...)
	}
	return words(
		wordHash(intentTypeHash),
		wordHash(i.TaskID),
		wordAddr(i.SessionKey),
		budget,
		hot,
		wordU64(i.Expiry),
		wordHash(crypto.Keccak256Hash(packed)),
		maxPer,
		wordHash(i.ConstraintsHash),
	), nil
}

// CartDigest equals vault.cartHashOf(cart): the full EIP-712 digest the merchant signs.
func CartDigest(d Domain, c Cart) (common.Hash, error) {
	amount, err := u128("cart.amount", c.Amount)
	if err != nil {
		return common.Hash{}, err
	}
	return typed(d, words(
		wordHash(cartTypeHash),
		wordHash(c.TaskID),
		wordHash(c.IntentHash),
		wordHash(c.OrderID),
		wordAddr(c.Merchant),
		amount,
		wordHash(c.ItemsHash),
		wordU64(c.FulfillBy),
		wordU64(c.Expiry),
	)), nil
}

// OwnerOpDigest is the digest the vault owner signs over `data` (hashed inside).
func OwnerOpDigest(d Domain, data []byte, nonce *big.Int, deadline uint64) (common.Hash, error) {
	n, err := u256("ownerOp.nonce", nonce)
	if err != nil {
		return common.Hash{}, err
	}
	return typed(d, words(
		wordHash(ownerOpTypeHash),
		wordHash(crypto.Keccak256Hash(data)),
		n,
		wordU64(deadline),
	)), nil
}

// SessionOpDigest is the digest a session key signs for a task-scoped action.
func SessionOpDigest(d Domain, taskID, actionHash common.Hash, nonce *big.Int, deadline uint64) (common.Hash, error) {
	n, err := u256("sessionOp.nonce", nonce)
	if err != nil {
		return common.Hash{}, err
	}
	return typed(d, words(
		wordHash(sessionOpTypeHash),
		wordHash(taskID),
		wordHash(actionHash),
		n,
		wordU64(deadline),
	)), nil
}

// ActionOpenChannel is keccak256(abi.encode(openChannel.selector, payee, deposit, salt)).
func ActionOpenChannel(payee common.Address, deposit *big.Int, salt common.Hash) (common.Hash, error) {
	dep, err := u128("openChannel.deposit", deposit)
	if err != nil {
		return common.Hash{}, err
	}
	return words(wordSelector(selOpenChannel), wordAddr(payee), dep, wordHash(salt)), nil
}

// ActionTopUpChannel is keccak256(abi.encode(topUpChannel.selector, channelId, amount)).
func ActionTopUpChannel(channelID common.Hash, amount *big.Int) (common.Hash, error) {
	amt, err := u128("topUpChannel.amount", amount)
	if err != nil {
		return common.Hash{}, err
	}
	return words(wordSelector(selTopUp), wordHash(channelID), amt), nil
}

// ActionFundHot is keccak256(abi.encode(fundHot.selector, amount)).
func ActionFundHot(amount *big.Int) (common.Hash, error) {
	amt, err := u128("fundHot.amount", amount)
	if err != nil {
		return common.Hash{}, err
	}
	return words(wordSelector(selFundHot), amt), nil
}

// ActionPayCart is keccak256(abi.encode(payCart.selector, cartDigest)).
func ActionPayCart(cartDigest common.Hash) common.Hash {
	return words(wordSelector(selPayCart), wordHash(cartDigest))
}
