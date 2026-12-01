// Code generated - DO NOT EDIT.
// This file is a generated binding and any manual changes will be lost.

package bindings

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"time"

	ethereum "github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/event"
)

// Reference imports to suppress errors if they are not otherwise used.
var (
	_ = errors.New
	_ = big.NewInt
	_ = strings.NewReader
	_ = ethereum.NotFound
	_ = bind.Bind
	_ = common.Big1
	_ = types.BloomLookup
	_ = event.NewSubscription
	_ = abi.ConvertType
	_ = time.Tick
	_ = context.Background
)

// AgentVaultApproval is an auto generated low-level Go binding around an user-defined struct.
type AgentVaultApproval struct {
	TaskId    [32]byte
	OrderId   [32]byte
	Merchant  common.Address
	Amount    *big.Int
	FulfillBy uint64
	CreatedAt uint64
	Status    uint8
}

// AgentVaultSessionAuth is an auto generated low-level Go binding around an user-defined struct.
type AgentVaultSessionAuth struct {
	TaskId    [32]byte
	Nonce     *big.Int
	Deadline  uint64
	Signature []byte
}

// AgentVaultTask is an auto generated low-level Go binding around an user-defined struct.
type AgentVaultTask struct {
	SessionKey     common.Address
	Budget         *big.Int
	Spent          *big.Int
	HotAllowance   *big.Int
	HotUsed        *big.Int
	MaxPerPurchase *big.Int
	Expiry         uint64
	IntentHash     [32]byte
	Closed         bool
}

// VaultTypesCart is an auto generated low-level Go binding around an user-defined struct.
type VaultTypesCart struct {
	TaskId     [32]byte
	IntentHash [32]byte
	OrderId    [32]byte
	Merchant   common.Address
	Amount     *big.Int
	ItemsHash  [32]byte
	FulfillBy  uint64
	Expiry     uint64
}

// VaultTypesIntent is an auto generated low-level Go binding around an user-defined struct.
type VaultTypesIntent struct {
	TaskId          [32]byte
	SessionKey      common.Address
	Budget          *big.Int
	HotAllowance    *big.Int
	Expiry          uint64
	Merchants       []common.Address
	MaxPerPurchase  *big.Int
	ConstraintsHash [32]byte
}

// VaultTypesRules is an auto generated low-level Go binding around an user-defined struct.
type VaultTypesRules struct {
	DailyLimit           *big.Int
	AutoApproveThreshold *big.Int
	Paused               bool
}

// AgentVaultMetaData contains all meta data concerning the AgentVault contract.
var AgentVaultMetaData = &bind.MetaData{
	ABI: "[{\"type\":\"constructor\",\"inputs\":[{\"name\":\"owner_\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"token_\",\"type\":\"address\",\"internalType\":\"contractIERC20\"},{\"name\":\"channel_\",\"type\":\"address\",\"internalType\":\"contractPaymentChannel\"},{\"name\":\"escrow_\",\"type\":\"address\",\"internalType\":\"contractEscrow\"},{\"name\":\"initialRules\",\"type\":\"tuple\",\"internalType\":\"structVaultTypes.Rules\",\"components\":[{\"name\":\"dailyLimit\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"autoApproveThreshold\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"paused\",\"type\":\"bool\",\"internalType\":\"bool\"}]}],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"APPROVAL_TTL\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"uint64\",\"internalType\":\"uint64\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"MAX_CHANNELS_PER_TASK\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"approvalCount\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"approve\",\"inputs\":[{\"name\":\"id\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"cartHashOf\",\"inputs\":[{\"name\":\"cart\",\"type\":\"tuple\",\"internalType\":\"structVaultTypes.Cart\",\"components\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"intentHash\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"orderId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"merchant\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"amount\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"itemsHash\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"fulfillBy\",\"type\":\"uint64\",\"internalType\":\"uint64\"},{\"name\":\"expiry\",\"type\":\"uint64\",\"internalType\":\"uint64\"}]}],\"outputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"channel\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"contractPaymentChannel\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"channelTask\",\"inputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"closeTask\",\"inputs\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"confirmOrder\",\"inputs\":[{\"name\":\"orderKey\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"createTask\",\"inputs\":[{\"name\":\"intent\",\"type\":\"tuple\",\"internalType\":\"structVaultTypes.Intent\",\"components\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"sessionKey\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"budget\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"hotAllowance\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"expiry\",\"type\":\"uint64\",\"internalType\":\"uint64\"},{\"name\":\"merchants\",\"type\":\"address[]\",\"internalType\":\"address[]\"},{\"name\":\"maxPerPurchase\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"constraintsHash\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}]}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"disputeOrder\",\"inputs\":[{\"name\":\"orderKey\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"eip712Domain\",\"inputs\":[],\"outputs\":[{\"name\":\"fields\",\"type\":\"bytes1\",\"internalType\":\"bytes1\"},{\"name\":\"name\",\"type\":\"string\",\"internalType\":\"string\"},{\"name\":\"version\",\"type\":\"string\",\"internalType\":\"string\"},{\"name\":\"chainId\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"verifyingContract\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"salt\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"extensions\",\"type\":\"uint256[]\",\"internalType\":\"uint256[]\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"escrow\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"contractEscrow\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"executeOwnerOp\",\"inputs\":[{\"name\":\"data\",\"type\":\"bytes\",\"internalType\":\"bytes\"},{\"name\":\"nonce\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"deadline\",\"type\":\"uint64\",\"internalType\":\"uint64\"},{\"name\":\"signature\",\"type\":\"bytes\",\"internalType\":\"bytes\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"expireApproval\",\"inputs\":[{\"name\":\"id\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"fundHot\",\"inputs\":[{\"name\":\"a\",\"type\":\"tuple\",\"internalType\":\"structAgentVault.SessionAuth\",\"components\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"nonce\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"deadline\",\"type\":\"uint64\",\"internalType\":\"uint64\"},{\"name\":\"signature\",\"type\":\"bytes\",\"internalType\":\"bytes\"}]},{\"name\":\"amount\",\"type\":\"uint128\",\"internalType\":\"uint128\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"getApproval\",\"inputs\":[{\"name\":\"id\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"outputs\":[{\"name\":\"\",\"type\":\"tuple\",\"internalType\":\"structAgentVault.Approval\",\"components\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"orderId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"merchant\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"amount\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"fulfillBy\",\"type\":\"uint64\",\"internalType\":\"uint64\"},{\"name\":\"createdAt\",\"type\":\"uint64\",\"internalType\":\"uint64\"},{\"name\":\"status\",\"type\":\"uint8\",\"internalType\":\"enumAgentVault.ApprovalStatus\"}]}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"getOwnerOpDigest\",\"inputs\":[{\"name\":\"dataHash\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"nonce\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"deadline\",\"type\":\"uint64\",\"internalType\":\"uint64\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"getTask\",\"inputs\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[{\"name\":\"\",\"type\":\"tuple\",\"internalType\":\"structAgentVault.Task\",\"components\":[{\"name\":\"sessionKey\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"budget\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"spent\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"hotAllowance\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"hotUsed\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"maxPerPurchase\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"expiry\",\"type\":\"uint64\",\"internalType\":\"uint64\"},{\"name\":\"intentHash\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"closed\",\"type\":\"bool\",\"internalType\":\"bool\"}]}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"intentHashOf\",\"inputs\":[{\"name\":\"intent\",\"type\":\"tuple\",\"internalType\":\"structVaultTypes.Intent\",\"components\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"sessionKey\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"budget\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"hotAllowance\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"expiry\",\"type\":\"uint64\",\"internalType\":\"uint64\"},{\"name\":\"merchants\",\"type\":\"address[]\",\"internalType\":\"address[]\"},{\"name\":\"maxPerPurchase\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"constraintsHash\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}]}],\"outputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"pure\"},{\"type\":\"function\",\"name\":\"isPayee\",\"inputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"openChannel\",\"inputs\":[{\"name\":\"a\",\"type\":\"tuple\",\"internalType\":\"structAgentVault.SessionAuth\",\"components\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"nonce\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"deadline\",\"type\":\"uint64\",\"internalType\":\"uint64\"},{\"name\":\"signature\",\"type\":\"bytes\",\"internalType\":\"bytes\"}]},{\"name\":\"payee\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"deposit\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"salt\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"owner\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"address\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"payCart\",\"inputs\":[{\"name\":\"a\",\"type\":\"tuple\",\"internalType\":\"structAgentVault.SessionAuth\",\"components\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"nonce\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"deadline\",\"type\":\"uint64\",\"internalType\":\"uint64\"},{\"name\":\"signature\",\"type\":\"bytes\",\"internalType\":\"bytes\"}]},{\"name\":\"cart\",\"type\":\"tuple\",\"internalType\":\"structVaultTypes.Cart\",\"components\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"intentHash\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"orderId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"merchant\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"amount\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"itemsHash\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"fulfillBy\",\"type\":\"uint64\",\"internalType\":\"uint64\"},{\"name\":\"expiry\",\"type\":\"uint64\",\"internalType\":\"uint64\"}]},{\"name\":\"merchantSig\",\"type\":\"bytes\",\"internalType\":\"bytes\"}],\"outputs\":[{\"name\":\"approvalId\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"reject\",\"inputs\":[{\"name\":\"id\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"remainingToday\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"uint128\",\"internalType\":\"uint128\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"requestCloseChannel\",\"inputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"revokeTask\",\"inputs\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"rules\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"tuple\",\"internalType\":\"structVaultTypes.Rules\",\"components\":[{\"name\":\"dailyLimit\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"autoApproveThreshold\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"paused\",\"type\":\"bool\",\"internalType\":\"bool\"}]}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"setPaused\",\"inputs\":[{\"name\":\"paused_\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"setPayee\",\"inputs\":[{\"name\":\"payee\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"allowed\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"setRules\",\"inputs\":[{\"name\":\"newRules\",\"type\":\"tuple\",\"internalType\":\"structVaultTypes.Rules\",\"components\":[{\"name\":\"dailyLimit\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"autoApproveThreshold\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"paused\",\"type\":\"bool\",\"internalType\":\"bool\"}]}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"taskChannels\",\"inputs\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bytes32[]\",\"internalType\":\"bytes32[]\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"taskMerchant\",\"inputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"token\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"contractIERC20\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"topUpChannel\",\"inputs\":[{\"name\":\"a\",\"type\":\"tuple\",\"internalType\":\"structAgentVault.SessionAuth\",\"components\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"nonce\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"deadline\",\"type\":\"uint64\",\"internalType\":\"uint64\"},{\"name\":\"signature\",\"type\":\"bytes\",\"internalType\":\"bytes\"}]},{\"name\":\"channelId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"amount\",\"type\":\"uint128\",\"internalType\":\"uint128\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"usedCart\",\"inputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"usedNonce\",\"inputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"windowSpent\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"uint128\",\"internalType\":\"uint128\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"windowStart\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"uint64\",\"internalType\":\"uint64\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"withdraw\",\"inputs\":[{\"name\":\"to\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"amount\",\"type\":\"uint128\",\"internalType\":\"uint128\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"withdrawChannel\",\"inputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"event\",\"name\":\"ApprovalRequested\",\"inputs\":[{\"name\":\"id\",\"type\":\"uint256\",\"indexed\":true,\"internalType\":\"uint256\"},{\"name\":\"taskId\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"orderId\",\"type\":\"bytes32\",\"indexed\":false,\"internalType\":\"bytes32\"},{\"name\":\"merchant\",\"type\":\"address\",\"indexed\":false,\"internalType\":\"address\"},{\"name\":\"amount\",\"type\":\"uint128\",\"indexed\":false,\"internalType\":\"uint128\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"ApprovalResolved\",\"inputs\":[{\"name\":\"id\",\"type\":\"uint256\",\"indexed\":true,\"internalType\":\"uint256\"},{\"name\":\"status\",\"type\":\"uint8\",\"indexed\":false,\"internalType\":\"uint8\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"CartPaid\",\"inputs\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"orderKey\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"merchant\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"orderId\",\"type\":\"bytes32\",\"indexed\":false,\"internalType\":\"bytes32\"},{\"name\":\"amount\",\"type\":\"uint128\",\"indexed\":false,\"internalType\":\"uint128\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"ChannelOpened\",\"inputs\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"channelId\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"payee\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"deposit\",\"type\":\"uint128\",\"indexed\":false,\"internalType\":\"uint128\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"EIP712DomainChanged\",\"inputs\":[],\"anonymous\":false},{\"type\":\"event\",\"name\":\"HotFunded\",\"inputs\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"amount\",\"type\":\"uint128\",\"indexed\":false,\"internalType\":\"uint128\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"Paused\",\"inputs\":[{\"name\":\"paused\",\"type\":\"bool\",\"indexed\":false,\"internalType\":\"bool\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"PayeeSet\",\"inputs\":[{\"name\":\"payee\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"allowed\",\"type\":\"bool\",\"indexed\":false,\"internalType\":\"bool\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"RulesUpdated\",\"inputs\":[{\"name\":\"rules\",\"type\":\"tuple\",\"indexed\":false,\"internalType\":\"structVaultTypes.Rules\",\"components\":[{\"name\":\"dailyLimit\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"autoApproveThreshold\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"paused\",\"type\":\"bool\",\"internalType\":\"bool\"}]}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"TaskClosed\",\"inputs\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"spent\",\"type\":\"uint128\",\"indexed\":false,\"internalType\":\"uint128\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"TaskCreated\",\"inputs\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"sessionKey\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"budget\",\"type\":\"uint128\",\"indexed\":false,\"internalType\":\"uint128\"},{\"name\":\"expiry\",\"type\":\"uint64\",\"indexed\":false,\"internalType\":\"uint64\"},{\"name\":\"intentHash\",\"type\":\"bytes32\",\"indexed\":false,\"internalType\":\"bytes32\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"TaskRevoked\",\"inputs\":[{\"name\":\"taskId\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"Withdrawn\",\"inputs\":[{\"name\":\"to\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"amount\",\"type\":\"uint128\",\"indexed\":false,\"internalType\":\"uint128\"}],\"anonymous\":false},{\"type\":\"error\",\"name\":\"ApprovalExpired\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"BadApprovalStatus\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"BadTask\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"BudgetExceeded\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"CartExpired\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"CartUsed\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ChannelClosing\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ChannelNotInTask\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"DailyLimitExceeded\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"Expired\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"HotAllowanceExceeded\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"IntentMismatch\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"InvalidShortString\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"InvalidSignature\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"NestedRelay\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"NonceUsed\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"NotAllowedPayee\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"NotOwner\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"OverIntentMax\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ReentrancyGuardReentrantCall\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"SafeERC20FailedOperation\",\"inputs\":[{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"StringTooLong\",\"inputs\":[{\"name\":\"str\",\"type\":\"string\",\"internalType\":\"string\"}]},{\"type\":\"error\",\"name\":\"TaskExists\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"TaskExpired\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"TaskIsClosed\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"TaskNotFound\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ThresholdAboveLimit\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"TooManyChannels\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"VaultPaused\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ZeroAddress\",\"inputs\":[]}]",
	Bin: "0x6101e0604052348015610010575f5ffd5b50604051614bac380380614bac83398101604081905261002f91610346565b604080518082018252600a8152691059d95b9d15985d5b1d60b21b602080830191909152825180840190935260018352603160f81b9083015290610073825f610179565b61012052610082816001610179565b61014052815160208084019190912060e052815190820120610100524660a05261010e60e05161010051604080517f8b73c3c69bb8fe3d512ecc4cf759cc79239f7b179b0ffacaa9a75d522b39400f60208201529081019290925260608201524660808201523060a08201525f9060c00160405160208183030381529060405280519060200120905090565b60805250503060c05260016002556001600160a01b0385166101435760405163d92e233d60e01b815260040160405180910390fd5b6001600160a01b0380861661016052848116610180528381166101a05282166101c05261016f816101ab565b50505050506105c2565b5f6020835110156101945761018d836102ba565b90506101a5565b8161019f848261049a565b5060ff90505b92915050565b805f01516001600160801b031681602001516001600160801b031611156101e557604051632f02680d60e01b815260040160405180910390fd5b60408181018051600480548551602080880180516001600160801b03908116600160801b0293811693841760035560ff198516961515968717909555875192835251909316928101929092529251151581850152925160ff90921615151415917f11ffa91a8c70485227bcab0dcef46dcf1a50a158f5b1df2b53bd79e7efcb1846919081900360600190a180156102b6577f0e2fb031ee032dc02d8011dc50b816eb450cf856abd8261680dac74f72165bd282604001516040516102ad911515815260200190565b60405180910390a15b5050565b5f5f829050601f815111156102ed578260405163305a27a960e01b81526004016102e49190610554565b60405180910390fd5b80516102f88261059f565b179392505050565b6001600160a01b0381168114610314575f5ffd5b50565b634e487b7160e01b5f52604160045260245ffd5b80516001600160801b0381168114610341575f5ffd5b919050565b5f5f5f5f5f85870360e081121561035b575f5ffd5b865161036681610300565b602088015190965061037781610300565b604088015190955061038881610300565b606088015190945061039981610300565b92506060607f19820112156103ac575f5ffd5b50604051606081016001600160401b03811182821017156103cf576103cf610317565b6040526103de6080880161032b565b81526103ec60a0880161032b565b602082015260c08701518015158114610403575f5ffd5b6040820152949793965091945092919050565b600181811c9082168061042a57607f821691505b60208210810361044857634e487b7160e01b5f52602260045260245ffd5b50919050565b601f82111561049557805f5260205f20601f840160051c810160208510156104735750805b601f840160051c820191505b81811015610492575f815560010161047f565b50505b505050565b81516001600160401b038111156104b3576104b3610317565b6104c7816104c18454610416565b8461044e565b6020601f8211600181146104f9575f83156104e25750848201515b5f19600385901b1c1916600184901b178455610492565b5f84815260208120601f198516915b828110156105285787850151825560209485019460019092019101610508565b508482101561054557868401515f19600387901b60f8161c191681555b50505050600190811b01905550565b602081525f82518060208401525f5b818110156105805760208186018101516040868401015201610563565b505f604082850101526040601f19601f83011684010191505092915050565b80516020808301519190811015610448575f1960209190910360031b1b16919050565b60805160a05160c05160e05161010051610120516101405161016051610180516101a0516101c0516144836107295f395f81816106e401528181610dc401528181610e6801528181612ffb015261306d01525f81816105210152818161081101528181610a2a01528181610b4101528181610b94015281816113b4015281816117f70152818161188c015281816122f501526123c601525f81816107860152818161094e01528181610b1f0152818161129d015281816117d5015281816118460152612fd901525f818161058e0152818161088701528181610c0f01528181610cad01528181610d6201528181610e0601528181610eaa01528181610fe101528181611063015281816110c701528181611327015281816114be01528181611567015281816116a201528181611994015261222401525f612c2b01525f612bff01525f61345101525f61342901525f61338401525f6133ae01525f6133d801526144835ff3fe608060405234801561000f575f5ffd5b5060043610610255575f3560e01c8063a03d5f1011610140578063d96f4f93116100bf578063f658518a11610084578063f658518a1461072c578063f90a2f301461074c578063f9f1b0ff14610779578063fc0c546a14610781578063fc3c5515146107a8578063ff08d18b146107b0575f5ffd5b8063d96f4f93146106aa578063de39c1b7146106bd578063e2fdcc17146106df578063e4b503b314610706578063e853202f14610719575f5ffd5b8063b759f95411610105578063b759f9541461063a578063b8adaa111461064d578063c1490c8e14610660578063cd46462f1461066a578063d665881714610697575f5ffd5b8063a03d5f10146105c3578063a915c23f146105d6578063b0c2783a146105e9578063b276827214610614578063b614518514610627575f5ffd5b806350d18b70116101d75780637967f8b21161019c5780637967f8b2146105095780637bbdb96e1461051c57806384b0196e1461055b57806389ff9d78146105765780638da5cb5b146105895780638e7aa5ed146105b0575f5ffd5b806350d18b701461046d57806352f6747a1461048057806365be2e5f146104da5780636884d0a6146104ed5780636faa31ed146104f6575f5ffd5b8063255791871161021d57806325579187146103b657806334764f3d146103e3578063366653a9146103f65780633e4e3792146104285780634073ca271461043b575f5ffd5b80630771c1d11461025957806308fab1671461026e57806315a2903514610281578063160fbec11461039057806316c38b3c146103a3575b5f5ffd5b61026c61026736600461374c565b6107d0565b005b61026c61027c3660046137a1565b610874565b61037a61028f36600461374c565b60408051610120810182525f80825260208201819052918101829052606081018290526080810182905260a0810182905260c0810182905260e08101829052610100810191909152505f9081526008602090815260409182902082516101208101845281546001600160a01b0316815260018201546001600160801b0380821694830194909452600160801b908190048416948201949094526002820154808416606083015284900483166080820152600382015492831660a0820152929091046001600160401b031660c0830152600481015460e08301526005015460ff16151561010082015290565b60405161038791906137d8565b60405180910390f35b61026c61039e3660046138c1565b61098c565b61026c6103b1366004613924565b610c04565b6103d56103c436600461374c565b600b6020525f908152604090205481565b604051908152602001610387565b61026c6103f136600461393f565b610ca2565b61041861040436600461396b565b60056020525f908152604090205460ff1681565b6040519015158152602001610387565b61026c61043636600461374c565b610d57565b60075461045590600160401b90046001600160801b031681565b6040516001600160801b039091168152602001610387565b61026c61047b36600461374c565b610dfb565b60408051606080820183525f808352602080840182905292840152825190810183526003546001600160801b038082168352600160801b909104169181019190915260045460ff1615158183015290516103879190613986565b61026c6104e83660046139bf565b610e9f565b6103d5600e5481565b61026c610504366004613a3b565b610f10565b61026c610517366004613ac4565b611178565b6105437f000000000000000000000000000000000000000000000000000000000000000081565b6040516001600160a01b039091168152602001610387565b6105636112da565b6040516103879796959493929190613b54565b61026c61058436600461374c565b61131c565b6105437f000000000000000000000000000000000000000000000000000000000000000081565b61026c6105be36600461374c565b6113eb565b6103d56105d1366004613bea565b611446565b6103d56105e4366004613c26565b611480565b6007546105fc906001600160401b031681565b6040516001600160401b039091168152602001610387565b6103d5610622366004613c41565b6114a1565b61026c61063536600461374c565b6114b3565b61026c61064836600461374c565b611554565b61026c61065b36600461374c565b611697565b6105fc6201518081565b610418610678366004613c72565b600960209081525f928352604080842090915290825290205460ff1681565b6103d56106a5366004613c95565b611702565b61026c6106b8366004613c41565b611989565b6104186106cb36600461374c565b600c6020525f908152604090205460ff1681565b6105437f000000000000000000000000000000000000000000000000000000000000000081565b6103d5610714366004613cfa565b611d1d565b61026c61072736600461374c565b612219565b61073f61073a36600461374c565b612463565b6040516103879190613d86565b61041861075a366004613e14565b600660209081525f928352604080842090915290825290205460ff1681565b6103d5601081565b6105437f000000000000000000000000000000000000000000000000000000000000000081565b610455612552565b6107c36107be36600461374c565b6125d1565b6040516103879190613e3e565b5f818152600b60205260409020546107fb57604051631e2bd12d60e21b815260040160405180910390fd5b60405163470cc4cf60e11b8152600481018290527f00000000000000000000000000000000000000000000000000000000000000006001600160a01b031690638e19899e906024015b5f604051808303815f87803b15801561085b575f5ffd5b505af115801561086d573d5f5f3e3d5ffd5b5050505050565b61087c612630565b336001600160a01b037f000000000000000000000000000000000000000000000000000000000000000016148015906108b55750333014155b156108d3576040516330cd747160e01b815260040160405180910390fd5b6001600160a01b0382166108fa5760405163d92e233d60e01b815260040160405180910390fd5b6040516001600160801b03821681526001600160a01b038316907fab48b3d59a240196dc5bdd7f7a638fca310f8194c7d350c3dd7765861311ddf89060200160405180910390a261097e6001600160a01b037f000000000000000000000000000000000000000000000000000000000000000016836001600160801b038416612658565b6109886001600255565b5050565b610994612630565b6040805163160fbec160e01b60208201529081018390526001600160801b03821660608201525f906109e19085906080015b604051602081830303815290604052805190602001206126b7565b5f848152600b6020526040902054909150843514610a1257604051631e2bd12d60e21b815260040160405180910390fd5b60405163418e15c160e11b8152600481018490525f907f00000000000000000000000000000000000000000000000000000000000000006001600160a01b03169063831c2b829060240161010060405180830381865afa158015610a78573d5f5f3e3d5ffd5b505050506040513d601f19601f82011682018060405250810190610a9c9190613f19565b90508060c001516001600160401b03165f14610acb5760405163fcb9b4ab60e01b815260040160405180910390fd5b6020808201516001600160a01b03165f9081526005909152604090205460ff16610b0857604051633e477fe760e01b815260040160405180910390fd5b610b1282846128be565b610b6f6001600160a01b037f0000000000000000000000000000000000000000000000000000000000000000167f00000000000000000000000000000000000000000000000000000000000000006001600160801b038616612956565b604051634fb7b43d60e11b8152600481018590526001600160801b03841660248201527f00000000000000000000000000000000000000000000000000000000000000006001600160a01b031690639f6f687a906044015f604051808303815f87803b158015610bdd575f5ffd5b505af1158015610bef573d5f5f3e3d5ffd5b505050505050610bff6001600255565b505050565b336001600160a01b037f00000000000000000000000000000000000000000000000000000000000000001614801590610c3d5750333014155b15610c5b576040516330cd747160e01b815260040160405180910390fd5b6004805460ff19168215159081179091556040519081527f0e2fb031ee032dc02d8011dc50b816eb450cf856abd8261680dac74f72165bd29060200160405180910390a150565b336001600160a01b037f00000000000000000000000000000000000000000000000000000000000000001614801590610cdb5750333014155b15610cf9576040516330cd747160e01b815260040160405180910390fd5b6001600160a01b0382165f81815260056020908152604091829020805460ff191685151590811790915591519182527f09707ebc4c11e09364f7c02a674b4d924b270d7bdf9579bb9368536151555912910160405180910390a25050565b336001600160a01b037f00000000000000000000000000000000000000000000000000000000000000001614801590610d905750333014155b15610dae576040516330cd747160e01b815260040160405180910390fd5b604051630add98c760e41b8152600481018290527f00000000000000000000000000000000000000000000000000000000000000006001600160a01b03169063add98c7090602401610844565b336001600160a01b037f00000000000000000000000000000000000000000000000000000000000000001614801590610e345750333014155b15610e52576040516330cd747160e01b815260040160405180910390fd5b60405163797af62760e01b8152600481018290527f00000000000000000000000000000000000000000000000000000000000000006001600160a01b03169063797af62790602401610844565b336001600160a01b037f00000000000000000000000000000000000000000000000000000000000000001614801590610ed85750333014155b15610ef6576040516330cd747160e01b815260040160405180910390fd5b610f0d610f0836839003830183613fbf565b6129eb565b50565b826001600160401b0316421115610f3a57604051630407b05b60e31b815260040160405180910390fd5b60048510801590610f705750636faa31ed60e01b610f5b60045f888a614030565b610f6491614057565b6001600160e01b031916145b15610f8e576040516302b30df560e21b815260040160405180910390fd5b5f610fda610fd560405180606001604052808a8a604051610fb092919061408d565b60405180910390208152602001888152602001876001600160401b0316815250612ae5565b612b5c565b905061103c7f00000000000000000000000000000000000000000000000000000000000000008285858080601f0160208091040260200160405190810160405280939291908181526020018383808284375f92019190915250612b8892505050565b61105957604051638baa579f60e01b815260040160405180910390fd5b6001600160a01b037f0000000000000000000000000000000000000000000000000000000000000000165f90815260066020908152604080832088845290915290205460ff16156110bd57604051631f6d5aef60e01b815260040160405180910390fd5b6001600160a01b037f0000000000000000000000000000000000000000000000000000000000000000165f908152600660209081526040808320888452909152808220805460ff19166001179055518190309061111d908b908b9061408d565b5f604051808303815f865af19150503d805f8114611156576040519150601f19603f3d011682016040523d82523d5f602084013e61115b565b606091505b50915091508161116d57805160208201fd5b505050505050505050565b611180612630565b60408051633cb3fc5960e11b60208201526001600160801b038316918101919091525f906111b29084906060016109c6565b60028101549091506001600160801b03808216916111db9185811691600160801b9004166140b0565b11156111fa57604051630e37941760e01b815260040160405180910390fd5b818160020160108282829054906101000a90046001600160801b031661122091906140c3565b92506101000a8154816001600160801b0302191690836001600160801b0316021790555061124e81836128be565b6040516001600160801b03831681528335907fa12f422b9638463a50c58dd8814148c0a70024308e77470c03decc6a3ceee7bd9060200160405180910390a280546112cf906001600160a01b037f0000000000000000000000000000000000000000000000000000000000000000811691166001600160801b038516612658565b506109886001600255565b5f6060805f5f5f60606112eb612bf8565b6112f3612c24565b604080515f80825260208201909252600f60f81b9b939a50919850469750309650945092509050565b336001600160a01b037f000000000000000000000000000000000000000000000000000000000000000016148015906113555750333014155b15611373576040516330cd747160e01b815260040160405180910390fd5b5f818152600b602052604090205461139e57604051631e2bd12d60e21b815260040160405180910390fd5b604051636bf5fe6f60e01b8152600481018290527f00000000000000000000000000000000000000000000000000000000000000006001600160a01b031690636bf5fe6f90602401610844565b5f6113f582612c51565b600381015490915061141b906201518090600160c01b90046001600160401b03166140b0565b421161143a5760405163232f915b60e11b815260040160405180910390fd5b61098882826004612c9c565b5f611476610fd56040518060600160405280878152602001868152602001856001600160401b0316815250612ae5565b90505b9392505050565b5f61149b610fd5611496368590038501856140e2565b612e01565b92915050565b5f61149b6114ae836141de565b612eba565b336001600160a01b037f000000000000000000000000000000000000000000000000000000000000000016148015906114ec5750333014155b1561150a576040516330cd747160e01b815260040160405180910390fd5b5f61151482612f96565b60058101805460ff1916600117905560405190915082907f485634304263d8ac920421f93b4872250dbc9dad16c1571cf0d0f3bd1fa3394f905f90a25050565b61155c612630565b336001600160a01b037f000000000000000000000000000000000000000000000000000000000000000016148015906115955750333014155b156115b3576040516330cd747160e01b815260040160405180910390fd5b5f6115bd82612c51565b60038101549091506115e3906201518090600160c01b90046001600160401b03166140b0565b42111561160357604051634aad99a560e11b815260040160405180910390fd5b60048101805460ff1916600290811790915560405190815282907f2ee871ac357e0d04f2d648dbc391af6e5f7bf9b3568bda031c06a9e0995efef59060200160405180910390a2805460018201546002830154600384015461168b9392916001600160a01b0316906001600160801b03811690600160801b90046001600160401b0316612fcb565b5050610f0d6001600255565b336001600160a01b037f000000000000000000000000000000000000000000000000000000000000000016148015906116d05750333014155b156116ee576040516330cd747160e01b815260040160405180910390fd5b610f0d816116fb83612c51565b6003612c9c565b5f61170b612630565b6040805163d665881760e01b60208201526001600160a01b038616918101919091526001600160801b0384166060820152608081018390525f9061175390879060a0016109c6565b6001600160a01b0386165f9081526005602052604090205490915060ff1661178e57604051633e477fe760e01b815260040160405180910390fd5b85355f908152600a60205260409020546010116117be57604051632eadcfa360e21b815260040160405180910390fd5b6117c881856128be565b6118256001600160a01b037f0000000000000000000000000000000000000000000000000000000000000000167f00000000000000000000000000000000000000000000000000000000000000006001600160801b038716612956565b805460405163c79ea48560e01b81526001600160a01b0387811660048301527f0000000000000000000000000000000000000000000000000000000000000000811660248301526001600160801b03871660448301526064820186905291821660848201527f00000000000000000000000000000000000000000000000000000000000000009091169063c79ea4859060a4016020604051808303815f875af11580156118d4573d5f5f3e3d5ffd5b505050506040513d601f19601f820116820180604052508101906118f8919061428b565b5f818152600b602090815260408083208a3590819055808452600a8352818420805460018101825590855293839020909301849055516001600160801b03881681529294506001600160a01b038816928592917fe1cfccf09e76f0982aa982ba0ab8d8bda5ced97d209e08e4577c2dcf302d3f81910160405180910390a4506119816001600255565b949350505050565b336001600160a01b037f000000000000000000000000000000000000000000000000000000000000000016148015906119c25750333014155b156119e0576040516330cd747160e01b815260040160405180910390fd5b80355f818152600860205260409020546001600160a01b031615611a175760405163d2b40d0960e01b815260040160405180910390fd5b801580611a3a5750611a2f60608301604084016142a2565b6001600160801b0316155b80611a5c57505f611a51604084016020850161396b565b6001600160a01b0316145b80611a965750611a7260608301604084016142a2565b6001600160801b0316611a8b60808401606085016142a2565b6001600160801b0316115b80611ab9575042611aad60a08401608085016142bd565b6001600160401b031611155b15611ad757604051631a4878ed60e21b815260040160405180910390fd5b5f611ae46114ae846141de565b5f83815260086020908152604091829020929350611b0691860190860161396b565b81546001600160a01b0319166001600160a01b0391909116178155611b3160608501604086016142a2565b6001820180546001600160801b0319166001600160801b0392909216919091179055611b6360808501606086016142a2565b6002820180546001600160801b0319166001600160801b0392909216919091179055611b9560e0850160c086016142a2565b6003820180546001600160801b0319166001600160801b0392909216919091179055611bc760a08501608086016142bd565b6003820180546001600160401b0392909216600160801b0267ffffffffffffffff60801b19909216919091179055600481018290555f611c0a60a08601866142d8565b91505f90505b81811015611c89575f858152600960205260408120600191611c3560a08a018a6142d8565b85818110611c4557611c4561431d565b9050602002016020810190611c5a919061396b565b6001600160a01b0316815260208101919091526040015f20805460ff1916911515919091179055600101611c10565b50611c9a604086016020870161396b565b6001600160a01b0316847f0259612e774dfb3e003aa8e1742afc3e87660435f68250038349a11fd1406bee611cd56060890160408a016142a2565b611ce560a08a0160808b016142bd565b604080516001600160801b0390931683526001600160401b039091166020830152810187905260600160405180910390a35050505050565b5f611d26612630565b5f611d3085611480565b6040805163e4b503b360e01b60208201529081018290529091505f90611d5a9088906060016109c6565b905085358735141580611d7557508060040154866020013514155b15611d93576040516355afbcf160e11b815260040160405180910390fd5b86355f90815260096020526040812090611db36080890160608a0161396b565b6001600160a01b0316815260208101919091526040015f205460ff161580611e07575060055f611de96080890160608a0161396b565b6001600160a01b0316815260208101919091526040015f205460ff16155b15611e2557604051633e477fe760e01b815260040160405180910390fd5b60038101546001600160801b0316611e4360a08801608089016142a2565b6001600160801b03161115611e6b5760405163066f859160e51b815260040160405180910390fd5b611e7c610100870160e088016142bd565b6001600160401b0316421115611ea55760405163bfc06fef60e01b815260040160405180910390fd5b5f5f611ee68488888080601f0160208091040260200160405190810160405280939291908181526020018383808284375f9201919091525061313992505050565b5090925090505f816003811115611eff57611eff613d72565b141580611f2d5750611f176080890160608a0161396b565b6001600160a01b0316826001600160a01b031614155b15611f4b57604051638baa579f60e01b815260040160405180910390fd5b5f848152600c602052604090205460ff1615611f7a5760405163bbbcd8bd60e01b815260040160405180910390fd5b5f848152600c60205260409020805460ff19166001179055611fab83611fa660a08b0160808c016142a2565b6128be565b600354600160801b90046001600160801b0316611fce60a08a0160808b016142a2565b6001600160801b0316116120285761201b893560408a0135611ff660808c0160608d0161396b565b61200660a08d0160808e016142a2565b61201660e08e0160c08f016142bd565b612fcb565b505f94505050505061220f565b600e5f815461203690614331565b91829055506040805160e0810182528b3581528a8201356020820152919650810161206760808b0160608c0161396b565b6001600160a01b0316815260200161208560a08b0160808c016142a2565b6001600160801b031681526020016120a360e08b0160c08c016142bd565b6001600160401b03908116825242166020820152604001600190525f868152600d60209081526040918290208351815590830151600180830191909155918301516002820180546001600160a01b0319166001600160a01b039092169190911790556060830151600382018054608086015160a08701516001600160801b039094166001600160c01b031990921691909117600160801b6001600160401b0392831602176001600160c01b0316600160c01b919093160291909117905560c08301516004808301805493949293909260ff1990911691849081111561218a5761218a613d72565b02179055505089359050857f25070998c4c97afaeaaf55b151f6bbd565db1e385d41d32e19bcb0ec43ede1c960408b01356121cb60808d0160608e0161396b565b6121db60a08e0160808f016142a2565b604080519384526001600160a01b0390921660208401526001600160801b03169082015260600160405180910390a3505050505b6119816001600255565b336001600160a01b037f000000000000000000000000000000000000000000000000000000000000000016148015906122525750333014155b15612270576040516330cd747160e01b815260040160405180910390fd5b5f61227a82612f96565b600581018054600160ff199091168117909155810154604051600160801b9091046001600160801b0316815290915082907f99f76967a77f1bd56d2bac3b2a2dbc50a0538586b8a9bee8b5f1a18d378778f59060200160405180910390a25f828152600a60205260408120805490915b8181101561086d575f7f00000000000000000000000000000000000000000000000000000000000000006001600160a01b031663831c2b828584815481106123345761233461431d565b905f5260205f2001546040518263ffffffff1660e01b815260040161235b91815260200190565b61010060405180830381865afa158015612377573d5f5f3e3d5ffd5b505050506040513d601f19601f8201168201806040525081019061239b9190613f19565b90508060e00151806123b9575060c08101516001600160401b031615155b156123c4575061245b565b7f00000000000000000000000000000000000000000000000000000000000000006001600160a01b0316636bf5fe6f8584815481106124055761240561431d565b905f5260205f2001546040518263ffffffff1660e01b815260040161242c91815260200190565b5f604051808303815f87803b158015612443575f5ffd5b505af1158015612455573d5f5f3e3d5ffd5b50505050505b6001016122ea565b61249f6040805160e0810182525f80825260208201819052918101829052606081018290526080810182905260a081018290529060c082015290565b5f828152600d6020908152604091829020825160e0810184528154815260018201549281019290925260028101546001600160a01b03169282019290925260038201546001600160801b03811660608301526001600160401b03600160801b820481166080840152600160c01b9091041660a082015260048083015491929160c084019160ff9091169081111561253857612538613d72565b600481111561254957612549613d72565b90525092915050565b6007545f9061256d906001600160401b0316620151806140b0565b421061258357506003546001600160801b031690565b6003546007546001600160801b03918216600160401b909104909116106125a957505f90565b6007546003546125cc916001600160801b03600160401b90910481169116614349565b905090565b5f818152600a602090815260409182902080548351818402810184019094528084526060939283018282801561262457602002820191905f5260205f20905b815481526020019060010190808311612610575b50505050509050919050565b600280540361265257604051633ee5aeb560e01b815260040160405180910390fd5b60028055565b6040516001600160a01b03838116602483015260448201839052610bff91859182169063a9059cbb906064015b604051602081830303815290604052915060e01b6020820180516001600160e01b038381831617835250505050613182565b6004545f9060ff16156126dd576040516336a7e2cd60e21b815260040160405180910390fd5b6126e78335612f96565b600581015490915060ff1615612710576040516304a46c3160e41b815260040160405180910390fd5b6003810154600160801b90046001600160401b03164211156127455760405163c034310360e01b815260040160405180910390fd5b61275560608401604085016142bd565b6001600160401b031642111561277e57604051630407b05b60e31b815260040160405180910390fd5b805460408051608081018252853581526020808201869052860135818301526001600160a01b03909216915f916127d791610fd5916060808301916127c7918b01908b016142bd565b6001600160401b031690526131f2565b905061282482826127eb6060890189614368565b8080601f0160208091040260200160405190810160405280939291908181526020018383808284375f92019190915250612b8892505050565b61284157604051638baa579f60e01b815260040160405180910390fd5b6001600160a01b0382165f90815260066020908152604080832088830135845290915290205460ff161561288857604051631f6d5aef60e01b815260040160405180910390fd5b506001600160a01b03165f90815260066020908152604080832095820135835294905292909220805460ff191660011790555090565b60018201546001600160801b03808216916128e49184811691600160801b9004166140b0565b1115612903576040516350b2c4e160e01b815260040160405180910390fd5b808260010160108282829054906101000a90046001600160801b031661292991906140c3565b92506101000a8154816001600160801b0302191690836001600160801b0316021790555061098881613262565b604080516001600160a01b038416602482015260448082018490528251808303909101815260649091019091526020810180516001600160e01b031663095ea7b360e01b1790526129a7848261332f565b6129e5576040516001600160a01b0384811660248301525f60448301526129db91869182169063095ea7b390606401612685565b6129e58482613182565b50505050565b805f01516001600160801b031681602001516001600160801b03161115612a2557604051632f02680d60e01b815260040160405180910390fd5b60408082015160048054845160208601516001600160801b03908116600160801b0291161760035560ff198116921515928317909155915160ff90921615151415907f11ffa91a8c70485227bcab0dcef46dcf1a50a158f5b1df2b53bd79e7efcb184690612a94908490613986565b60405180910390a18015610988577f0e2fb031ee032dc02d8011dc50b816eb450cf856abd8261680dac74f72165bd28260400151604051612ad9911515815260200190565b60405180910390a15050565b805160208083015160408085015181517fef694d9e28fec1f58873bfb177240712cef6620026c77c438ba89ad89b9dbadb948101949094529083019390935260608201526001600160401b0390911660808201525f9060a0015b604051602081830303815290604052805190602001209050919050565b5f61149b612b68613378565b8360405161190160f01b8152600281019290925260228201526042902090565b5f836001600160a01b03163b5f03612be6575f5f612ba68585613139565b5090925090505f816003811115612bbf57612bbf613d72565b148015612bdd5750856001600160a01b0316826001600160a01b0316145b92505050611479565b612bf18484846134a1565b9050611479565b60606125cc7f00000000000000000000000000000000000000000000000000000000000000005f613577565b60606125cc7f00000000000000000000000000000000000000000000000000000000000000006001613577565b5f818152600d60205260409020600160048083015460ff1690811115612c7957612c79613d72565b14612c975760405163232f915b60e11b815260040160405180910390fd5b919050565b80826004015f6101000a81548160ff02191690836004811115612cc157612cc1613d72565b0217905550600382015482545f90815260086020526040902060010180546001600160801b0392831692839291601091612d05918591600160801b90910416614349565b82546001600160801b039182166101009390930a92830291909202199091161790555060075460038401546001600160401b03918216600160c01b90910490911610612db2576007546001600160801b03808316600160401b9092041611612d6d575f612d8b565b600754612d8b908290600160401b90046001600160801b0316614349565b600760086101000a8154816001600160801b0302191690836001600160801b031602179055505b837f2ee871ac357e0d04f2d648dbc391af6e5f7bf9b3568bda031c06a9e0995efef5836004811115612de657612de6613d72565b60405160ff909116815260200160405180910390a250505050565b5f7fbfc25859c7881b5fc4e94b69dc69b877fa1be7d04655ac38645a4b351454624c825f015183602001518460400151856060015186608001518760a001518860c001518960e00151604051602001612b3f999897969594939291909889526020890197909752604088019590955260608701939093526001600160a01b039190911660808601526001600160801b031660a085015260c08401526001600160401b0390811660e0840152166101008201526101200190565b5f7f2197b954d1c5de76593a0d2afbc0e693b1107322adb0cb01f0dfa8a40da02a0a825f015183602001518460400151856060015186608001518760a00151604051602001612f0991906143aa565b604051602081830303815290604052805190602001208860c001518960e00151604051602001612b3f9998979695949392919098895260208901979097526001600160a01b039590951660408801526001600160801b03938416606088015291831660808701526001600160401b031660a086015260c08501521660e08301526101008201526101200190565b5f81815260086020526040902080546001600160a01b0316612c975760405163c325ae3360e01b815260040160405180910390fd5b5f6130296001600160a01b037f0000000000000000000000000000000000000000000000000000000000000000167f00000000000000000000000000000000000000000000000000000000000000006001600160801b038616612956565b604051632e2483e160e11b8152600481018690526001600160a01b0385811660248301526001600160801b03851660448301526001600160401b03841660648301527f00000000000000000000000000000000000000000000000000000000000000001690635c4907c2906084016020604051808303815f875af11580156130b3573d5f5f3e3d5ffd5b505050506040513d601f19601f820116820180604052508101906130d7919061428b565b9050836001600160a01b031681877f4beea35df8be47ec99a4deb608cae7322a9877b637df56ec9096736dfc79297388876040516131289291909182526001600160801b0316602082015260400190565b60405180910390a495945050505050565b5f5f5f8351604103613170576020840151604085015160608601515f1a61316288828585613620565b95509550955050505061317b565b505081515f91506002905b9250925092565b5f5f60205f8451602086015f885af1806131a1576040513d5f823e3d81fd5b50505f513d915081156131b85780600114156131c5565b6001600160a01b0384163b155b156129e557604051635274afe760e01b81526001600160a01b038516600482015260240160405180910390fd5b5f7f688852b0cff65d220cf7679c4559a37363edd76e9257a589198b985269572c5c825f0151836020015184604001518560600151604051602001612b3f9594939291909485526020850193909352604084019190915260608301526001600160401b0316608082015260a00190565b60075461327b906001600160401b0316620151806140b0565b421061329d57600780546001600160c01b0319166001600160401b0342161790555b6003546007546001600160801b03918216916132c59184821691600160401b909104166140b0565b11156132e457604051630652f4c560e21b815260040160405180910390fd5b80600760088282829054906101000a90046001600160801b031661330891906140c3565b92506101000a8154816001600160801b0302191690836001600160801b0316021790555050565b5f5f5f5f60205f8651602088015f8a5af192503d91505f51905082801561336e57508115613360578060011461336e565b5f866001600160a01b03163b115b9695505050505050565b5f306001600160a01b037f0000000000000000000000000000000000000000000000000000000000000000161480156133d057507f000000000000000000000000000000000000000000000000000000000000000046145b156133fa57507f000000000000000000000000000000000000000000000000000000000000000090565b6125cc604080517f8b73c3c69bb8fe3d512ecc4cf759cc79239f7b179b0ffacaa9a75d522b39400f60208201527f0000000000000000000000000000000000000000000000000000000000000000918101919091527f000000000000000000000000000000000000000000000000000000000000000060608201524660808201523060a08201525f9060c00160405160208183030381529060405280519060200120905090565b5f5f5f856001600160a01b031685856040516024016134c19291906143e8565b60408051601f198184030181529181526020820180516001600160e01b0316630b135d3f60e11b179052516134f69190614400565b5f60405180830381855afa9150503d805f811461352e576040519150601f19603f3d011682016040523d82523d5f602084013e613533565b606091505b509150915081801561354757506020815110155b801561336e57508051630b135d3f60e11b9061356c908301602090810190840161428b565b149695505050505050565b606060ff83146135915761358a836136e8565b905061149b565b81805461359d9061441b565b80601f01602080910402602001604051908101604052809291908181526020018280546135c99061441b565b80156136145780601f106135eb57610100808354040283529160200191613614565b820191905f5260205f20905b8154815290600101906020018083116135f757829003601f168201915b5050505050905061149b565b5f80807f7fffffffffffffffffffffffffffffff5d576e7357a4501ddfe92f46681b20a084111561365957505f915060039050826136de565b604080515f808252602082018084528a905260ff891692820192909252606081018790526080810186905260019060a0016020604051602081039080840390855afa1580156136aa573d5f5f3e3d5ffd5b5050604051601f1901519150506001600160a01b0381166136d557505f9250600191508290506136de565b92505f91508190505b9450945094915050565b60605f6136f483613725565b6040805160208082528183019092529192505f91906020820181803683375050509182525060208101929092525090565b5f60ff8216601f81111561149b57604051632cd44ac360e21b815260040160405180910390fd5b5f6020828403121561375c575f5ffd5b5035919050565b6001600160a01b0381168114610f0d575f5ffd5b8035612c9781613763565b6001600160801b0381168114610f0d575f5ffd5b8035612c9781613782565b5f5f604083850312156137b2575f5ffd5b82356137bd81613763565b915060208301356137cd81613782565b809150509250929050565b81516001600160a01b031681526020808301516001600160801b031690820152604080830151610120830191613818908401826001600160801b03169052565b50606083015161383360608401826001600160801b03169052565b50608083015161384e60808401826001600160801b03169052565b5060a083015161386960a08401826001600160801b03169052565b5060c083015161388460c08401826001600160401b03169052565b5060e083015160e08301526101008301516138a461010084018215159052565b5092915050565b5f608082840312156138bb575f5ffd5b50919050565b5f5f5f606084860312156138d3575f5ffd5b83356001600160401b038111156138e8575f5ffd5b6138f4868287016138ab565b93505060208401359150604084013561390c81613782565b809150509250925092565b8015158114610f0d575f5ffd5b5f60208284031215613934575f5ffd5b813561147981613917565b5f5f60408385031215613950575f5ffd5b823561395b81613763565b915060208301356137cd81613917565b5f6020828403121561397b575f5ffd5b813561147981613763565b5f6060820190506001600160801b0383511682526001600160801b03602084015116602083015260408301511515604083015292915050565b5f60608284031280156139d0575f5ffd5b509092915050565b5f5f83601f8401126139e8575f5ffd5b5081356001600160401b038111156139fe575f5ffd5b602083019150836020828501011115613a15575f5ffd5b9250929050565b6001600160401b0381168114610f0d575f5ffd5b8035612c9781613a1c565b5f5f5f5f5f5f60808789031215613a50575f5ffd5b86356001600160401b03811115613a65575f5ffd5b613a7189828a016139d8565b909750955050602087013593506040870135613a8c81613a1c565b925060608701356001600160401b03811115613aa6575f5ffd5b613ab289828a016139d8565b979a9699509497509295939492505050565b5f5f60408385031215613ad5575f5ffd5b82356001600160401b03811115613aea575f5ffd5b613af6858286016138ab565b92505060208301356137cd81613782565b5f5b83811015613b21578181015183820152602001613b09565b50505f910152565b5f8151808452613b40816020860160208601613b07565b601f01601f19169290920160200192915050565b60ff60f81b8816815260e060208201525f613b7260e0830189613b29565b8281036040840152613b848189613b29565b606084018890526001600160a01b038716608085015260a0840186905283810360c0850152845180825260208087019350909101905f5b81811015613bd9578351835260209384019390920191600101613bbb565b50909b9a5050505050505050505050565b5f5f5f60608486031215613bfc575f5ffd5b8335925060208401359150604084013561390c81613a1c565b5f61010082840312156138bb575f5ffd5b5f6101008284031215613c37575f5ffd5b6114798383613c15565b5f60208284031215613c51575f5ffd5b81356001600160401b03811115613c66575f5ffd5b61198184828501613c15565b5f5f60408385031215613c83575f5ffd5b8235915060208301356137cd81613763565b5f5f5f5f60808587031215613ca8575f5ffd5b84356001600160401b03811115613cbd575f5ffd5b613cc9878288016138ab565b9450506020850135613cda81613763565b92506040850135613cea81613782565b9396929550929360600135925050565b5f5f5f5f6101408587031215613d0e575f5ffd5b84356001600160401b03811115613d23575f5ffd5b613d2f878288016138ab565b945050613d3f8660208701613c15565b92506101208501356001600160401b03811115613d5a575f5ffd5b613d66878288016139d8565b95989497509550505050565b634e487b7160e01b5f52602160045260245ffd5b5f60e082019050825182526020830151602083015260018060a01b0360408401511660408301526001600160801b0360608401511660608301526001600160401b0360808401511660808301526001600160401b0360a08401511660a083015260c083015160058110613e0757634e487b7160e01b5f52602160045260245ffd5b8060c08401525092915050565b5f5f60408385031215613e25575f5ffd5b8235613e3081613763565b946020939093013593505050565b602080825282518282018190525f918401906040840190835b81811015613e75578351835260209384019390920191600101613e57565b509095945050505050565b634e487b7160e01b5f52604160045260245ffd5b60405161010081016001600160401b0381118282101715613eb757613eb7613e80565b60405290565b604051601f8201601f191681016001600160401b0381118282101715613ee557613ee5613e80565b604052919050565b8051612c9781613763565b8051612c9781613782565b8051612c9781613a1c565b8051612c9781613917565b5f610100828403128015613f2b575f5ffd5b50613f34613e94565b8251613f3f81613763565b8152613f4d60208401613eed565b6020820152613f5e60408401613eed565b6040820152613f6f60608401613eed565b6060820152613f8060808401613ef8565b6080820152613f9160a08401613ef8565b60a0820152613fa260c08401613f03565b60c0820152613fb360e08401613f0e565b60e08201529392505050565b5f6060828403128015613fd0575f5ffd5b50604051606081016001600160401b0381118282101715613ff357613ff3613e80565b604052823561400181613782565b8152602083013561401181613782565b6020820152604083013561402481613917565b60408201529392505050565b5f5f8585111561403e575f5ffd5b8386111561404a575f5ffd5b5050820193919092039150565b80356001600160e01b031981169060048410156138a4576001600160e01b031960049490940360031b84901b1690921692915050565b818382375f9101908152919050565b634e487b7160e01b5f52601160045260245ffd5b8082018082111561149b5761149b61409c565b6001600160801b03818116838216019081111561149b5761149b61409c565b5f6101008284031280156140f4575f5ffd5b506140fd613e94565b823581526020808401359082015260408084013590820152606083013561412381613763565b606082015261413460808401613796565b608082015260a0838101359082015261414f60c08401613a30565b60c0820152613fb360e08401613a30565b5f82601f83011261416f575f5ffd5b81356001600160401b0381111561418857614188613e80565b8060051b61419860208201613ebd565b918252602081850181019290810190868411156141b3575f5ffd5b6020860192505b8383101561336e5782356141cd81613763565b8252602092830192909101906141ba565b5f61010082360312156141ef575f5ffd5b6141f7613e94565b8235815261420760208401613777565b602082015261421860408401613796565b604082015261422960608401613796565b606082015261423a60808401613a30565b608082015260a08301356001600160401b03811115614257575f5ffd5b61426336828601614160565b60a08301525061427560c08401613796565b60c082015260e092830135928101929092525090565b5f6020828403121561429b575f5ffd5b5051919050565b5f602082840312156142b2575f5ffd5b813561147981613782565b5f602082840312156142cd575f5ffd5b813561147981613a1c565b5f5f8335601e198436030181126142ed575f5ffd5b8301803591506001600160401b03821115614306575f5ffd5b6020019150600581901b3603821315613a15575f5ffd5b634e487b7160e01b5f52603260045260245ffd5b5f600182016143425761434261409c565b5060010190565b6001600160801b03828116828216039081111561149b5761149b61409c565b5f5f8335601e1984360301811261437d575f5ffd5b8301803591506001600160401b03821115614396575f5ffd5b602001915036819003821315613a15575f5ffd5b81515f90829060208501835b828110156143dd5781516001600160a01b03168452602093840193909101906001016143b6565b509195945050505050565b828152604060208201525f6114766040830184613b29565b5f8251614411818460208701613b07565b9190910192915050565b600181811c9082168061442f57607f821691505b6020821081036138bb57634e487b7160e01b5f52602260045260245ffdfea26469706673582212200ea08fe811a312db4718906298afa9c2e1013ec45aab75a8657f9402697c865364736f6c634300081c0033",
}

// AgentVaultABI is the input ABI used to generate the binding from.
// Deprecated: Use AgentVaultMetaData.ABI instead.
var AgentVaultABI = AgentVaultMetaData.ABI

// AgentVaultBin is the compiled bytecode used for deploying new contracts.
// Deprecated: Use AgentVaultMetaData.Bin instead.
var AgentVaultBin = AgentVaultMetaData.Bin

// DeployAgentVault deploys a new Ethereum contract, binding an instance of AgentVault to it.
func DeployAgentVault(auth *bind.TransactOpts, backend bind.ContractBackend, owner_ common.Address, token_ common.Address, channel_ common.Address, escrow_ common.Address, initialRules VaultTypesRules) (common.Address, *types.Transaction, *AgentVault, error) {
	parsed, err := AgentVaultMetaData.GetAbi()
	if err != nil {
		return common.Address{}, nil, nil, err
	}
	if parsed == nil {
		return common.Address{}, nil, nil, errors.New("GetABI returned nil")
	}

	address, tx, contract, err := bind.DeployContract(auth, *parsed, common.FromHex(AgentVaultBin), backend, owner_, token_, channel_, escrow_, initialRules)
	if err != nil {
		return common.Address{}, nil, nil, err
	}
	return address, tx, &AgentVault{AgentVaultCaller: AgentVaultCaller{contract: contract}, AgentVaultTransactor: AgentVaultTransactor{contract: contract}, AgentVaultFilterer: AgentVaultFilterer{contract: contract}}, nil
}

// AgentVault is an auto generated Go binding around an Ethereum contract.
type AgentVault struct {
	AgentVaultCaller     // Read-only binding to the contract
	AgentVaultTransactor // Write-only binding to the contract
	AgentVaultFilterer   // Log filterer for contract events
}

// AgentVaultCaller is an auto generated read-only Go binding around an Ethereum contract.
type AgentVaultCaller struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// AgentVaultTransactor is an auto generated write-only Go binding around an Ethereum contract.
type AgentVaultTransactor struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// AgentVaultFilterer is an auto generated log filtering Go binding around an Ethereum contract events.
type AgentVaultFilterer struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// AgentVaultSession is an auto generated Go binding around an Ethereum contract,
// with pre-set call and transact options.
type AgentVaultSession struct {
	Contract     *AgentVault       // Generic contract binding to set the session for
	CallOpts     bind.CallOpts     // Call options to use throughout this session
	TransactOpts bind.TransactOpts // Transaction auth options to use throughout this session
}

// AgentVaultCallerSession is an auto generated read-only Go binding around an Ethereum contract,
// with pre-set call options.
type AgentVaultCallerSession struct {
	Contract *AgentVaultCaller // Generic contract caller binding to set the session for
	CallOpts bind.CallOpts     // Call options to use throughout this session
}

// AgentVaultTransactorSession is an auto generated write-only Go binding around an Ethereum contract,
// with pre-set transact options.
type AgentVaultTransactorSession struct {
	Contract     *AgentVaultTransactor // Generic contract transactor binding to set the session for
	TransactOpts bind.TransactOpts     // Transaction auth options to use throughout this session
}

// AgentVaultRaw is an auto generated low-level Go binding around an Ethereum contract.
type AgentVaultRaw struct {
	Contract *AgentVault // Generic contract binding to access the raw methods on
}

// AgentVaultCallerRaw is an auto generated low-level read-only Go binding around an Ethereum contract.
type AgentVaultCallerRaw struct {
	Contract *AgentVaultCaller // Generic read-only contract binding to access the raw methods on
}

// AgentVaultTransactorRaw is an auto generated low-level write-only Go binding around an Ethereum contract.
type AgentVaultTransactorRaw struct {
	Contract *AgentVaultTransactor // Generic write-only contract binding to access the raw methods on
}

// NewAgentVault creates a new instance of AgentVault, bound to a specific deployed contract.
func NewAgentVault(address common.Address, backend bind.ContractBackend) (*AgentVault, error) {
	contract, err := bindAgentVault(address, backend, backend, backend)
	if err != nil {
		return nil, err
	}
	return &AgentVault{AgentVaultCaller: AgentVaultCaller{contract: contract}, AgentVaultTransactor: AgentVaultTransactor{contract: contract}, AgentVaultFilterer: AgentVaultFilterer{contract: contract}}, nil
}

// NewAgentVaultCaller creates a new read-only instance of AgentVault, bound to a specific deployed contract.
func NewAgentVaultCaller(address common.Address, caller bind.ContractCaller) (*AgentVaultCaller, error) {
	contract, err := bindAgentVault(address, caller, nil, nil)
	if err != nil {
		return nil, err
	}
	return &AgentVaultCaller{contract: contract}, nil
}

// NewAgentVaultTransactor creates a new write-only instance of AgentVault, bound to a specific deployed contract.
func NewAgentVaultTransactor(address common.Address, transactor bind.ContractTransactor) (*AgentVaultTransactor, error) {
	contract, err := bindAgentVault(address, nil, transactor, nil)
	if err != nil {
		return nil, err
	}
	return &AgentVaultTransactor{contract: contract}, nil
}

// NewAgentVaultFilterer creates a new log filterer instance of AgentVault, bound to a specific deployed contract.
func NewAgentVaultFilterer(address common.Address, filterer bind.ContractFilterer) (*AgentVaultFilterer, error) {
	contract, err := bindAgentVault(address, nil, nil, filterer)
	if err != nil {
		return nil, err
	}
	return &AgentVaultFilterer{contract: contract}, nil
}

// bindAgentVault binds a generic wrapper to an already deployed contract.
func bindAgentVault(address common.Address, caller bind.ContractCaller, transactor bind.ContractTransactor, filterer bind.ContractFilterer) (*bind.BoundContract, error) {
	parsed, err := AgentVaultMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	return bind.NewBoundContract(address, *parsed, caller, transactor, filterer), nil
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_AgentVault *AgentVaultRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _AgentVault.Contract.AgentVaultCaller.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_AgentVault *AgentVaultRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _AgentVault.Contract.AgentVaultTransactor.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_AgentVault *AgentVaultRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _AgentVault.Contract.AgentVaultTransactor.contract.Transact(opts, method, params...)
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_AgentVault *AgentVaultCallerRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _AgentVault.Contract.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_AgentVault *AgentVaultTransactorRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _AgentVault.Contract.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_AgentVault *AgentVaultTransactorRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _AgentVault.Contract.contract.Transact(opts, method, params...)
}

// APPROVALTTL is a free data retrieval call binding the contract method 0xc1490c8e.
//
// Solidity: function APPROVAL_TTL() view returns(uint64)
func (_AgentVault *AgentVaultCaller) APPROVALTTL(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "APPROVAL_TTL")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// APPROVALTTL is a free data retrieval call binding the contract method 0xc1490c8e.
//
// Solidity: function APPROVAL_TTL() view returns(uint64)
func (_AgentVault *AgentVaultSession) APPROVALTTL() (uint64, error) {
	return _AgentVault.Contract.APPROVALTTL(&_AgentVault.CallOpts)
}

// APPROVALTTL is a free data retrieval call binding the contract method 0xc1490c8e.
//
// Solidity: function APPROVAL_TTL() view returns(uint64)
func (_AgentVault *AgentVaultCallerSession) APPROVALTTL() (uint64, error) {
	return _AgentVault.Contract.APPROVALTTL(&_AgentVault.CallOpts)
}

// MAXCHANNELSPERTASK is a free data retrieval call binding the contract method 0xf9f1b0ff.
//
// Solidity: function MAX_CHANNELS_PER_TASK() view returns(uint256)
func (_AgentVault *AgentVaultCaller) MAXCHANNELSPERTASK(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "MAX_CHANNELS_PER_TASK")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// MAXCHANNELSPERTASK is a free data retrieval call binding the contract method 0xf9f1b0ff.
//
// Solidity: function MAX_CHANNELS_PER_TASK() view returns(uint256)
func (_AgentVault *AgentVaultSession) MAXCHANNELSPERTASK() (*big.Int, error) {
	return _AgentVault.Contract.MAXCHANNELSPERTASK(&_AgentVault.CallOpts)
}

// MAXCHANNELSPERTASK is a free data retrieval call binding the contract method 0xf9f1b0ff.
//
// Solidity: function MAX_CHANNELS_PER_TASK() view returns(uint256)
func (_AgentVault *AgentVaultCallerSession) MAXCHANNELSPERTASK() (*big.Int, error) {
	return _AgentVault.Contract.MAXCHANNELSPERTASK(&_AgentVault.CallOpts)
}

// ApprovalCount is a free data retrieval call binding the contract method 0x6884d0a6.
//
// Solidity: function approvalCount() view returns(uint256)
func (_AgentVault *AgentVaultCaller) ApprovalCount(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "approvalCount")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// ApprovalCount is a free data retrieval call binding the contract method 0x6884d0a6.
//
// Solidity: function approvalCount() view returns(uint256)
func (_AgentVault *AgentVaultSession) ApprovalCount() (*big.Int, error) {
	return _AgentVault.Contract.ApprovalCount(&_AgentVault.CallOpts)
}

// ApprovalCount is a free data retrieval call binding the contract method 0x6884d0a6.
//
// Solidity: function approvalCount() view returns(uint256)
func (_AgentVault *AgentVaultCallerSession) ApprovalCount() (*big.Int, error) {
	return _AgentVault.Contract.ApprovalCount(&_AgentVault.CallOpts)
}

// CartHashOf is a free data retrieval call binding the contract method 0xa915c23f.
//
// Solidity: function cartHashOf((bytes32,bytes32,bytes32,address,uint128,bytes32,uint64,uint64) cart) view returns(bytes32)
func (_AgentVault *AgentVaultCaller) CartHashOf(opts *bind.CallOpts, cart VaultTypesCart) ([32]byte, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "cartHashOf", cart)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// CartHashOf is a free data retrieval call binding the contract method 0xa915c23f.
//
// Solidity: function cartHashOf((bytes32,bytes32,bytes32,address,uint128,bytes32,uint64,uint64) cart) view returns(bytes32)
func (_AgentVault *AgentVaultSession) CartHashOf(cart VaultTypesCart) ([32]byte, error) {
	return _AgentVault.Contract.CartHashOf(&_AgentVault.CallOpts, cart)
}

// CartHashOf is a free data retrieval call binding the contract method 0xa915c23f.
//
// Solidity: function cartHashOf((bytes32,bytes32,bytes32,address,uint128,bytes32,uint64,uint64) cart) view returns(bytes32)
func (_AgentVault *AgentVaultCallerSession) CartHashOf(cart VaultTypesCart) ([32]byte, error) {
	return _AgentVault.Contract.CartHashOf(&_AgentVault.CallOpts, cart)
}

// Channel is a free data retrieval call binding the contract method 0x7bbdb96e.
//
// Solidity: function channel() view returns(address)
func (_AgentVault *AgentVaultCaller) Channel(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "channel")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Channel is a free data retrieval call binding the contract method 0x7bbdb96e.
//
// Solidity: function channel() view returns(address)
func (_AgentVault *AgentVaultSession) Channel() (common.Address, error) {
	return _AgentVault.Contract.Channel(&_AgentVault.CallOpts)
}

// Channel is a free data retrieval call binding the contract method 0x7bbdb96e.
//
// Solidity: function channel() view returns(address)
func (_AgentVault *AgentVaultCallerSession) Channel() (common.Address, error) {
	return _AgentVault.Contract.Channel(&_AgentVault.CallOpts)
}

// ChannelTask is a free data retrieval call binding the contract method 0x25579187.
//
// Solidity: function channelTask(bytes32 ) view returns(bytes32)
func (_AgentVault *AgentVaultCaller) ChannelTask(opts *bind.CallOpts, arg0 [32]byte) ([32]byte, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "channelTask", arg0)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// ChannelTask is a free data retrieval call binding the contract method 0x25579187.
//
// Solidity: function channelTask(bytes32 ) view returns(bytes32)
func (_AgentVault *AgentVaultSession) ChannelTask(arg0 [32]byte) ([32]byte, error) {
	return _AgentVault.Contract.ChannelTask(&_AgentVault.CallOpts, arg0)
}

// ChannelTask is a free data retrieval call binding the contract method 0x25579187.
//
// Solidity: function channelTask(bytes32 ) view returns(bytes32)
func (_AgentVault *AgentVaultCallerSession) ChannelTask(arg0 [32]byte) ([32]byte, error) {
	return _AgentVault.Contract.ChannelTask(&_AgentVault.CallOpts, arg0)
}

// Eip712Domain is a free data retrieval call binding the contract method 0x84b0196e.
//
// Solidity: function eip712Domain() view returns(bytes1 fields, string name, string version, uint256 chainId, address verifyingContract, bytes32 salt, uint256[] extensions)
func (_AgentVault *AgentVaultCaller) Eip712Domain(opts *bind.CallOpts) (struct {
	Fields            [1]byte
	Name              string
	Version           string
	ChainId           *big.Int
	VerifyingContract common.Address
	Salt              [32]byte
	Extensions        []*big.Int
}, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "eip712Domain")

	outstruct := new(struct {
		Fields            [1]byte
		Name              string
		Version           string
		ChainId           *big.Int
		VerifyingContract common.Address
		Salt              [32]byte
		Extensions        []*big.Int
	})
	if err != nil {
		return *outstruct, err
	}

	outstruct.Fields = *abi.ConvertType(out[0], new([1]byte)).(*[1]byte)
	outstruct.Name = *abi.ConvertType(out[1], new(string)).(*string)
	outstruct.Version = *abi.ConvertType(out[2], new(string)).(*string)
	outstruct.ChainId = *abi.ConvertType(out[3], new(*big.Int)).(**big.Int)
	outstruct.VerifyingContract = *abi.ConvertType(out[4], new(common.Address)).(*common.Address)
	outstruct.Salt = *abi.ConvertType(out[5], new([32]byte)).(*[32]byte)
	outstruct.Extensions = *abi.ConvertType(out[6], new([]*big.Int)).(*[]*big.Int)

	return *outstruct, err

}

// Eip712Domain is a free data retrieval call binding the contract method 0x84b0196e.
//
// Solidity: function eip712Domain() view returns(bytes1 fields, string name, string version, uint256 chainId, address verifyingContract, bytes32 salt, uint256[] extensions)
func (_AgentVault *AgentVaultSession) Eip712Domain() (struct {
	Fields            [1]byte
	Name              string
	Version           string
	ChainId           *big.Int
	VerifyingContract common.Address
	Salt              [32]byte
	Extensions        []*big.Int
}, error) {
	return _AgentVault.Contract.Eip712Domain(&_AgentVault.CallOpts)
}

// Eip712Domain is a free data retrieval call binding the contract method 0x84b0196e.
//
// Solidity: function eip712Domain() view returns(bytes1 fields, string name, string version, uint256 chainId, address verifyingContract, bytes32 salt, uint256[] extensions)
func (_AgentVault *AgentVaultCallerSession) Eip712Domain() (struct {
	Fields            [1]byte
	Name              string
	Version           string
	ChainId           *big.Int
	VerifyingContract common.Address
	Salt              [32]byte
	Extensions        []*big.Int
}, error) {
	return _AgentVault.Contract.Eip712Domain(&_AgentVault.CallOpts)
}

// Escrow is a free data retrieval call binding the contract method 0xe2fdcc17.
//
// Solidity: function escrow() view returns(address)
func (_AgentVault *AgentVaultCaller) Escrow(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "escrow")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Escrow is a free data retrieval call binding the contract method 0xe2fdcc17.
//
// Solidity: function escrow() view returns(address)
func (_AgentVault *AgentVaultSession) Escrow() (common.Address, error) {
	return _AgentVault.Contract.Escrow(&_AgentVault.CallOpts)
}

// Escrow is a free data retrieval call binding the contract method 0xe2fdcc17.
//
// Solidity: function escrow() view returns(address)
func (_AgentVault *AgentVaultCallerSession) Escrow() (common.Address, error) {
	return _AgentVault.Contract.Escrow(&_AgentVault.CallOpts)
}

// GetApproval is a free data retrieval call binding the contract method 0xf658518a.
//
// Solidity: function getApproval(uint256 id) view returns((bytes32,bytes32,address,uint128,uint64,uint64,uint8))
func (_AgentVault *AgentVaultCaller) GetApproval(opts *bind.CallOpts, id *big.Int) (AgentVaultApproval, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "getApproval", id)

	if err != nil {
		return *new(AgentVaultApproval), err
	}

	out0 := *abi.ConvertType(out[0], new(AgentVaultApproval)).(*AgentVaultApproval)

	return out0, err

}

// GetApproval is a free data retrieval call binding the contract method 0xf658518a.
//
// Solidity: function getApproval(uint256 id) view returns((bytes32,bytes32,address,uint128,uint64,uint64,uint8))
func (_AgentVault *AgentVaultSession) GetApproval(id *big.Int) (AgentVaultApproval, error) {
	return _AgentVault.Contract.GetApproval(&_AgentVault.CallOpts, id)
}

// GetApproval is a free data retrieval call binding the contract method 0xf658518a.
//
// Solidity: function getApproval(uint256 id) view returns((bytes32,bytes32,address,uint128,uint64,uint64,uint8))
func (_AgentVault *AgentVaultCallerSession) GetApproval(id *big.Int) (AgentVaultApproval, error) {
	return _AgentVault.Contract.GetApproval(&_AgentVault.CallOpts, id)
}

// GetOwnerOpDigest is a free data retrieval call binding the contract method 0xa03d5f10.
//
// Solidity: function getOwnerOpDigest(bytes32 dataHash, uint256 nonce, uint64 deadline) view returns(bytes32)
func (_AgentVault *AgentVaultCaller) GetOwnerOpDigest(opts *bind.CallOpts, dataHash [32]byte, nonce *big.Int, deadline uint64) ([32]byte, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "getOwnerOpDigest", dataHash, nonce, deadline)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// GetOwnerOpDigest is a free data retrieval call binding the contract method 0xa03d5f10.
//
// Solidity: function getOwnerOpDigest(bytes32 dataHash, uint256 nonce, uint64 deadline) view returns(bytes32)
func (_AgentVault *AgentVaultSession) GetOwnerOpDigest(dataHash [32]byte, nonce *big.Int, deadline uint64) ([32]byte, error) {
	return _AgentVault.Contract.GetOwnerOpDigest(&_AgentVault.CallOpts, dataHash, nonce, deadline)
}

// GetOwnerOpDigest is a free data retrieval call binding the contract method 0xa03d5f10.
//
// Solidity: function getOwnerOpDigest(bytes32 dataHash, uint256 nonce, uint64 deadline) view returns(bytes32)
func (_AgentVault *AgentVaultCallerSession) GetOwnerOpDigest(dataHash [32]byte, nonce *big.Int, deadline uint64) ([32]byte, error) {
	return _AgentVault.Contract.GetOwnerOpDigest(&_AgentVault.CallOpts, dataHash, nonce, deadline)
}

// GetTask is a free data retrieval call binding the contract method 0x15a29035.
//
// Solidity: function getTask(bytes32 taskId) view returns((address,uint128,uint128,uint128,uint128,uint128,uint64,bytes32,bool))
func (_AgentVault *AgentVaultCaller) GetTask(opts *bind.CallOpts, taskId [32]byte) (AgentVaultTask, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "getTask", taskId)

	if err != nil {
		return *new(AgentVaultTask), err
	}

	out0 := *abi.ConvertType(out[0], new(AgentVaultTask)).(*AgentVaultTask)

	return out0, err

}

// GetTask is a free data retrieval call binding the contract method 0x15a29035.
//
// Solidity: function getTask(bytes32 taskId) view returns((address,uint128,uint128,uint128,uint128,uint128,uint64,bytes32,bool))
func (_AgentVault *AgentVaultSession) GetTask(taskId [32]byte) (AgentVaultTask, error) {
	return _AgentVault.Contract.GetTask(&_AgentVault.CallOpts, taskId)
}

// GetTask is a free data retrieval call binding the contract method 0x15a29035.
//
// Solidity: function getTask(bytes32 taskId) view returns((address,uint128,uint128,uint128,uint128,uint128,uint64,bytes32,bool))
func (_AgentVault *AgentVaultCallerSession) GetTask(taskId [32]byte) (AgentVaultTask, error) {
	return _AgentVault.Contract.GetTask(&_AgentVault.CallOpts, taskId)
}

// IntentHashOf is a free data retrieval call binding the contract method 0xb2768272.
//
// Solidity: function intentHashOf((bytes32,address,uint128,uint128,uint64,address[],uint128,bytes32) intent) pure returns(bytes32)
func (_AgentVault *AgentVaultCaller) IntentHashOf(opts *bind.CallOpts, intent VaultTypesIntent) ([32]byte, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "intentHashOf", intent)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// IntentHashOf is a free data retrieval call binding the contract method 0xb2768272.
//
// Solidity: function intentHashOf((bytes32,address,uint128,uint128,uint64,address[],uint128,bytes32) intent) pure returns(bytes32)
func (_AgentVault *AgentVaultSession) IntentHashOf(intent VaultTypesIntent) ([32]byte, error) {
	return _AgentVault.Contract.IntentHashOf(&_AgentVault.CallOpts, intent)
}

// IntentHashOf is a free data retrieval call binding the contract method 0xb2768272.
//
// Solidity: function intentHashOf((bytes32,address,uint128,uint128,uint64,address[],uint128,bytes32) intent) pure returns(bytes32)
func (_AgentVault *AgentVaultCallerSession) IntentHashOf(intent VaultTypesIntent) ([32]byte, error) {
	return _AgentVault.Contract.IntentHashOf(&_AgentVault.CallOpts, intent)
}

// IsPayee is a free data retrieval call binding the contract method 0x366653a9.
//
// Solidity: function isPayee(address ) view returns(bool)
func (_AgentVault *AgentVaultCaller) IsPayee(opts *bind.CallOpts, arg0 common.Address) (bool, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "isPayee", arg0)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// IsPayee is a free data retrieval call binding the contract method 0x366653a9.
//
// Solidity: function isPayee(address ) view returns(bool)
func (_AgentVault *AgentVaultSession) IsPayee(arg0 common.Address) (bool, error) {
	return _AgentVault.Contract.IsPayee(&_AgentVault.CallOpts, arg0)
}

// IsPayee is a free data retrieval call binding the contract method 0x366653a9.
//
// Solidity: function isPayee(address ) view returns(bool)
func (_AgentVault *AgentVaultCallerSession) IsPayee(arg0 common.Address) (bool, error) {
	return _AgentVault.Contract.IsPayee(&_AgentVault.CallOpts, arg0)
}

// Owner is a free data retrieval call binding the contract method 0x8da5cb5b.
//
// Solidity: function owner() view returns(address)
func (_AgentVault *AgentVaultCaller) Owner(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "owner")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Owner is a free data retrieval call binding the contract method 0x8da5cb5b.
//
// Solidity: function owner() view returns(address)
func (_AgentVault *AgentVaultSession) Owner() (common.Address, error) {
	return _AgentVault.Contract.Owner(&_AgentVault.CallOpts)
}

// Owner is a free data retrieval call binding the contract method 0x8da5cb5b.
//
// Solidity: function owner() view returns(address)
func (_AgentVault *AgentVaultCallerSession) Owner() (common.Address, error) {
	return _AgentVault.Contract.Owner(&_AgentVault.CallOpts)
}

// RemainingToday is a free data retrieval call binding the contract method 0xfc3c5515.
//
// Solidity: function remainingToday() view returns(uint128)
func (_AgentVault *AgentVaultCaller) RemainingToday(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "remainingToday")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// RemainingToday is a free data retrieval call binding the contract method 0xfc3c5515.
//
// Solidity: function remainingToday() view returns(uint128)
func (_AgentVault *AgentVaultSession) RemainingToday() (*big.Int, error) {
	return _AgentVault.Contract.RemainingToday(&_AgentVault.CallOpts)
}

// RemainingToday is a free data retrieval call binding the contract method 0xfc3c5515.
//
// Solidity: function remainingToday() view returns(uint128)
func (_AgentVault *AgentVaultCallerSession) RemainingToday() (*big.Int, error) {
	return _AgentVault.Contract.RemainingToday(&_AgentVault.CallOpts)
}

// Rules is a free data retrieval call binding the contract method 0x52f6747a.
//
// Solidity: function rules() view returns((uint128,uint128,bool))
func (_AgentVault *AgentVaultCaller) Rules(opts *bind.CallOpts) (VaultTypesRules, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "rules")

	if err != nil {
		return *new(VaultTypesRules), err
	}

	out0 := *abi.ConvertType(out[0], new(VaultTypesRules)).(*VaultTypesRules)

	return out0, err

}

// Rules is a free data retrieval call binding the contract method 0x52f6747a.
//
// Solidity: function rules() view returns((uint128,uint128,bool))
func (_AgentVault *AgentVaultSession) Rules() (VaultTypesRules, error) {
	return _AgentVault.Contract.Rules(&_AgentVault.CallOpts)
}

// Rules is a free data retrieval call binding the contract method 0x52f6747a.
//
// Solidity: function rules() view returns((uint128,uint128,bool))
func (_AgentVault *AgentVaultCallerSession) Rules() (VaultTypesRules, error) {
	return _AgentVault.Contract.Rules(&_AgentVault.CallOpts)
}

// TaskChannels is a free data retrieval call binding the contract method 0xff08d18b.
//
// Solidity: function taskChannels(bytes32 taskId) view returns(bytes32[])
func (_AgentVault *AgentVaultCaller) TaskChannels(opts *bind.CallOpts, taskId [32]byte) ([][32]byte, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "taskChannels", taskId)

	if err != nil {
		return *new([][32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([][32]byte)).(*[][32]byte)

	return out0, err

}

// TaskChannels is a free data retrieval call binding the contract method 0xff08d18b.
//
// Solidity: function taskChannels(bytes32 taskId) view returns(bytes32[])
func (_AgentVault *AgentVaultSession) TaskChannels(taskId [32]byte) ([][32]byte, error) {
	return _AgentVault.Contract.TaskChannels(&_AgentVault.CallOpts, taskId)
}

// TaskChannels is a free data retrieval call binding the contract method 0xff08d18b.
//
// Solidity: function taskChannels(bytes32 taskId) view returns(bytes32[])
func (_AgentVault *AgentVaultCallerSession) TaskChannels(taskId [32]byte) ([][32]byte, error) {
	return _AgentVault.Contract.TaskChannels(&_AgentVault.CallOpts, taskId)
}

// TaskMerchant is a free data retrieval call binding the contract method 0xcd46462f.
//
// Solidity: function taskMerchant(bytes32 , address ) view returns(bool)
func (_AgentVault *AgentVaultCaller) TaskMerchant(opts *bind.CallOpts, arg0 [32]byte, arg1 common.Address) (bool, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "taskMerchant", arg0, arg1)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// TaskMerchant is a free data retrieval call binding the contract method 0xcd46462f.
//
// Solidity: function taskMerchant(bytes32 , address ) view returns(bool)
func (_AgentVault *AgentVaultSession) TaskMerchant(arg0 [32]byte, arg1 common.Address) (bool, error) {
	return _AgentVault.Contract.TaskMerchant(&_AgentVault.CallOpts, arg0, arg1)
}

// TaskMerchant is a free data retrieval call binding the contract method 0xcd46462f.
//
// Solidity: function taskMerchant(bytes32 , address ) view returns(bool)
func (_AgentVault *AgentVaultCallerSession) TaskMerchant(arg0 [32]byte, arg1 common.Address) (bool, error) {
	return _AgentVault.Contract.TaskMerchant(&_AgentVault.CallOpts, arg0, arg1)
}

// Token is a free data retrieval call binding the contract method 0xfc0c546a.
//
// Solidity: function token() view returns(address)
func (_AgentVault *AgentVaultCaller) Token(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "token")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Token is a free data retrieval call binding the contract method 0xfc0c546a.
//
// Solidity: function token() view returns(address)
func (_AgentVault *AgentVaultSession) Token() (common.Address, error) {
	return _AgentVault.Contract.Token(&_AgentVault.CallOpts)
}

// Token is a free data retrieval call binding the contract method 0xfc0c546a.
//
// Solidity: function token() view returns(address)
func (_AgentVault *AgentVaultCallerSession) Token() (common.Address, error) {
	return _AgentVault.Contract.Token(&_AgentVault.CallOpts)
}

// UsedCart is a free data retrieval call binding the contract method 0xde39c1b7.
//
// Solidity: function usedCart(bytes32 ) view returns(bool)
func (_AgentVault *AgentVaultCaller) UsedCart(opts *bind.CallOpts, arg0 [32]byte) (bool, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "usedCart", arg0)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// UsedCart is a free data retrieval call binding the contract method 0xde39c1b7.
//
// Solidity: function usedCart(bytes32 ) view returns(bool)
func (_AgentVault *AgentVaultSession) UsedCart(arg0 [32]byte) (bool, error) {
	return _AgentVault.Contract.UsedCart(&_AgentVault.CallOpts, arg0)
}

// UsedCart is a free data retrieval call binding the contract method 0xde39c1b7.
//
// Solidity: function usedCart(bytes32 ) view returns(bool)
func (_AgentVault *AgentVaultCallerSession) UsedCart(arg0 [32]byte) (bool, error) {
	return _AgentVault.Contract.UsedCart(&_AgentVault.CallOpts, arg0)
}

// UsedNonce is a free data retrieval call binding the contract method 0xf90a2f30.
//
// Solidity: function usedNonce(address , uint256 ) view returns(bool)
func (_AgentVault *AgentVaultCaller) UsedNonce(opts *bind.CallOpts, arg0 common.Address, arg1 *big.Int) (bool, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "usedNonce", arg0, arg1)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// UsedNonce is a free data retrieval call binding the contract method 0xf90a2f30.
//
// Solidity: function usedNonce(address , uint256 ) view returns(bool)
func (_AgentVault *AgentVaultSession) UsedNonce(arg0 common.Address, arg1 *big.Int) (bool, error) {
	return _AgentVault.Contract.UsedNonce(&_AgentVault.CallOpts, arg0, arg1)
}

// UsedNonce is a free data retrieval call binding the contract method 0xf90a2f30.
//
// Solidity: function usedNonce(address , uint256 ) view returns(bool)
func (_AgentVault *AgentVaultCallerSession) UsedNonce(arg0 common.Address, arg1 *big.Int) (bool, error) {
	return _AgentVault.Contract.UsedNonce(&_AgentVault.CallOpts, arg0, arg1)
}

// WindowSpent is a free data retrieval call binding the contract method 0x4073ca27.
//
// Solidity: function windowSpent() view returns(uint128)
func (_AgentVault *AgentVaultCaller) WindowSpent(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "windowSpent")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// WindowSpent is a free data retrieval call binding the contract method 0x4073ca27.
//
// Solidity: function windowSpent() view returns(uint128)
func (_AgentVault *AgentVaultSession) WindowSpent() (*big.Int, error) {
	return _AgentVault.Contract.WindowSpent(&_AgentVault.CallOpts)
}

// WindowSpent is a free data retrieval call binding the contract method 0x4073ca27.
//
// Solidity: function windowSpent() view returns(uint128)
func (_AgentVault *AgentVaultCallerSession) WindowSpent() (*big.Int, error) {
	return _AgentVault.Contract.WindowSpent(&_AgentVault.CallOpts)
}

// WindowStart is a free data retrieval call binding the contract method 0xb0c2783a.
//
// Solidity: function windowStart() view returns(uint64)
func (_AgentVault *AgentVaultCaller) WindowStart(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _AgentVault.contract.Call(opts, &out, "windowStart")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// WindowStart is a free data retrieval call binding the contract method 0xb0c2783a.
//
// Solidity: function windowStart() view returns(uint64)
func (_AgentVault *AgentVaultSession) WindowStart() (uint64, error) {
	return _AgentVault.Contract.WindowStart(&_AgentVault.CallOpts)
}

// WindowStart is a free data retrieval call binding the contract method 0xb0c2783a.
//
// Solidity: function windowStart() view returns(uint64)
func (_AgentVault *AgentVaultCallerSession) WindowStart() (uint64, error) {
	return _AgentVault.Contract.WindowStart(&_AgentVault.CallOpts)
}

// Approve is a paid mutator transaction binding the contract method 0xb759f954.
//
// Solidity: function approve(uint256 id) returns()
func (_AgentVault *AgentVaultTransactor) Approve(opts *bind.TransactOpts, id *big.Int) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "approve", id)
}

// Approve is a paid mutator transaction binding the contract method 0xb759f954.
//
// Solidity: function approve(uint256 id) returns()
func (_AgentVault *AgentVaultSession) Approve(id *big.Int) (*types.Transaction, error) {
	return _AgentVault.Contract.Approve(&_AgentVault.TransactOpts, id)
}

// Approve is a paid mutator transaction binding the contract method 0xb759f954.
//
// Solidity: function approve(uint256 id) returns()
func (_AgentVault *AgentVaultTransactorSession) Approve(id *big.Int) (*types.Transaction, error) {
	return _AgentVault.Contract.Approve(&_AgentVault.TransactOpts, id)
}

// CloseTask is a paid mutator transaction binding the contract method 0xe853202f.
//
// Solidity: function closeTask(bytes32 taskId) returns()
func (_AgentVault *AgentVaultTransactor) CloseTask(opts *bind.TransactOpts, taskId [32]byte) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "closeTask", taskId)
}

// CloseTask is a paid mutator transaction binding the contract method 0xe853202f.
//
// Solidity: function closeTask(bytes32 taskId) returns()
func (_AgentVault *AgentVaultSession) CloseTask(taskId [32]byte) (*types.Transaction, error) {
	return _AgentVault.Contract.CloseTask(&_AgentVault.TransactOpts, taskId)
}

// CloseTask is a paid mutator transaction binding the contract method 0xe853202f.
//
// Solidity: function closeTask(bytes32 taskId) returns()
func (_AgentVault *AgentVaultTransactorSession) CloseTask(taskId [32]byte) (*types.Transaction, error) {
	return _AgentVault.Contract.CloseTask(&_AgentVault.TransactOpts, taskId)
}

// ConfirmOrder is a paid mutator transaction binding the contract method 0x50d18b70.
//
// Solidity: function confirmOrder(bytes32 orderKey) returns()
func (_AgentVault *AgentVaultTransactor) ConfirmOrder(opts *bind.TransactOpts, orderKey [32]byte) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "confirmOrder", orderKey)
}

// ConfirmOrder is a paid mutator transaction binding the contract method 0x50d18b70.
//
// Solidity: function confirmOrder(bytes32 orderKey) returns()
func (_AgentVault *AgentVaultSession) ConfirmOrder(orderKey [32]byte) (*types.Transaction, error) {
	return _AgentVault.Contract.ConfirmOrder(&_AgentVault.TransactOpts, orderKey)
}

// ConfirmOrder is a paid mutator transaction binding the contract method 0x50d18b70.
//
// Solidity: function confirmOrder(bytes32 orderKey) returns()
func (_AgentVault *AgentVaultTransactorSession) ConfirmOrder(orderKey [32]byte) (*types.Transaction, error) {
	return _AgentVault.Contract.ConfirmOrder(&_AgentVault.TransactOpts, orderKey)
}

// CreateTask is a paid mutator transaction binding the contract method 0xd96f4f93.
//
// Solidity: function createTask((bytes32,address,uint128,uint128,uint64,address[],uint128,bytes32) intent) returns()
func (_AgentVault *AgentVaultTransactor) CreateTask(opts *bind.TransactOpts, intent VaultTypesIntent) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "createTask", intent)
}

// CreateTask is a paid mutator transaction binding the contract method 0xd96f4f93.
//
// Solidity: function createTask((bytes32,address,uint128,uint128,uint64,address[],uint128,bytes32) intent) returns()
func (_AgentVault *AgentVaultSession) CreateTask(intent VaultTypesIntent) (*types.Transaction, error) {
	return _AgentVault.Contract.CreateTask(&_AgentVault.TransactOpts, intent)
}

// CreateTask is a paid mutator transaction binding the contract method 0xd96f4f93.
//
// Solidity: function createTask((bytes32,address,uint128,uint128,uint64,address[],uint128,bytes32) intent) returns()
func (_AgentVault *AgentVaultTransactorSession) CreateTask(intent VaultTypesIntent) (*types.Transaction, error) {
	return _AgentVault.Contract.CreateTask(&_AgentVault.TransactOpts, intent)
}

// DisputeOrder is a paid mutator transaction binding the contract method 0x3e4e3792.
//
// Solidity: function disputeOrder(bytes32 orderKey) returns()
func (_AgentVault *AgentVaultTransactor) DisputeOrder(opts *bind.TransactOpts, orderKey [32]byte) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "disputeOrder", orderKey)
}

// DisputeOrder is a paid mutator transaction binding the contract method 0x3e4e3792.
//
// Solidity: function disputeOrder(bytes32 orderKey) returns()
func (_AgentVault *AgentVaultSession) DisputeOrder(orderKey [32]byte) (*types.Transaction, error) {
	return _AgentVault.Contract.DisputeOrder(&_AgentVault.TransactOpts, orderKey)
}

// DisputeOrder is a paid mutator transaction binding the contract method 0x3e4e3792.
//
// Solidity: function disputeOrder(bytes32 orderKey) returns()
func (_AgentVault *AgentVaultTransactorSession) DisputeOrder(orderKey [32]byte) (*types.Transaction, error) {
	return _AgentVault.Contract.DisputeOrder(&_AgentVault.TransactOpts, orderKey)
}

// ExecuteOwnerOp is a paid mutator transaction binding the contract method 0x6faa31ed.
//
// Solidity: function executeOwnerOp(bytes data, uint256 nonce, uint64 deadline, bytes signature) returns()
func (_AgentVault *AgentVaultTransactor) ExecuteOwnerOp(opts *bind.TransactOpts, data []byte, nonce *big.Int, deadline uint64, signature []byte) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "executeOwnerOp", data, nonce, deadline, signature)
}

// ExecuteOwnerOp is a paid mutator transaction binding the contract method 0x6faa31ed.
//
// Solidity: function executeOwnerOp(bytes data, uint256 nonce, uint64 deadline, bytes signature) returns()
func (_AgentVault *AgentVaultSession) ExecuteOwnerOp(data []byte, nonce *big.Int, deadline uint64, signature []byte) (*types.Transaction, error) {
	return _AgentVault.Contract.ExecuteOwnerOp(&_AgentVault.TransactOpts, data, nonce, deadline, signature)
}

// ExecuteOwnerOp is a paid mutator transaction binding the contract method 0x6faa31ed.
//
// Solidity: function executeOwnerOp(bytes data, uint256 nonce, uint64 deadline, bytes signature) returns()
func (_AgentVault *AgentVaultTransactorSession) ExecuteOwnerOp(data []byte, nonce *big.Int, deadline uint64, signature []byte) (*types.Transaction, error) {
	return _AgentVault.Contract.ExecuteOwnerOp(&_AgentVault.TransactOpts, data, nonce, deadline, signature)
}

// ExpireApproval is a paid mutator transaction binding the contract method 0x8e7aa5ed.
//
// Solidity: function expireApproval(uint256 id) returns()
func (_AgentVault *AgentVaultTransactor) ExpireApproval(opts *bind.TransactOpts, id *big.Int) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "expireApproval", id)
}

// ExpireApproval is a paid mutator transaction binding the contract method 0x8e7aa5ed.
//
// Solidity: function expireApproval(uint256 id) returns()
func (_AgentVault *AgentVaultSession) ExpireApproval(id *big.Int) (*types.Transaction, error) {
	return _AgentVault.Contract.ExpireApproval(&_AgentVault.TransactOpts, id)
}

// ExpireApproval is a paid mutator transaction binding the contract method 0x8e7aa5ed.
//
// Solidity: function expireApproval(uint256 id) returns()
func (_AgentVault *AgentVaultTransactorSession) ExpireApproval(id *big.Int) (*types.Transaction, error) {
	return _AgentVault.Contract.ExpireApproval(&_AgentVault.TransactOpts, id)
}

// FundHot is a paid mutator transaction binding the contract method 0x7967f8b2.
//
// Solidity: function fundHot((bytes32,uint256,uint64,bytes) a, uint128 amount) returns()
func (_AgentVault *AgentVaultTransactor) FundHot(opts *bind.TransactOpts, a AgentVaultSessionAuth, amount *big.Int) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "fundHot", a, amount)
}

// FundHot is a paid mutator transaction binding the contract method 0x7967f8b2.
//
// Solidity: function fundHot((bytes32,uint256,uint64,bytes) a, uint128 amount) returns()
func (_AgentVault *AgentVaultSession) FundHot(a AgentVaultSessionAuth, amount *big.Int) (*types.Transaction, error) {
	return _AgentVault.Contract.FundHot(&_AgentVault.TransactOpts, a, amount)
}

// FundHot is a paid mutator transaction binding the contract method 0x7967f8b2.
//
// Solidity: function fundHot((bytes32,uint256,uint64,bytes) a, uint128 amount) returns()
func (_AgentVault *AgentVaultTransactorSession) FundHot(a AgentVaultSessionAuth, amount *big.Int) (*types.Transaction, error) {
	return _AgentVault.Contract.FundHot(&_AgentVault.TransactOpts, a, amount)
}

// OpenChannel is a paid mutator transaction binding the contract method 0xd6658817.
//
// Solidity: function openChannel((bytes32,uint256,uint64,bytes) a, address payee, uint128 deposit, bytes32 salt) returns(bytes32 channelId)
func (_AgentVault *AgentVaultTransactor) OpenChannel(opts *bind.TransactOpts, a AgentVaultSessionAuth, payee common.Address, deposit *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "openChannel", a, payee, deposit, salt)
}

// OpenChannel is a paid mutator transaction binding the contract method 0xd6658817.
//
// Solidity: function openChannel((bytes32,uint256,uint64,bytes) a, address payee, uint128 deposit, bytes32 salt) returns(bytes32 channelId)
func (_AgentVault *AgentVaultSession) OpenChannel(a AgentVaultSessionAuth, payee common.Address, deposit *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _AgentVault.Contract.OpenChannel(&_AgentVault.TransactOpts, a, payee, deposit, salt)
}

// OpenChannel is a paid mutator transaction binding the contract method 0xd6658817.
//
// Solidity: function openChannel((bytes32,uint256,uint64,bytes) a, address payee, uint128 deposit, bytes32 salt) returns(bytes32 channelId)
func (_AgentVault *AgentVaultTransactorSession) OpenChannel(a AgentVaultSessionAuth, payee common.Address, deposit *big.Int, salt [32]byte) (*types.Transaction, error) {
	return _AgentVault.Contract.OpenChannel(&_AgentVault.TransactOpts, a, payee, deposit, salt)
}

// PayCart is a paid mutator transaction binding the contract method 0xe4b503b3.
//
// Solidity: function payCart((bytes32,uint256,uint64,bytes) a, (bytes32,bytes32,bytes32,address,uint128,bytes32,uint64,uint64) cart, bytes merchantSig) returns(uint256 approvalId)
func (_AgentVault *AgentVaultTransactor) PayCart(opts *bind.TransactOpts, a AgentVaultSessionAuth, cart VaultTypesCart, merchantSig []byte) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "payCart", a, cart, merchantSig)
}

// PayCart is a paid mutator transaction binding the contract method 0xe4b503b3.
//
// Solidity: function payCart((bytes32,uint256,uint64,bytes) a, (bytes32,bytes32,bytes32,address,uint128,bytes32,uint64,uint64) cart, bytes merchantSig) returns(uint256 approvalId)
func (_AgentVault *AgentVaultSession) PayCart(a AgentVaultSessionAuth, cart VaultTypesCart, merchantSig []byte) (*types.Transaction, error) {
	return _AgentVault.Contract.PayCart(&_AgentVault.TransactOpts, a, cart, merchantSig)
}

// PayCart is a paid mutator transaction binding the contract method 0xe4b503b3.
//
// Solidity: function payCart((bytes32,uint256,uint64,bytes) a, (bytes32,bytes32,bytes32,address,uint128,bytes32,uint64,uint64) cart, bytes merchantSig) returns(uint256 approvalId)
func (_AgentVault *AgentVaultTransactorSession) PayCart(a AgentVaultSessionAuth, cart VaultTypesCart, merchantSig []byte) (*types.Transaction, error) {
	return _AgentVault.Contract.PayCart(&_AgentVault.TransactOpts, a, cart, merchantSig)
}

// Reject is a paid mutator transaction binding the contract method 0xb8adaa11.
//
// Solidity: function reject(uint256 id) returns()
func (_AgentVault *AgentVaultTransactor) Reject(opts *bind.TransactOpts, id *big.Int) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "reject", id)
}

// Reject is a paid mutator transaction binding the contract method 0xb8adaa11.
//
// Solidity: function reject(uint256 id) returns()
func (_AgentVault *AgentVaultSession) Reject(id *big.Int) (*types.Transaction, error) {
	return _AgentVault.Contract.Reject(&_AgentVault.TransactOpts, id)
}

// Reject is a paid mutator transaction binding the contract method 0xb8adaa11.
//
// Solidity: function reject(uint256 id) returns()
func (_AgentVault *AgentVaultTransactorSession) Reject(id *big.Int) (*types.Transaction, error) {
	return _AgentVault.Contract.Reject(&_AgentVault.TransactOpts, id)
}

// RequestCloseChannel is a paid mutator transaction binding the contract method 0x89ff9d78.
//
// Solidity: function requestCloseChannel(bytes32 channelId) returns()
func (_AgentVault *AgentVaultTransactor) RequestCloseChannel(opts *bind.TransactOpts, channelId [32]byte) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "requestCloseChannel", channelId)
}

// RequestCloseChannel is a paid mutator transaction binding the contract method 0x89ff9d78.
//
// Solidity: function requestCloseChannel(bytes32 channelId) returns()
func (_AgentVault *AgentVaultSession) RequestCloseChannel(channelId [32]byte) (*types.Transaction, error) {
	return _AgentVault.Contract.RequestCloseChannel(&_AgentVault.TransactOpts, channelId)
}

// RequestCloseChannel is a paid mutator transaction binding the contract method 0x89ff9d78.
//
// Solidity: function requestCloseChannel(bytes32 channelId) returns()
func (_AgentVault *AgentVaultTransactorSession) RequestCloseChannel(channelId [32]byte) (*types.Transaction, error) {
	return _AgentVault.Contract.RequestCloseChannel(&_AgentVault.TransactOpts, channelId)
}

// RevokeTask is a paid mutator transaction binding the contract method 0xb6145185.
//
// Solidity: function revokeTask(bytes32 taskId) returns()
func (_AgentVault *AgentVaultTransactor) RevokeTask(opts *bind.TransactOpts, taskId [32]byte) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "revokeTask", taskId)
}

// RevokeTask is a paid mutator transaction binding the contract method 0xb6145185.
//
// Solidity: function revokeTask(bytes32 taskId) returns()
func (_AgentVault *AgentVaultSession) RevokeTask(taskId [32]byte) (*types.Transaction, error) {
	return _AgentVault.Contract.RevokeTask(&_AgentVault.TransactOpts, taskId)
}

// RevokeTask is a paid mutator transaction binding the contract method 0xb6145185.
//
// Solidity: function revokeTask(bytes32 taskId) returns()
func (_AgentVault *AgentVaultTransactorSession) RevokeTask(taskId [32]byte) (*types.Transaction, error) {
	return _AgentVault.Contract.RevokeTask(&_AgentVault.TransactOpts, taskId)
}

// SetPaused is a paid mutator transaction binding the contract method 0x16c38b3c.
//
// Solidity: function setPaused(bool paused_) returns()
func (_AgentVault *AgentVaultTransactor) SetPaused(opts *bind.TransactOpts, paused_ bool) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "setPaused", paused_)
}

// SetPaused is a paid mutator transaction binding the contract method 0x16c38b3c.
//
// Solidity: function setPaused(bool paused_) returns()
func (_AgentVault *AgentVaultSession) SetPaused(paused_ bool) (*types.Transaction, error) {
	return _AgentVault.Contract.SetPaused(&_AgentVault.TransactOpts, paused_)
}

// SetPaused is a paid mutator transaction binding the contract method 0x16c38b3c.
//
// Solidity: function setPaused(bool paused_) returns()
func (_AgentVault *AgentVaultTransactorSession) SetPaused(paused_ bool) (*types.Transaction, error) {
	return _AgentVault.Contract.SetPaused(&_AgentVault.TransactOpts, paused_)
}

// SetPayee is a paid mutator transaction binding the contract method 0x34764f3d.
//
// Solidity: function setPayee(address payee, bool allowed) returns()
func (_AgentVault *AgentVaultTransactor) SetPayee(opts *bind.TransactOpts, payee common.Address, allowed bool) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "setPayee", payee, allowed)
}

// SetPayee is a paid mutator transaction binding the contract method 0x34764f3d.
//
// Solidity: function setPayee(address payee, bool allowed) returns()
func (_AgentVault *AgentVaultSession) SetPayee(payee common.Address, allowed bool) (*types.Transaction, error) {
	return _AgentVault.Contract.SetPayee(&_AgentVault.TransactOpts, payee, allowed)
}

// SetPayee is a paid mutator transaction binding the contract method 0x34764f3d.
//
// Solidity: function setPayee(address payee, bool allowed) returns()
func (_AgentVault *AgentVaultTransactorSession) SetPayee(payee common.Address, allowed bool) (*types.Transaction, error) {
	return _AgentVault.Contract.SetPayee(&_AgentVault.TransactOpts, payee, allowed)
}

// SetRules is a paid mutator transaction binding the contract method 0x65be2e5f.
//
// Solidity: function setRules((uint128,uint128,bool) newRules) returns()
func (_AgentVault *AgentVaultTransactor) SetRules(opts *bind.TransactOpts, newRules VaultTypesRules) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "setRules", newRules)
}

// SetRules is a paid mutator transaction binding the contract method 0x65be2e5f.
//
// Solidity: function setRules((uint128,uint128,bool) newRules) returns()
func (_AgentVault *AgentVaultSession) SetRules(newRules VaultTypesRules) (*types.Transaction, error) {
	return _AgentVault.Contract.SetRules(&_AgentVault.TransactOpts, newRules)
}

// SetRules is a paid mutator transaction binding the contract method 0x65be2e5f.
//
// Solidity: function setRules((uint128,uint128,bool) newRules) returns()
func (_AgentVault *AgentVaultTransactorSession) SetRules(newRules VaultTypesRules) (*types.Transaction, error) {
	return _AgentVault.Contract.SetRules(&_AgentVault.TransactOpts, newRules)
}

// TopUpChannel is a paid mutator transaction binding the contract method 0x160fbec1.
//
// Solidity: function topUpChannel((bytes32,uint256,uint64,bytes) a, bytes32 channelId, uint128 amount) returns()
func (_AgentVault *AgentVaultTransactor) TopUpChannel(opts *bind.TransactOpts, a AgentVaultSessionAuth, channelId [32]byte, amount *big.Int) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "topUpChannel", a, channelId, amount)
}

// TopUpChannel is a paid mutator transaction binding the contract method 0x160fbec1.
//
// Solidity: function topUpChannel((bytes32,uint256,uint64,bytes) a, bytes32 channelId, uint128 amount) returns()
func (_AgentVault *AgentVaultSession) TopUpChannel(a AgentVaultSessionAuth, channelId [32]byte, amount *big.Int) (*types.Transaction, error) {
	return _AgentVault.Contract.TopUpChannel(&_AgentVault.TransactOpts, a, channelId, amount)
}

// TopUpChannel is a paid mutator transaction binding the contract method 0x160fbec1.
//
// Solidity: function topUpChannel((bytes32,uint256,uint64,bytes) a, bytes32 channelId, uint128 amount) returns()
func (_AgentVault *AgentVaultTransactorSession) TopUpChannel(a AgentVaultSessionAuth, channelId [32]byte, amount *big.Int) (*types.Transaction, error) {
	return _AgentVault.Contract.TopUpChannel(&_AgentVault.TransactOpts, a, channelId, amount)
}

// Withdraw is a paid mutator transaction binding the contract method 0x08fab167.
//
// Solidity: function withdraw(address to, uint128 amount) returns()
func (_AgentVault *AgentVaultTransactor) Withdraw(opts *bind.TransactOpts, to common.Address, amount *big.Int) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "withdraw", to, amount)
}

// Withdraw is a paid mutator transaction binding the contract method 0x08fab167.
//
// Solidity: function withdraw(address to, uint128 amount) returns()
func (_AgentVault *AgentVaultSession) Withdraw(to common.Address, amount *big.Int) (*types.Transaction, error) {
	return _AgentVault.Contract.Withdraw(&_AgentVault.TransactOpts, to, amount)
}

// Withdraw is a paid mutator transaction binding the contract method 0x08fab167.
//
// Solidity: function withdraw(address to, uint128 amount) returns()
func (_AgentVault *AgentVaultTransactorSession) Withdraw(to common.Address, amount *big.Int) (*types.Transaction, error) {
	return _AgentVault.Contract.Withdraw(&_AgentVault.TransactOpts, to, amount)
}

// WithdrawChannel is a paid mutator transaction binding the contract method 0x0771c1d1.
//
// Solidity: function withdrawChannel(bytes32 channelId) returns()
func (_AgentVault *AgentVaultTransactor) WithdrawChannel(opts *bind.TransactOpts, channelId [32]byte) (*types.Transaction, error) {
	return _AgentVault.contract.Transact(opts, "withdrawChannel", channelId)
}

// WithdrawChannel is a paid mutator transaction binding the contract method 0x0771c1d1.
//
// Solidity: function withdrawChannel(bytes32 channelId) returns()
func (_AgentVault *AgentVaultSession) WithdrawChannel(channelId [32]byte) (*types.Transaction, error) {
	return _AgentVault.Contract.WithdrawChannel(&_AgentVault.TransactOpts, channelId)
}

// WithdrawChannel is a paid mutator transaction binding the contract method 0x0771c1d1.
//
// Solidity: function withdrawChannel(bytes32 channelId) returns()
func (_AgentVault *AgentVaultTransactorSession) WithdrawChannel(channelId [32]byte) (*types.Transaction, error) {
	return _AgentVault.Contract.WithdrawChannel(&_AgentVault.TransactOpts, channelId)
}

// AgentVaultApprovalRequestedIterator is returned from FilterApprovalRequested and is used to iterate over the raw logs and unpacked data for ApprovalRequested events raised by the AgentVault contract.
type AgentVaultApprovalRequestedIterator struct {
	Event *AgentVaultApprovalRequested // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *AgentVaultApprovalRequestedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(AgentVaultApprovalRequested)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(AgentVaultApprovalRequested)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *AgentVaultApprovalRequestedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *AgentVaultApprovalRequestedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// AgentVaultApprovalRequested represents a ApprovalRequested event raised by the AgentVault contract.
type AgentVaultApprovalRequested struct {
	Id       *big.Int
	TaskId   [32]byte
	OrderId  [32]byte
	Merchant common.Address
	Amount   *big.Int
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterApprovalRequested is a free log retrieval operation binding the contract event 0x25070998c4c97afaeaaf55b151f6bbd565db1e385d41d32e19bcb0ec43ede1c9.
//
// Solidity: event ApprovalRequested(uint256 indexed id, bytes32 indexed taskId, bytes32 orderId, address merchant, uint128 amount)
func (_AgentVault *AgentVaultFilterer) FilterApprovalRequested(opts *bind.FilterOpts, id []*big.Int, taskId [][32]byte) (*AgentVaultApprovalRequestedIterator, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var taskIdRule []interface{}
	for _, taskIdItem := range taskId {
		taskIdRule = append(taskIdRule, taskIdItem)
	}

	logs, sub, err := _AgentVault.contract.FilterLogs(opts, "ApprovalRequested", idRule, taskIdRule)
	if err != nil {
		return nil, err
	}
	return &AgentVaultApprovalRequestedIterator{contract: _AgentVault.contract, event: "ApprovalRequested", logs: logs, sub: sub}, nil
}

// WatchApprovalRequested is a free log subscription operation binding the contract event 0x25070998c4c97afaeaaf55b151f6bbd565db1e385d41d32e19bcb0ec43ede1c9.
//
// Solidity: event ApprovalRequested(uint256 indexed id, bytes32 indexed taskId, bytes32 orderId, address merchant, uint128 amount)
func (_AgentVault *AgentVaultFilterer) WatchApprovalRequested(opts *bind.WatchOpts, sink chan<- *AgentVaultApprovalRequested, id []*big.Int, taskId [][32]byte) (event.Subscription, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}
	var taskIdRule []interface{}
	for _, taskIdItem := range taskId {
		taskIdRule = append(taskIdRule, taskIdItem)
	}

	logs, sub, err := _AgentVault.contract.WatchLogs(opts, "ApprovalRequested", idRule, taskIdRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(AgentVaultApprovalRequested)
				if err := _AgentVault.contract.UnpackLog(event, "ApprovalRequested", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseApprovalRequested is a log parse operation binding the contract event 0x25070998c4c97afaeaaf55b151f6bbd565db1e385d41d32e19bcb0ec43ede1c9.
//
// Solidity: event ApprovalRequested(uint256 indexed id, bytes32 indexed taskId, bytes32 orderId, address merchant, uint128 amount)
func (_AgentVault *AgentVaultFilterer) ParseApprovalRequested(log types.Log) (*AgentVaultApprovalRequested, error) {
	event := new(AgentVaultApprovalRequested)
	if err := _AgentVault.contract.UnpackLog(event, "ApprovalRequested", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// AgentVaultApprovalResolvedIterator is returned from FilterApprovalResolved and is used to iterate over the raw logs and unpacked data for ApprovalResolved events raised by the AgentVault contract.
type AgentVaultApprovalResolvedIterator struct {
	Event *AgentVaultApprovalResolved // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *AgentVaultApprovalResolvedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(AgentVaultApprovalResolved)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(AgentVaultApprovalResolved)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *AgentVaultApprovalResolvedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *AgentVaultApprovalResolvedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// AgentVaultApprovalResolved represents a ApprovalResolved event raised by the AgentVault contract.
type AgentVaultApprovalResolved struct {
	Id     *big.Int
	Status uint8
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterApprovalResolved is a free log retrieval operation binding the contract event 0x2ee871ac357e0d04f2d648dbc391af6e5f7bf9b3568bda031c06a9e0995efef5.
//
// Solidity: event ApprovalResolved(uint256 indexed id, uint8 status)
func (_AgentVault *AgentVaultFilterer) FilterApprovalResolved(opts *bind.FilterOpts, id []*big.Int) (*AgentVaultApprovalResolvedIterator, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}

	logs, sub, err := _AgentVault.contract.FilterLogs(opts, "ApprovalResolved", idRule)
	if err != nil {
		return nil, err
	}
	return &AgentVaultApprovalResolvedIterator{contract: _AgentVault.contract, event: "ApprovalResolved", logs: logs, sub: sub}, nil
}

// WatchApprovalResolved is a free log subscription operation binding the contract event 0x2ee871ac357e0d04f2d648dbc391af6e5f7bf9b3568bda031c06a9e0995efef5.
//
// Solidity: event ApprovalResolved(uint256 indexed id, uint8 status)
func (_AgentVault *AgentVaultFilterer) WatchApprovalResolved(opts *bind.WatchOpts, sink chan<- *AgentVaultApprovalResolved, id []*big.Int) (event.Subscription, error) {

	var idRule []interface{}
	for _, idItem := range id {
		idRule = append(idRule, idItem)
	}

	logs, sub, err := _AgentVault.contract.WatchLogs(opts, "ApprovalResolved", idRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(AgentVaultApprovalResolved)
				if err := _AgentVault.contract.UnpackLog(event, "ApprovalResolved", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseApprovalResolved is a log parse operation binding the contract event 0x2ee871ac357e0d04f2d648dbc391af6e5f7bf9b3568bda031c06a9e0995efef5.
//
// Solidity: event ApprovalResolved(uint256 indexed id, uint8 status)
func (_AgentVault *AgentVaultFilterer) ParseApprovalResolved(log types.Log) (*AgentVaultApprovalResolved, error) {
	event := new(AgentVaultApprovalResolved)
	if err := _AgentVault.contract.UnpackLog(event, "ApprovalResolved", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// AgentVaultCartPaidIterator is returned from FilterCartPaid and is used to iterate over the raw logs and unpacked data for CartPaid events raised by the AgentVault contract.
type AgentVaultCartPaidIterator struct {
	Event *AgentVaultCartPaid // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *AgentVaultCartPaidIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(AgentVaultCartPaid)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(AgentVaultCartPaid)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *AgentVaultCartPaidIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *AgentVaultCartPaidIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// AgentVaultCartPaid represents a CartPaid event raised by the AgentVault contract.
type AgentVaultCartPaid struct {
	TaskId   [32]byte
	OrderKey [32]byte
	Merchant common.Address
	OrderId  [32]byte
	Amount   *big.Int
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterCartPaid is a free log retrieval operation binding the contract event 0x4beea35df8be47ec99a4deb608cae7322a9877b637df56ec9096736dfc792973.
//
// Solidity: event CartPaid(bytes32 indexed taskId, bytes32 indexed orderKey, address indexed merchant, bytes32 orderId, uint128 amount)
func (_AgentVault *AgentVaultFilterer) FilterCartPaid(opts *bind.FilterOpts, taskId [][32]byte, orderKey [][32]byte, merchant []common.Address) (*AgentVaultCartPaidIterator, error) {

	var taskIdRule []interface{}
	for _, taskIdItem := range taskId {
		taskIdRule = append(taskIdRule, taskIdItem)
	}
	var orderKeyRule []interface{}
	for _, orderKeyItem := range orderKey {
		orderKeyRule = append(orderKeyRule, orderKeyItem)
	}
	var merchantRule []interface{}
	for _, merchantItem := range merchant {
		merchantRule = append(merchantRule, merchantItem)
	}

	logs, sub, err := _AgentVault.contract.FilterLogs(opts, "CartPaid", taskIdRule, orderKeyRule, merchantRule)
	if err != nil {
		return nil, err
	}
	return &AgentVaultCartPaidIterator{contract: _AgentVault.contract, event: "CartPaid", logs: logs, sub: sub}, nil
}

// WatchCartPaid is a free log subscription operation binding the contract event 0x4beea35df8be47ec99a4deb608cae7322a9877b637df56ec9096736dfc792973.
//
// Solidity: event CartPaid(bytes32 indexed taskId, bytes32 indexed orderKey, address indexed merchant, bytes32 orderId, uint128 amount)
func (_AgentVault *AgentVaultFilterer) WatchCartPaid(opts *bind.WatchOpts, sink chan<- *AgentVaultCartPaid, taskId [][32]byte, orderKey [][32]byte, merchant []common.Address) (event.Subscription, error) {

	var taskIdRule []interface{}
	for _, taskIdItem := range taskId {
		taskIdRule = append(taskIdRule, taskIdItem)
	}
	var orderKeyRule []interface{}
	for _, orderKeyItem := range orderKey {
		orderKeyRule = append(orderKeyRule, orderKeyItem)
	}
	var merchantRule []interface{}
	for _, merchantItem := range merchant {
		merchantRule = append(merchantRule, merchantItem)
	}

	logs, sub, err := _AgentVault.contract.WatchLogs(opts, "CartPaid", taskIdRule, orderKeyRule, merchantRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(AgentVaultCartPaid)
				if err := _AgentVault.contract.UnpackLog(event, "CartPaid", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseCartPaid is a log parse operation binding the contract event 0x4beea35df8be47ec99a4deb608cae7322a9877b637df56ec9096736dfc792973.
//
// Solidity: event CartPaid(bytes32 indexed taskId, bytes32 indexed orderKey, address indexed merchant, bytes32 orderId, uint128 amount)
func (_AgentVault *AgentVaultFilterer) ParseCartPaid(log types.Log) (*AgentVaultCartPaid, error) {
	event := new(AgentVaultCartPaid)
	if err := _AgentVault.contract.UnpackLog(event, "CartPaid", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// AgentVaultChannelOpenedIterator is returned from FilterChannelOpened and is used to iterate over the raw logs and unpacked data for ChannelOpened events raised by the AgentVault contract.
type AgentVaultChannelOpenedIterator struct {
	Event *AgentVaultChannelOpened // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *AgentVaultChannelOpenedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(AgentVaultChannelOpened)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(AgentVaultChannelOpened)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *AgentVaultChannelOpenedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *AgentVaultChannelOpenedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// AgentVaultChannelOpened represents a ChannelOpened event raised by the AgentVault contract.
type AgentVaultChannelOpened struct {
	TaskId    [32]byte
	ChannelId [32]byte
	Payee     common.Address
	Deposit   *big.Int
	Raw       types.Log // Blockchain specific contextual infos
}

// FilterChannelOpened is a free log retrieval operation binding the contract event 0xe1cfccf09e76f0982aa982ba0ab8d8bda5ced97d209e08e4577c2dcf302d3f81.
//
// Solidity: event ChannelOpened(bytes32 indexed taskId, bytes32 indexed channelId, address indexed payee, uint128 deposit)
func (_AgentVault *AgentVaultFilterer) FilterChannelOpened(opts *bind.FilterOpts, taskId [][32]byte, channelId [][32]byte, payee []common.Address) (*AgentVaultChannelOpenedIterator, error) {

	var taskIdRule []interface{}
	for _, taskIdItem := range taskId {
		taskIdRule = append(taskIdRule, taskIdItem)
	}
	var channelIdRule []interface{}
	for _, channelIdItem := range channelId {
		channelIdRule = append(channelIdRule, channelIdItem)
	}
	var payeeRule []interface{}
	for _, payeeItem := range payee {
		payeeRule = append(payeeRule, payeeItem)
	}

	logs, sub, err := _AgentVault.contract.FilterLogs(opts, "ChannelOpened", taskIdRule, channelIdRule, payeeRule)
	if err != nil {
		return nil, err
	}
	return &AgentVaultChannelOpenedIterator{contract: _AgentVault.contract, event: "ChannelOpened", logs: logs, sub: sub}, nil
}

// WatchChannelOpened is a free log subscription operation binding the contract event 0xe1cfccf09e76f0982aa982ba0ab8d8bda5ced97d209e08e4577c2dcf302d3f81.
//
// Solidity: event ChannelOpened(bytes32 indexed taskId, bytes32 indexed channelId, address indexed payee, uint128 deposit)
func (_AgentVault *AgentVaultFilterer) WatchChannelOpened(opts *bind.WatchOpts, sink chan<- *AgentVaultChannelOpened, taskId [][32]byte, channelId [][32]byte, payee []common.Address) (event.Subscription, error) {

	var taskIdRule []interface{}
	for _, taskIdItem := range taskId {
		taskIdRule = append(taskIdRule, taskIdItem)
	}
	var channelIdRule []interface{}
	for _, channelIdItem := range channelId {
		channelIdRule = append(channelIdRule, channelIdItem)
	}
	var payeeRule []interface{}
	for _, payeeItem := range payee {
		payeeRule = append(payeeRule, payeeItem)
	}

	logs, sub, err := _AgentVault.contract.WatchLogs(opts, "ChannelOpened", taskIdRule, channelIdRule, payeeRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(AgentVaultChannelOpened)
				if err := _AgentVault.contract.UnpackLog(event, "ChannelOpened", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseChannelOpened is a log parse operation binding the contract event 0xe1cfccf09e76f0982aa982ba0ab8d8bda5ced97d209e08e4577c2dcf302d3f81.
//
// Solidity: event ChannelOpened(bytes32 indexed taskId, bytes32 indexed channelId, address indexed payee, uint128 deposit)
func (_AgentVault *AgentVaultFilterer) ParseChannelOpened(log types.Log) (*AgentVaultChannelOpened, error) {
	event := new(AgentVaultChannelOpened)
	if err := _AgentVault.contract.UnpackLog(event, "ChannelOpened", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// AgentVaultEIP712DomainChangedIterator is returned from FilterEIP712DomainChanged and is used to iterate over the raw logs and unpacked data for EIP712DomainChanged events raised by the AgentVault contract.
type AgentVaultEIP712DomainChangedIterator struct {
	Event *AgentVaultEIP712DomainChanged // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *AgentVaultEIP712DomainChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(AgentVaultEIP712DomainChanged)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(AgentVaultEIP712DomainChanged)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *AgentVaultEIP712DomainChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *AgentVaultEIP712DomainChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// AgentVaultEIP712DomainChanged represents a EIP712DomainChanged event raised by the AgentVault contract.
type AgentVaultEIP712DomainChanged struct {
	Raw types.Log // Blockchain specific contextual infos
}

// FilterEIP712DomainChanged is a free log retrieval operation binding the contract event 0x0a6387c9ea3628b88a633bb4f3b151770f70085117a15f9bf3787cda53f13d31.
//
// Solidity: event EIP712DomainChanged()
func (_AgentVault *AgentVaultFilterer) FilterEIP712DomainChanged(opts *bind.FilterOpts) (*AgentVaultEIP712DomainChangedIterator, error) {

	logs, sub, err := _AgentVault.contract.FilterLogs(opts, "EIP712DomainChanged")
	if err != nil {
		return nil, err
	}
	return &AgentVaultEIP712DomainChangedIterator{contract: _AgentVault.contract, event: "EIP712DomainChanged", logs: logs, sub: sub}, nil
}

// WatchEIP712DomainChanged is a free log subscription operation binding the contract event 0x0a6387c9ea3628b88a633bb4f3b151770f70085117a15f9bf3787cda53f13d31.
//
// Solidity: event EIP712DomainChanged()
func (_AgentVault *AgentVaultFilterer) WatchEIP712DomainChanged(opts *bind.WatchOpts, sink chan<- *AgentVaultEIP712DomainChanged) (event.Subscription, error) {

	logs, sub, err := _AgentVault.contract.WatchLogs(opts, "EIP712DomainChanged")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(AgentVaultEIP712DomainChanged)
				if err := _AgentVault.contract.UnpackLog(event, "EIP712DomainChanged", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseEIP712DomainChanged is a log parse operation binding the contract event 0x0a6387c9ea3628b88a633bb4f3b151770f70085117a15f9bf3787cda53f13d31.
//
// Solidity: event EIP712DomainChanged()
func (_AgentVault *AgentVaultFilterer) ParseEIP712DomainChanged(log types.Log) (*AgentVaultEIP712DomainChanged, error) {
	event := new(AgentVaultEIP712DomainChanged)
	if err := _AgentVault.contract.UnpackLog(event, "EIP712DomainChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// AgentVaultHotFundedIterator is returned from FilterHotFunded and is used to iterate over the raw logs and unpacked data for HotFunded events raised by the AgentVault contract.
type AgentVaultHotFundedIterator struct {
	Event *AgentVaultHotFunded // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *AgentVaultHotFundedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(AgentVaultHotFunded)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(AgentVaultHotFunded)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *AgentVaultHotFundedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *AgentVaultHotFundedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// AgentVaultHotFunded represents a HotFunded event raised by the AgentVault contract.
type AgentVaultHotFunded struct {
	TaskId [32]byte
	Amount *big.Int
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterHotFunded is a free log retrieval operation binding the contract event 0xa12f422b9638463a50c58dd8814148c0a70024308e77470c03decc6a3ceee7bd.
//
// Solidity: event HotFunded(bytes32 indexed taskId, uint128 amount)
func (_AgentVault *AgentVaultFilterer) FilterHotFunded(opts *bind.FilterOpts, taskId [][32]byte) (*AgentVaultHotFundedIterator, error) {

	var taskIdRule []interface{}
	for _, taskIdItem := range taskId {
		taskIdRule = append(taskIdRule, taskIdItem)
	}

	logs, sub, err := _AgentVault.contract.FilterLogs(opts, "HotFunded", taskIdRule)
	if err != nil {
		return nil, err
	}
	return &AgentVaultHotFundedIterator{contract: _AgentVault.contract, event: "HotFunded", logs: logs, sub: sub}, nil
}

// WatchHotFunded is a free log subscription operation binding the contract event 0xa12f422b9638463a50c58dd8814148c0a70024308e77470c03decc6a3ceee7bd.
//
// Solidity: event HotFunded(bytes32 indexed taskId, uint128 amount)
func (_AgentVault *AgentVaultFilterer) WatchHotFunded(opts *bind.WatchOpts, sink chan<- *AgentVaultHotFunded, taskId [][32]byte) (event.Subscription, error) {

	var taskIdRule []interface{}
	for _, taskIdItem := range taskId {
		taskIdRule = append(taskIdRule, taskIdItem)
	}

	logs, sub, err := _AgentVault.contract.WatchLogs(opts, "HotFunded", taskIdRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(AgentVaultHotFunded)
				if err := _AgentVault.contract.UnpackLog(event, "HotFunded", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseHotFunded is a log parse operation binding the contract event 0xa12f422b9638463a50c58dd8814148c0a70024308e77470c03decc6a3ceee7bd.
//
// Solidity: event HotFunded(bytes32 indexed taskId, uint128 amount)
func (_AgentVault *AgentVaultFilterer) ParseHotFunded(log types.Log) (*AgentVaultHotFunded, error) {
	event := new(AgentVaultHotFunded)
	if err := _AgentVault.contract.UnpackLog(event, "HotFunded", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// AgentVaultPausedIterator is returned from FilterPaused and is used to iterate over the raw logs and unpacked data for Paused events raised by the AgentVault contract.
type AgentVaultPausedIterator struct {
	Event *AgentVaultPaused // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *AgentVaultPausedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(AgentVaultPaused)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(AgentVaultPaused)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *AgentVaultPausedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *AgentVaultPausedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// AgentVaultPaused represents a Paused event raised by the AgentVault contract.
type AgentVaultPaused struct {
	Paused bool
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterPaused is a free log retrieval operation binding the contract event 0x0e2fb031ee032dc02d8011dc50b816eb450cf856abd8261680dac74f72165bd2.
//
// Solidity: event Paused(bool paused)
func (_AgentVault *AgentVaultFilterer) FilterPaused(opts *bind.FilterOpts) (*AgentVaultPausedIterator, error) {

	logs, sub, err := _AgentVault.contract.FilterLogs(opts, "Paused")
	if err != nil {
		return nil, err
	}
	return &AgentVaultPausedIterator{contract: _AgentVault.contract, event: "Paused", logs: logs, sub: sub}, nil
}

// WatchPaused is a free log subscription operation binding the contract event 0x0e2fb031ee032dc02d8011dc50b816eb450cf856abd8261680dac74f72165bd2.
//
// Solidity: event Paused(bool paused)
func (_AgentVault *AgentVaultFilterer) WatchPaused(opts *bind.WatchOpts, sink chan<- *AgentVaultPaused) (event.Subscription, error) {

	logs, sub, err := _AgentVault.contract.WatchLogs(opts, "Paused")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(AgentVaultPaused)
				if err := _AgentVault.contract.UnpackLog(event, "Paused", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParsePaused is a log parse operation binding the contract event 0x0e2fb031ee032dc02d8011dc50b816eb450cf856abd8261680dac74f72165bd2.
//
// Solidity: event Paused(bool paused)
func (_AgentVault *AgentVaultFilterer) ParsePaused(log types.Log) (*AgentVaultPaused, error) {
	event := new(AgentVaultPaused)
	if err := _AgentVault.contract.UnpackLog(event, "Paused", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// AgentVaultPayeeSetIterator is returned from FilterPayeeSet and is used to iterate over the raw logs and unpacked data for PayeeSet events raised by the AgentVault contract.
type AgentVaultPayeeSetIterator struct {
	Event *AgentVaultPayeeSet // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *AgentVaultPayeeSetIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(AgentVaultPayeeSet)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(AgentVaultPayeeSet)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *AgentVaultPayeeSetIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *AgentVaultPayeeSetIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// AgentVaultPayeeSet represents a PayeeSet event raised by the AgentVault contract.
type AgentVaultPayeeSet struct {
	Payee   common.Address
	Allowed bool
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterPayeeSet is a free log retrieval operation binding the contract event 0x09707ebc4c11e09364f7c02a674b4d924b270d7bdf9579bb9368536151555912.
//
// Solidity: event PayeeSet(address indexed payee, bool allowed)
func (_AgentVault *AgentVaultFilterer) FilterPayeeSet(opts *bind.FilterOpts, payee []common.Address) (*AgentVaultPayeeSetIterator, error) {

	var payeeRule []interface{}
	for _, payeeItem := range payee {
		payeeRule = append(payeeRule, payeeItem)
	}

	logs, sub, err := _AgentVault.contract.FilterLogs(opts, "PayeeSet", payeeRule)
	if err != nil {
		return nil, err
	}
	return &AgentVaultPayeeSetIterator{contract: _AgentVault.contract, event: "PayeeSet", logs: logs, sub: sub}, nil
}

// WatchPayeeSet is a free log subscription operation binding the contract event 0x09707ebc4c11e09364f7c02a674b4d924b270d7bdf9579bb9368536151555912.
//
// Solidity: event PayeeSet(address indexed payee, bool allowed)
func (_AgentVault *AgentVaultFilterer) WatchPayeeSet(opts *bind.WatchOpts, sink chan<- *AgentVaultPayeeSet, payee []common.Address) (event.Subscription, error) {

	var payeeRule []interface{}
	for _, payeeItem := range payee {
		payeeRule = append(payeeRule, payeeItem)
	}

	logs, sub, err := _AgentVault.contract.WatchLogs(opts, "PayeeSet", payeeRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(AgentVaultPayeeSet)
				if err := _AgentVault.contract.UnpackLog(event, "PayeeSet", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParsePayeeSet is a log parse operation binding the contract event 0x09707ebc4c11e09364f7c02a674b4d924b270d7bdf9579bb9368536151555912.
//
// Solidity: event PayeeSet(address indexed payee, bool allowed)
func (_AgentVault *AgentVaultFilterer) ParsePayeeSet(log types.Log) (*AgentVaultPayeeSet, error) {
	event := new(AgentVaultPayeeSet)
	if err := _AgentVault.contract.UnpackLog(event, "PayeeSet", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// AgentVaultRulesUpdatedIterator is returned from FilterRulesUpdated and is used to iterate over the raw logs and unpacked data for RulesUpdated events raised by the AgentVault contract.
type AgentVaultRulesUpdatedIterator struct {
	Event *AgentVaultRulesUpdated // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *AgentVaultRulesUpdatedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(AgentVaultRulesUpdated)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(AgentVaultRulesUpdated)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *AgentVaultRulesUpdatedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *AgentVaultRulesUpdatedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// AgentVaultRulesUpdated represents a RulesUpdated event raised by the AgentVault contract.
type AgentVaultRulesUpdated struct {
	Rules VaultTypesRules
	Raw   types.Log // Blockchain specific contextual infos
}

// FilterRulesUpdated is a free log retrieval operation binding the contract event 0x11ffa91a8c70485227bcab0dcef46dcf1a50a158f5b1df2b53bd79e7efcb1846.
//
// Solidity: event RulesUpdated((uint128,uint128,bool) rules)
func (_AgentVault *AgentVaultFilterer) FilterRulesUpdated(opts *bind.FilterOpts) (*AgentVaultRulesUpdatedIterator, error) {

	logs, sub, err := _AgentVault.contract.FilterLogs(opts, "RulesUpdated")
	if err != nil {
		return nil, err
	}
	return &AgentVaultRulesUpdatedIterator{contract: _AgentVault.contract, event: "RulesUpdated", logs: logs, sub: sub}, nil
}

// WatchRulesUpdated is a free log subscription operation binding the contract event 0x11ffa91a8c70485227bcab0dcef46dcf1a50a158f5b1df2b53bd79e7efcb1846.
//
// Solidity: event RulesUpdated((uint128,uint128,bool) rules)
func (_AgentVault *AgentVaultFilterer) WatchRulesUpdated(opts *bind.WatchOpts, sink chan<- *AgentVaultRulesUpdated) (event.Subscription, error) {

	logs, sub, err := _AgentVault.contract.WatchLogs(opts, "RulesUpdated")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(AgentVaultRulesUpdated)
				if err := _AgentVault.contract.UnpackLog(event, "RulesUpdated", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseRulesUpdated is a log parse operation binding the contract event 0x11ffa91a8c70485227bcab0dcef46dcf1a50a158f5b1df2b53bd79e7efcb1846.
//
// Solidity: event RulesUpdated((uint128,uint128,bool) rules)
func (_AgentVault *AgentVaultFilterer) ParseRulesUpdated(log types.Log) (*AgentVaultRulesUpdated, error) {
	event := new(AgentVaultRulesUpdated)
	if err := _AgentVault.contract.UnpackLog(event, "RulesUpdated", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// AgentVaultTaskClosedIterator is returned from FilterTaskClosed and is used to iterate over the raw logs and unpacked data for TaskClosed events raised by the AgentVault contract.
type AgentVaultTaskClosedIterator struct {
	Event *AgentVaultTaskClosed // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *AgentVaultTaskClosedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(AgentVaultTaskClosed)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(AgentVaultTaskClosed)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *AgentVaultTaskClosedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *AgentVaultTaskClosedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// AgentVaultTaskClosed represents a TaskClosed event raised by the AgentVault contract.
type AgentVaultTaskClosed struct {
	TaskId [32]byte
	Spent  *big.Int
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterTaskClosed is a free log retrieval operation binding the contract event 0x99f76967a77f1bd56d2bac3b2a2dbc50a0538586b8a9bee8b5f1a18d378778f5.
//
// Solidity: event TaskClosed(bytes32 indexed taskId, uint128 spent)
func (_AgentVault *AgentVaultFilterer) FilterTaskClosed(opts *bind.FilterOpts, taskId [][32]byte) (*AgentVaultTaskClosedIterator, error) {

	var taskIdRule []interface{}
	for _, taskIdItem := range taskId {
		taskIdRule = append(taskIdRule, taskIdItem)
	}

	logs, sub, err := _AgentVault.contract.FilterLogs(opts, "TaskClosed", taskIdRule)
	if err != nil {
		return nil, err
	}
	return &AgentVaultTaskClosedIterator{contract: _AgentVault.contract, event: "TaskClosed", logs: logs, sub: sub}, nil
}

// WatchTaskClosed is a free log subscription operation binding the contract event 0x99f76967a77f1bd56d2bac3b2a2dbc50a0538586b8a9bee8b5f1a18d378778f5.
//
// Solidity: event TaskClosed(bytes32 indexed taskId, uint128 spent)
func (_AgentVault *AgentVaultFilterer) WatchTaskClosed(opts *bind.WatchOpts, sink chan<- *AgentVaultTaskClosed, taskId [][32]byte) (event.Subscription, error) {

	var taskIdRule []interface{}
	for _, taskIdItem := range taskId {
		taskIdRule = append(taskIdRule, taskIdItem)
	}

	logs, sub, err := _AgentVault.contract.WatchLogs(opts, "TaskClosed", taskIdRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(AgentVaultTaskClosed)
				if err := _AgentVault.contract.UnpackLog(event, "TaskClosed", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseTaskClosed is a log parse operation binding the contract event 0x99f76967a77f1bd56d2bac3b2a2dbc50a0538586b8a9bee8b5f1a18d378778f5.
//
// Solidity: event TaskClosed(bytes32 indexed taskId, uint128 spent)
func (_AgentVault *AgentVaultFilterer) ParseTaskClosed(log types.Log) (*AgentVaultTaskClosed, error) {
	event := new(AgentVaultTaskClosed)
	if err := _AgentVault.contract.UnpackLog(event, "TaskClosed", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// AgentVaultTaskCreatedIterator is returned from FilterTaskCreated and is used to iterate over the raw logs and unpacked data for TaskCreated events raised by the AgentVault contract.
type AgentVaultTaskCreatedIterator struct {
	Event *AgentVaultTaskCreated // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *AgentVaultTaskCreatedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(AgentVaultTaskCreated)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(AgentVaultTaskCreated)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *AgentVaultTaskCreatedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *AgentVaultTaskCreatedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// AgentVaultTaskCreated represents a TaskCreated event raised by the AgentVault contract.
type AgentVaultTaskCreated struct {
	TaskId     [32]byte
	SessionKey common.Address
	Budget     *big.Int
	Expiry     uint64
	IntentHash [32]byte
	Raw        types.Log // Blockchain specific contextual infos
}

// FilterTaskCreated is a free log retrieval operation binding the contract event 0x0259612e774dfb3e003aa8e1742afc3e87660435f68250038349a11fd1406bee.
//
// Solidity: event TaskCreated(bytes32 indexed taskId, address indexed sessionKey, uint128 budget, uint64 expiry, bytes32 intentHash)
func (_AgentVault *AgentVaultFilterer) FilterTaskCreated(opts *bind.FilterOpts, taskId [][32]byte, sessionKey []common.Address) (*AgentVaultTaskCreatedIterator, error) {

	var taskIdRule []interface{}
	for _, taskIdItem := range taskId {
		taskIdRule = append(taskIdRule, taskIdItem)
	}
	var sessionKeyRule []interface{}
	for _, sessionKeyItem := range sessionKey {
		sessionKeyRule = append(sessionKeyRule, sessionKeyItem)
	}

	logs, sub, err := _AgentVault.contract.FilterLogs(opts, "TaskCreated", taskIdRule, sessionKeyRule)
	if err != nil {
		return nil, err
	}
	return &AgentVaultTaskCreatedIterator{contract: _AgentVault.contract, event: "TaskCreated", logs: logs, sub: sub}, nil
}

// WatchTaskCreated is a free log subscription operation binding the contract event 0x0259612e774dfb3e003aa8e1742afc3e87660435f68250038349a11fd1406bee.
//
// Solidity: event TaskCreated(bytes32 indexed taskId, address indexed sessionKey, uint128 budget, uint64 expiry, bytes32 intentHash)
func (_AgentVault *AgentVaultFilterer) WatchTaskCreated(opts *bind.WatchOpts, sink chan<- *AgentVaultTaskCreated, taskId [][32]byte, sessionKey []common.Address) (event.Subscription, error) {

	var taskIdRule []interface{}
	for _, taskIdItem := range taskId {
		taskIdRule = append(taskIdRule, taskIdItem)
	}
	var sessionKeyRule []interface{}
	for _, sessionKeyItem := range sessionKey {
		sessionKeyRule = append(sessionKeyRule, sessionKeyItem)
	}

	logs, sub, err := _AgentVault.contract.WatchLogs(opts, "TaskCreated", taskIdRule, sessionKeyRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(AgentVaultTaskCreated)
				if err := _AgentVault.contract.UnpackLog(event, "TaskCreated", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseTaskCreated is a log parse operation binding the contract event 0x0259612e774dfb3e003aa8e1742afc3e87660435f68250038349a11fd1406bee.
//
// Solidity: event TaskCreated(bytes32 indexed taskId, address indexed sessionKey, uint128 budget, uint64 expiry, bytes32 intentHash)
func (_AgentVault *AgentVaultFilterer) ParseTaskCreated(log types.Log) (*AgentVaultTaskCreated, error) {
	event := new(AgentVaultTaskCreated)
	if err := _AgentVault.contract.UnpackLog(event, "TaskCreated", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// AgentVaultTaskRevokedIterator is returned from FilterTaskRevoked and is used to iterate over the raw logs and unpacked data for TaskRevoked events raised by the AgentVault contract.
type AgentVaultTaskRevokedIterator struct {
	Event *AgentVaultTaskRevoked // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *AgentVaultTaskRevokedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(AgentVaultTaskRevoked)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(AgentVaultTaskRevoked)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *AgentVaultTaskRevokedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *AgentVaultTaskRevokedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// AgentVaultTaskRevoked represents a TaskRevoked event raised by the AgentVault contract.
type AgentVaultTaskRevoked struct {
	TaskId [32]byte
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterTaskRevoked is a free log retrieval operation binding the contract event 0x485634304263d8ac920421f93b4872250dbc9dad16c1571cf0d0f3bd1fa3394f.
//
// Solidity: event TaskRevoked(bytes32 indexed taskId)
func (_AgentVault *AgentVaultFilterer) FilterTaskRevoked(opts *bind.FilterOpts, taskId [][32]byte) (*AgentVaultTaskRevokedIterator, error) {

	var taskIdRule []interface{}
	for _, taskIdItem := range taskId {
		taskIdRule = append(taskIdRule, taskIdItem)
	}

	logs, sub, err := _AgentVault.contract.FilterLogs(opts, "TaskRevoked", taskIdRule)
	if err != nil {
		return nil, err
	}
	return &AgentVaultTaskRevokedIterator{contract: _AgentVault.contract, event: "TaskRevoked", logs: logs, sub: sub}, nil
}

// WatchTaskRevoked is a free log subscription operation binding the contract event 0x485634304263d8ac920421f93b4872250dbc9dad16c1571cf0d0f3bd1fa3394f.
//
// Solidity: event TaskRevoked(bytes32 indexed taskId)
func (_AgentVault *AgentVaultFilterer) WatchTaskRevoked(opts *bind.WatchOpts, sink chan<- *AgentVaultTaskRevoked, taskId [][32]byte) (event.Subscription, error) {

	var taskIdRule []interface{}
	for _, taskIdItem := range taskId {
		taskIdRule = append(taskIdRule, taskIdItem)
	}

	logs, sub, err := _AgentVault.contract.WatchLogs(opts, "TaskRevoked", taskIdRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(AgentVaultTaskRevoked)
				if err := _AgentVault.contract.UnpackLog(event, "TaskRevoked", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseTaskRevoked is a log parse operation binding the contract event 0x485634304263d8ac920421f93b4872250dbc9dad16c1571cf0d0f3bd1fa3394f.
//
// Solidity: event TaskRevoked(bytes32 indexed taskId)
func (_AgentVault *AgentVaultFilterer) ParseTaskRevoked(log types.Log) (*AgentVaultTaskRevoked, error) {
	event := new(AgentVaultTaskRevoked)
	if err := _AgentVault.contract.UnpackLog(event, "TaskRevoked", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// AgentVaultWithdrawnIterator is returned from FilterWithdrawn and is used to iterate over the raw logs and unpacked data for Withdrawn events raised by the AgentVault contract.
type AgentVaultWithdrawnIterator struct {
	Event *AgentVaultWithdrawn // Event containing the contract specifics and raw log

	contract *bind.BoundContract // Generic contract to use for unpacking event data
	event    string              // Event name to use for unpacking event data

	logs chan types.Log        // Log channel receiving the found contract events
	sub  ethereum.Subscription // Subscription for errors, completion and termination
	done bool                  // Whether the subscription completed delivering logs
	fail error                 // Occurred error to stop iteration
}

// Next advances the iterator to the subsequent event, returning whether there
// are any more events found. In case of a retrieval or parsing error, false is
// returned and Error() can be queried for the exact failure.
func (it *AgentVaultWithdrawnIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(AgentVaultWithdrawn)
			if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
				it.fail = err
				return false
			}
			it.Event.Raw = log
			return true

		default:
			return false
		}
	}
	// Iterator still in progress, wait for either a data or an error event
	select {
	case log := <-it.logs:
		it.Event = new(AgentVaultWithdrawn)
		if err := it.contract.UnpackLog(it.Event, it.event, log); err != nil {
			it.fail = err
			return false
		}
		it.Event.Raw = log
		return true

	case err := <-it.sub.Err():
		it.done = true
		it.fail = err
		return it.Next()
	}
}

// Error returns any retrieval or parsing error occurred during filtering.
func (it *AgentVaultWithdrawnIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *AgentVaultWithdrawnIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// AgentVaultWithdrawn represents a Withdrawn event raised by the AgentVault contract.
type AgentVaultWithdrawn struct {
	To     common.Address
	Amount *big.Int
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterWithdrawn is a free log retrieval operation binding the contract event 0xab48b3d59a240196dc5bdd7f7a638fca310f8194c7d350c3dd7765861311ddf8.
//
// Solidity: event Withdrawn(address indexed to, uint128 amount)
func (_AgentVault *AgentVaultFilterer) FilterWithdrawn(opts *bind.FilterOpts, to []common.Address) (*AgentVaultWithdrawnIterator, error) {

	var toRule []interface{}
	for _, toItem := range to {
		toRule = append(toRule, toItem)
	}

	logs, sub, err := _AgentVault.contract.FilterLogs(opts, "Withdrawn", toRule)
	if err != nil {
		return nil, err
	}
	return &AgentVaultWithdrawnIterator{contract: _AgentVault.contract, event: "Withdrawn", logs: logs, sub: sub}, nil
}

// WatchWithdrawn is a free log subscription operation binding the contract event 0xab48b3d59a240196dc5bdd7f7a638fca310f8194c7d350c3dd7765861311ddf8.
//
// Solidity: event Withdrawn(address indexed to, uint128 amount)
func (_AgentVault *AgentVaultFilterer) WatchWithdrawn(opts *bind.WatchOpts, sink chan<- *AgentVaultWithdrawn, to []common.Address) (event.Subscription, error) {

	var toRule []interface{}
	for _, toItem := range to {
		toRule = append(toRule, toItem)
	}

	logs, sub, err := _AgentVault.contract.WatchLogs(opts, "Withdrawn", toRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(AgentVaultWithdrawn)
				if err := _AgentVault.contract.UnpackLog(event, "Withdrawn", log); err != nil {
					// If the signature doesn't match, skip this log.
					if errors.Is(err, bind.ErrEventSignatureMismatch) {
						continue
					}
					return err
				}
				event.Raw = log

				select {
				case sink <- event:
				case err := <-sub.Err():
					return err
				case <-quit:
					return nil
				}
			case err := <-sub.Err():
				return err
			case <-quit:
				return nil
			}
		}
	}), nil
}

// ParseWithdrawn is a log parse operation binding the contract event 0xab48b3d59a240196dc5bdd7f7a638fca310f8194c7d350c3dd7765861311ddf8.
//
// Solidity: event Withdrawn(address indexed to, uint128 amount)
func (_AgentVault *AgentVaultFilterer) ParseWithdrawn(log types.Log) (*AgentVaultWithdrawn, error) {
	event := new(AgentVaultWithdrawn)
	if err := _AgentVault.contract.UnpackLog(event, "Withdrawn", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}
