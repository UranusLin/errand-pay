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

// EscrowOrder is an auto generated low-level Go binding around an user-defined struct.
type EscrowOrder struct {
	OrderId     [32]byte
	Buyer       common.Address
	Merchant    common.Address
	Amount      *big.Int
	FulfillBy   uint64
	FulfilledAt uint64
	Status      uint8
	ProofHash   [32]byte
}

// EscrowMetaData contains all meta data concerning the Escrow contract.
var EscrowMetaData = &bind.MetaData{
	ABI: "[{\"type\":\"constructor\",\"inputs\":[{\"name\":\"token_\",\"type\":\"address\",\"internalType\":\"contractIERC20\"},{\"name\":\"disputeWindow_\",\"type\":\"uint64\",\"internalType\":\"uint64\"},{\"name\":\"arbiter_\",\"type\":\"address\",\"internalType\":\"address\"}],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"arbiter\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"address\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"cancel\",\"inputs\":[{\"name\":\"orderKey\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"confirm\",\"inputs\":[{\"name\":\"orderKey\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"createOrder\",\"inputs\":[{\"name\":\"orderId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"merchant\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"amount\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"fulfillBy\",\"type\":\"uint64\",\"internalType\":\"uint64\"}],\"outputs\":[{\"name\":\"orderKey\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"dispute\",\"inputs\":[{\"name\":\"orderKey\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"disputeWindow\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"uint64\",\"internalType\":\"uint64\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"getOrder\",\"inputs\":[{\"name\":\"orderKey\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[{\"name\":\"\",\"type\":\"tuple\",\"internalType\":\"structEscrow.Order\",\"components\":[{\"name\":\"orderId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"buyer\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"merchant\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"amount\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"fulfillBy\",\"type\":\"uint64\",\"internalType\":\"uint64\"},{\"name\":\"fulfilledAt\",\"type\":\"uint64\",\"internalType\":\"uint64\"},{\"name\":\"status\",\"type\":\"uint8\",\"internalType\":\"enumEscrow.Status\"},{\"name\":\"proofHash\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}]}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"markFulfilled\",\"inputs\":[{\"name\":\"orderKey\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"proofHash\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"orderKeyOf\",\"inputs\":[{\"name\":\"buyer\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"orderId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"pure\"},{\"type\":\"function\",\"name\":\"refund\",\"inputs\":[{\"name\":\"orderKey\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"release\",\"inputs\":[{\"name\":\"orderKey\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"resolve\",\"inputs\":[{\"name\":\"orderKey\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"refundBuyer\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"token\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"contractIERC20\"}],\"stateMutability\":\"view\"},{\"type\":\"event\",\"name\":\"OrderCreated\",\"inputs\":[{\"name\":\"orderKey\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"buyer\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"merchant\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"orderId\",\"type\":\"bytes32\",\"indexed\":false,\"internalType\":\"bytes32\"},{\"name\":\"amount\",\"type\":\"uint128\",\"indexed\":false,\"internalType\":\"uint128\"},{\"name\":\"fulfillBy\",\"type\":\"uint64\",\"indexed\":false,\"internalType\":\"uint64\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"OrderDisputed\",\"inputs\":[{\"name\":\"orderKey\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"OrderFulfilled\",\"inputs\":[{\"name\":\"orderKey\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"proofHash\",\"type\":\"bytes32\",\"indexed\":false,\"internalType\":\"bytes32\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"OrderRefunded\",\"inputs\":[{\"name\":\"orderKey\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"OrderReleased\",\"inputs\":[{\"name\":\"orderKey\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"}],\"anonymous\":false},{\"type\":\"error\",\"name\":\"BadDeadline\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"BadStatus\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"DeadlineNotPassed\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"DeadlinePassed\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"DepositNotReceived\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"NotArbiter\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"NotBuyer\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"NotMerchant\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"OrderExists\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ReentrancyGuardReentrantCall\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"SafeERC20FailedOperation\",\"inputs\":[{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"WindowClosed\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"WindowOpen\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ZeroAddress\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ZeroAmount\",\"inputs\":[]}]",
	Bin: "0x60e060405234801561000f575f5ffd5b5060405161125c38038061125c83398101604081905261002e916100d2565b60015f556001600160a01b038316158061004f57506001600160a01b038116155b1561006d5760405163d92e233d60e01b815260040160405180910390fd5b816001600160401b03165f036100965760405163710e1ce560e01b815260040160405180910390fd5b6001600160a01b039283166080526001600160401b0390911660a0521660c052610127565b6001600160a01b03811681146100cf575f5ffd5b50565b5f5f5f606084860312156100e4575f5ffd5b83516100ef816100bb565b60208501519093506001600160401b038116811461010b575f5ffd5b604085015190925061011c816100bb565b809150509250925092565b60805160a05160c0516110d46101885f395f81816102330152610a0701525f818160d4015281816108010152610af901525f81816101f401528181610620015281816106a0015281816106fb01528181610d0f0152610d9301526110d45ff3fe608060405234801561000f575f5ffd5b50600436106100cb575f3560e01c8063797af62711610088578063add98c7011610063578063add98c70146101c9578063c4d252f5146101dc578063fc0c546a146101ef578063fe25e00a1461022e575f5ffd5b8063797af627146101905780638a747021146101a3578063a86f9d9e146101b6575f5ffd5b8063117f5f92146100cf578063337ffe20146101145780635778472a146101295780635c4907c21461014957806367d42a8b1461016a5780637249fbb61461017d575b5f5ffd5b6100f67f000000000000000000000000000000000000000000000000000000000000000081565b60405167ffffffffffffffff90911681526020015b60405180910390f35b610127610122366004610e6c565b610255565b005b61013c610137366004610e8c565b610375565b60405161010b9190610ed7565b61015c610157366004610f8e565b610478565b60405190815260200161010b565b610127610178366004610e8c565b61079f565b61012761018b366004610e8c565b610867565b61012761019e366004610e8c565b6108f6565b61015c6101b1366004610ff3565b610971565b6101276101c436600461101b565b6109ae565b6101276101d7366004610e8c565b610a72565b6101276101ea366004610e8c565b610b84565b6102167f000000000000000000000000000000000000000000000000000000000000000081565b6040516001600160a01b03909116815260200161010b565b6102167f000000000000000000000000000000000000000000000000000000000000000081565b5f82815260016020819052604090912090600482015460ff16600581111561027f5761027f610ea3565b1461029d57604051632e4baded60e11b815260040160405180910390fd5b60028101546001600160a01b031633146102ca57604051630ed9017d60e21b815260040160405180910390fd5b6003810154600160801b900467ffffffffffffffff164211156103005760405163387b2e5560e11b815260040160405180910390fd5b60048101805460ff1916600217905560038101805467ffffffffffffffff4216600160c01b026001600160c01b039091161790556005810182905560405182815283907fb7a2c671678ec2e7d3e101ae1c09937511268861f39f1c9404beb377707b24959060200160405180910390a2505050565b60408051610100810182525f80825260208201819052918101829052606081018290526080810182905260a0810182905260c0810182905260e08101919091525f8281526001602081815260409283902083516101008101855281548152928101546001600160a01b039081169284019290925260028101549091169282019290925260038201546001600160801b038116606083015267ffffffffffffffff600160801b820481166080840152600160c01b9091041660a0820152600482015490919060c083019060ff16600581111561045257610452610ea3565b600581111561046357610463610ea3565b81526020016005820154815250509050919050565b5f610481610c28565b826001600160801b03165f036104aa57604051631f2a200560e01b815260040160405180910390fd5b6001600160a01b0384166104d15760405163d92e233d60e01b815260040160405180910390fd5b428267ffffffffffffffff16116104fb5760405163710e1ce560e01b815260040160405180910390fd5b6105053386610971565b5f818152600160205260408120919250600482015460ff16600581111561052e5761052e610ea3565b1461054c57604051630e59146360e41b815260040160405180910390fd5b858155600180820180546001600160a01b0319908116339081179092556002840180546001600160a01b038a1692168217905560038401805467ffffffffffffffff8816600160801b81026001600160c01b03199092166001600160801b038b169081179290921790925560048601805460ff1916909517909455604080518b815260208101959095528401529184907ff35b5b6e483248fef6bcc69f70851a3f78057afb5e20023d3fc7a54fa06fb6099060600160405180910390a46040516370a0823160e01b81523060048201525f907f00000000000000000000000000000000000000000000000000000000000000006001600160a01b0316906370a0823190602401602060405180830381865afa15801561066d573d5f5f3e3d5ffd5b505050506040513d601f19601f82011682018060405250810190610691919061104d565b90506106d16001600160a01b037f00000000000000000000000000000000000000000000000000000000000000001633306001600160801b038916610c50565b6040516370a0823160e01b81523060048201526001600160801b0386169082906001600160a01b037f000000000000000000000000000000000000000000000000000000000000000016906370a0823190602401602060405180830381865afa158015610740573d5f5f3e3d5ffd5b505050506040513d601f19601f82011682018060405250810190610764919061104d565b61076e9190611078565b1461078c576040516303f8f1eb60e31b815260040160405180910390fd5b505061079760015f55565b949350505050565b6107a7610c28565b5f8181526001602052604090206002600482015460ff1660058111156107cf576107cf610ea3565b146107ed57604051632e4baded60e11b815260040160405180910390fd5b60038101546108309067ffffffffffffffff7f0000000000000000000000000000000000000000000000000000000000000000811691600160c01b90041661108b565b4210156108505760405163a4229fab60e01b815260040160405180910390fd5b61085a8282610cbd565b5061086460015f55565b50565b61086f610c28565b5f81815260016020819052604090912090600482015460ff16600581111561089957610899610ea3565b146108b757604051632e4baded60e11b815260040160405180910390fd5b6003810154600160801b900467ffffffffffffffff1642116108ec576040516302eb354360e41b815260040160405180910390fd5b61085a8282610d42565b6108fe610c28565b5f8181526001602052604090206002600482015460ff16600581111561092657610926610ea3565b1461094457604051632e4baded60e11b815260040160405180910390fd5b60018101546001600160a01b031633146108505760405163239700bf60e11b815260040160405180910390fd5b604080516001600160a01b03841660208201529081018290525f906060016040516020818303038152906040528051906020012090505b92915050565b6109b6610c28565b5f8281526001602052604090206003600482015460ff1660058111156109de576109de610ea3565b146109fc57604051632e4baded60e11b815260040160405180910390fd5b336001600160a01b037f00000000000000000000000000000000000000000000000000000000000000001614610a455760405163665b32d360e11b815260040160405180910390fd5b8115610a5a57610a558382610d42565b610a64565b610a648382610cbd565b50610a6e60015f55565b5050565b5f8181526001602052604090206002600482015460ff166005811115610a9a57610a9a610ea3565b14610ab857604051632e4baded60e11b815260040160405180910390fd5b60018101546001600160a01b03163314610ae55760405163239700bf60e11b815260040160405180910390fd5b6003810154610b289067ffffffffffffffff7f0000000000000000000000000000000000000000000000000000000000000000811691600160c01b90041661108b565b4210610b4757604051632f23cfcd60e01b815260040160405180910390fd5b60048101805460ff1916600317905560405182907fba31d1c6a62857a9606ab53b2fb2b582479c9fdc6cd4d984db83539045be2244905f90a25050565b610b8c610c28565b5f81815260016020819052604090912090600482015460ff166005811115610bb657610bb6610ea3565b14158015610bdd57506003600482015460ff166005811115610bda57610bda610ea3565b14155b15610bfb57604051632e4baded60e11b815260040160405180910390fd5b60028101546001600160a01b031633146108ec57604051630ed9017d60e21b815260040160405180910390fd5b60025f5403610c4a57604051633ee5aeb560e01b815260040160405180910390fd5b60025f55565b6040516001600160a01b038481166024830152838116604483015260648201839052610cb79186918216906323b872dd906084015b604051602081830303815290604052915060e01b6020820180516001600160e01b038381831617835250505050610dc6565b50505050565b6004818101805460ff1916909117905560405182907f3f47505b423d0d46877759f1d7b32656b9fefcead21b4be11dd375416c0ab7b7905f90a260028101546003820154610a6e916001600160a01b037f00000000000000000000000000000000000000000000000000000000000000008116929116906001600160801b0316610e36565b60048101805460ff1916600517905560405182907fa60671d8537ed193e567f86ddf28cf35dc67073b5ad80a2d41359cfa78db0a1e905f90a260018101546003820154610a6e916001600160a01b037f00000000000000000000000000000000000000000000000000000000000000008116929116906001600160801b0316610e36565b5f5f60205f8451602086015f885af180610de5576040513d5f823e3d81fd5b50505f513d91508115610dfc578060011415610e09565b6001600160a01b0384163b155b15610cb757604051635274afe760e01b81526001600160a01b038516600482015260240160405180910390fd5b6040516001600160a01b03838116602483015260448201839052610e6791859182169063a9059cbb90606401610c85565b505050565b5f5f60408385031215610e7d575f5ffd5b50508035926020909101359150565b5f60208284031215610e9c575f5ffd5b5035919050565b634e487b7160e01b5f52602160045260245ffd5b60068110610ed357634e487b7160e01b5f52602160045260245ffd5b9052565b5f610100820190508251825260018060a01b03602084015116602083015260018060a01b0360408401511660408301526001600160801b0360608401511660608301526080830151610f35608084018267ffffffffffffffff169052565b5060a0830151610f5160a084018267ffffffffffffffff169052565b5060c0830151610f6460c0840182610eb7565b5060e092830151919092015290565b80356001600160a01b0381168114610f89575f5ffd5b919050565b5f5f5f5f60808587031215610fa1575f5ffd5b84359350610fb160208601610f73565b925060408501356001600160801b0381168114610fcc575f5ffd5b9150606085013567ffffffffffffffff81168114610fe8575f5ffd5b939692955090935050565b5f5f60408385031215611004575f5ffd5b61100d83610f73565b946020939093013593505050565b5f5f6040838503121561102c575f5ffd5b8235915060208301358015158114611042575f5ffd5b809150509250929050565b5f6020828403121561105d575f5ffd5b5051919050565b634e487b7160e01b5f52601160045260245ffd5b818103818111156109a8576109a8611064565b808201808211156109a8576109a861106456fea264697066735822122017153cb5c547e36a94e5296611880fd2ed8266d84876ddb10210f27e824fdecc64736f6c634300081c0033",
}

// EscrowABI is the input ABI used to generate the binding from.
// Deprecated: Use EscrowMetaData.ABI instead.
var EscrowABI = EscrowMetaData.ABI

// EscrowBin is the compiled bytecode used for deploying new contracts.
// Deprecated: Use EscrowMetaData.Bin instead.
var EscrowBin = EscrowMetaData.Bin

// DeployEscrow deploys a new Ethereum contract, binding an instance of Escrow to it.
func DeployEscrow(auth *bind.TransactOpts, backend bind.ContractBackend, token_ common.Address, disputeWindow_ uint64, arbiter_ common.Address) (common.Address, *types.Transaction, *Escrow, error) {
	parsed, err := EscrowMetaData.GetAbi()
	if err != nil {
		return common.Address{}, nil, nil, err
	}
	if parsed == nil {
		return common.Address{}, nil, nil, errors.New("GetABI returned nil")
	}

	address, tx, contract, err := bind.DeployContract(auth, *parsed, common.FromHex(EscrowBin), backend, token_, disputeWindow_, arbiter_)
	if err != nil {
		return common.Address{}, nil, nil, err
	}
	return address, tx, &Escrow{EscrowCaller: EscrowCaller{contract: contract}, EscrowTransactor: EscrowTransactor{contract: contract}, EscrowFilterer: EscrowFilterer{contract: contract}}, nil
}

// Escrow is an auto generated Go binding around an Ethereum contract.
type Escrow struct {
	EscrowCaller     // Read-only binding to the contract
	EscrowTransactor // Write-only binding to the contract
	EscrowFilterer   // Log filterer for contract events
}

// EscrowCaller is an auto generated read-only Go binding around an Ethereum contract.
type EscrowCaller struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// EscrowTransactor is an auto generated write-only Go binding around an Ethereum contract.
type EscrowTransactor struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// EscrowFilterer is an auto generated log filtering Go binding around an Ethereum contract events.
type EscrowFilterer struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// EscrowSession is an auto generated Go binding around an Ethereum contract,
// with pre-set call and transact options.
type EscrowSession struct {
	Contract     *Escrow           // Generic contract binding to set the session for
	CallOpts     bind.CallOpts     // Call options to use throughout this session
	TransactOpts bind.TransactOpts // Transaction auth options to use throughout this session
}

// EscrowCallerSession is an auto generated read-only Go binding around an Ethereum contract,
// with pre-set call options.
type EscrowCallerSession struct {
	Contract *EscrowCaller // Generic contract caller binding to set the session for
	CallOpts bind.CallOpts // Call options to use throughout this session
}

// EscrowTransactorSession is an auto generated write-only Go binding around an Ethereum contract,
// with pre-set transact options.
type EscrowTransactorSession struct {
	Contract     *EscrowTransactor // Generic contract transactor binding to set the session for
	TransactOpts bind.TransactOpts // Transaction auth options to use throughout this session
}

// EscrowRaw is an auto generated low-level Go binding around an Ethereum contract.
type EscrowRaw struct {
	Contract *Escrow // Generic contract binding to access the raw methods on
}

// EscrowCallerRaw is an auto generated low-level read-only Go binding around an Ethereum contract.
type EscrowCallerRaw struct {
	Contract *EscrowCaller // Generic read-only contract binding to access the raw methods on
}

// EscrowTransactorRaw is an auto generated low-level write-only Go binding around an Ethereum contract.
type EscrowTransactorRaw struct {
	Contract *EscrowTransactor // Generic write-only contract binding to access the raw methods on
}

// NewEscrow creates a new instance of Escrow, bound to a specific deployed contract.
func NewEscrow(address common.Address, backend bind.ContractBackend) (*Escrow, error) {
	contract, err := bindEscrow(address, backend, backend, backend)
	if err != nil {
		return nil, err
	}
	return &Escrow{EscrowCaller: EscrowCaller{contract: contract}, EscrowTransactor: EscrowTransactor{contract: contract}, EscrowFilterer: EscrowFilterer{contract: contract}}, nil
}

// NewEscrowCaller creates a new read-only instance of Escrow, bound to a specific deployed contract.
func NewEscrowCaller(address common.Address, caller bind.ContractCaller) (*EscrowCaller, error) {
	contract, err := bindEscrow(address, caller, nil, nil)
	if err != nil {
		return nil, err
	}
	return &EscrowCaller{contract: contract}, nil
}

// NewEscrowTransactor creates a new write-only instance of Escrow, bound to a specific deployed contract.
func NewEscrowTransactor(address common.Address, transactor bind.ContractTransactor) (*EscrowTransactor, error) {
	contract, err := bindEscrow(address, nil, transactor, nil)
	if err != nil {
		return nil, err
	}
	return &EscrowTransactor{contract: contract}, nil
}

// NewEscrowFilterer creates a new log filterer instance of Escrow, bound to a specific deployed contract.
func NewEscrowFilterer(address common.Address, filterer bind.ContractFilterer) (*EscrowFilterer, error) {
	contract, err := bindEscrow(address, nil, nil, filterer)
	if err != nil {
		return nil, err
	}
	return &EscrowFilterer{contract: contract}, nil
}

// bindEscrow binds a generic wrapper to an already deployed contract.
func bindEscrow(address common.Address, caller bind.ContractCaller, transactor bind.ContractTransactor, filterer bind.ContractFilterer) (*bind.BoundContract, error) {
	parsed, err := EscrowMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	return bind.NewBoundContract(address, *parsed, caller, transactor, filterer), nil
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Escrow *EscrowRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Escrow.Contract.EscrowCaller.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Escrow *EscrowRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Escrow.Contract.EscrowTransactor.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Escrow *EscrowRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Escrow.Contract.EscrowTransactor.contract.Transact(opts, method, params...)
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_Escrow *EscrowCallerRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _Escrow.Contract.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_Escrow *EscrowTransactorRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _Escrow.Contract.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_Escrow *EscrowTransactorRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _Escrow.Contract.contract.Transact(opts, method, params...)
}

// Arbiter is a free data retrieval call binding the contract method 0xfe25e00a.
//
// Solidity: function arbiter() view returns(address)
func (_Escrow *EscrowCaller) Arbiter(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Escrow.contract.Call(opts, &out, "arbiter")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Arbiter is a free data retrieval call binding the contract method 0xfe25e00a.
//
// Solidity: function arbiter() view returns(address)
func (_Escrow *EscrowSession) Arbiter() (common.Address, error) {
	return _Escrow.Contract.Arbiter(&_Escrow.CallOpts)
}

// Arbiter is a free data retrieval call binding the contract method 0xfe25e00a.
//
// Solidity: function arbiter() view returns(address)
func (_Escrow *EscrowCallerSession) Arbiter() (common.Address, error) {
	return _Escrow.Contract.Arbiter(&_Escrow.CallOpts)
}

// DisputeWindow is a free data retrieval call binding the contract method 0x117f5f92.
//
// Solidity: function disputeWindow() view returns(uint64)
func (_Escrow *EscrowCaller) DisputeWindow(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _Escrow.contract.Call(opts, &out, "disputeWindow")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// DisputeWindow is a free data retrieval call binding the contract method 0x117f5f92.
//
// Solidity: function disputeWindow() view returns(uint64)
func (_Escrow *EscrowSession) DisputeWindow() (uint64, error) {
	return _Escrow.Contract.DisputeWindow(&_Escrow.CallOpts)
}

// DisputeWindow is a free data retrieval call binding the contract method 0x117f5f92.
//
// Solidity: function disputeWindow() view returns(uint64)
func (_Escrow *EscrowCallerSession) DisputeWindow() (uint64, error) {
	return _Escrow.Contract.DisputeWindow(&_Escrow.CallOpts)
}

// GetOrder is a free data retrieval call binding the contract method 0x5778472a.
//
// Solidity: function getOrder(bytes32 orderKey) view returns((bytes32,address,address,uint128,uint64,uint64,uint8,bytes32))
func (_Escrow *EscrowCaller) GetOrder(opts *bind.CallOpts, orderKey [32]byte) (EscrowOrder, error) {
	var out []interface{}
	err := _Escrow.contract.Call(opts, &out, "getOrder", orderKey)

	if err != nil {
		return *new(EscrowOrder), err
	}

	out0 := *abi.ConvertType(out[0], new(EscrowOrder)).(*EscrowOrder)

	return out0, err

}

// GetOrder is a free data retrieval call binding the contract method 0x5778472a.
//
// Solidity: function getOrder(bytes32 orderKey) view returns((bytes32,address,address,uint128,uint64,uint64,uint8,bytes32))
func (_Escrow *EscrowSession) GetOrder(orderKey [32]byte) (EscrowOrder, error) {
	return _Escrow.Contract.GetOrder(&_Escrow.CallOpts, orderKey)
}

// GetOrder is a free data retrieval call binding the contract method 0x5778472a.
//
// Solidity: function getOrder(bytes32 orderKey) view returns((bytes32,address,address,uint128,uint64,uint64,uint8,bytes32))
func (_Escrow *EscrowCallerSession) GetOrder(orderKey [32]byte) (EscrowOrder, error) {
	return _Escrow.Contract.GetOrder(&_Escrow.CallOpts, orderKey)
}

// OrderKeyOf is a free data retrieval call binding the contract method 0x8a747021.
//
// Solidity: function orderKeyOf(address buyer, bytes32 orderId) pure returns(bytes32)
func (_Escrow *EscrowCaller) OrderKeyOf(opts *bind.CallOpts, buyer common.Address, orderId [32]byte) ([32]byte, error) {
	var out []interface{}
	err := _Escrow.contract.Call(opts, &out, "orderKeyOf", buyer, orderId)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// OrderKeyOf is a free data retrieval call binding the contract method 0x8a747021.
//
// Solidity: function orderKeyOf(address buyer, bytes32 orderId) pure returns(bytes32)
func (_Escrow *EscrowSession) OrderKeyOf(buyer common.Address, orderId [32]byte) ([32]byte, error) {
	return _Escrow.Contract.OrderKeyOf(&_Escrow.CallOpts, buyer, orderId)
}

// OrderKeyOf is a free data retrieval call binding the contract method 0x8a747021.
//
// Solidity: function orderKeyOf(address buyer, bytes32 orderId) pure returns(bytes32)
func (_Escrow *EscrowCallerSession) OrderKeyOf(buyer common.Address, orderId [32]byte) ([32]byte, error) {
	return _Escrow.Contract.OrderKeyOf(&_Escrow.CallOpts, buyer, orderId)
}

// Token is a free data retrieval call binding the contract method 0xfc0c546a.
//
// Solidity: function token() view returns(address)
func (_Escrow *EscrowCaller) Token(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _Escrow.contract.Call(opts, &out, "token")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Token is a free data retrieval call binding the contract method 0xfc0c546a.
//
// Solidity: function token() view returns(address)
func (_Escrow *EscrowSession) Token() (common.Address, error) {
	return _Escrow.Contract.Token(&_Escrow.CallOpts)
}

// Token is a free data retrieval call binding the contract method 0xfc0c546a.
//
// Solidity: function token() view returns(address)
func (_Escrow *EscrowCallerSession) Token() (common.Address, error) {
	return _Escrow.Contract.Token(&_Escrow.CallOpts)
}

// Cancel is a paid mutator transaction binding the contract method 0xc4d252f5.
//
// Solidity: function cancel(bytes32 orderKey) returns()
func (_Escrow *EscrowTransactor) Cancel(opts *bind.TransactOpts, orderKey [32]byte) (*types.Transaction, error) {
	return _Escrow.contract.Transact(opts, "cancel", orderKey)
}

// Cancel is a paid mutator transaction binding the contract method 0xc4d252f5.
//
// Solidity: function cancel(bytes32 orderKey) returns()
func (_Escrow *EscrowSession) Cancel(orderKey [32]byte) (*types.Transaction, error) {
	return _Escrow.Contract.Cancel(&_Escrow.TransactOpts, orderKey)
}

// Cancel is a paid mutator transaction binding the contract method 0xc4d252f5.
//
// Solidity: function cancel(bytes32 orderKey) returns()
func (_Escrow *EscrowTransactorSession) Cancel(orderKey [32]byte) (*types.Transaction, error) {
	return _Escrow.Contract.Cancel(&_Escrow.TransactOpts, orderKey)
}

// Confirm is a paid mutator transaction binding the contract method 0x797af627.
//
// Solidity: function confirm(bytes32 orderKey) returns()
func (_Escrow *EscrowTransactor) Confirm(opts *bind.TransactOpts, orderKey [32]byte) (*types.Transaction, error) {
	return _Escrow.contract.Transact(opts, "confirm", orderKey)
}

// Confirm is a paid mutator transaction binding the contract method 0x797af627.
//
// Solidity: function confirm(bytes32 orderKey) returns()
func (_Escrow *EscrowSession) Confirm(orderKey [32]byte) (*types.Transaction, error) {
	return _Escrow.Contract.Confirm(&_Escrow.TransactOpts, orderKey)
}

// Confirm is a paid mutator transaction binding the contract method 0x797af627.
//
// Solidity: function confirm(bytes32 orderKey) returns()
func (_Escrow *EscrowTransactorSession) Confirm(orderKey [32]byte) (*types.Transaction, error) {
	return _Escrow.Contract.Confirm(&_Escrow.TransactOpts, orderKey)
}

// CreateOrder is a paid mutator transaction binding the contract method 0x5c4907c2.
//
// Solidity: function createOrder(bytes32 orderId, address merchant, uint128 amount, uint64 fulfillBy) returns(bytes32 orderKey)
func (_Escrow *EscrowTransactor) CreateOrder(opts *bind.TransactOpts, orderId [32]byte, merchant common.Address, amount *big.Int, fulfillBy uint64) (*types.Transaction, error) {
	return _Escrow.contract.Transact(opts, "createOrder", orderId, merchant, amount, fulfillBy)
}

// CreateOrder is a paid mutator transaction binding the contract method 0x5c4907c2.
//
// Solidity: function createOrder(bytes32 orderId, address merchant, uint128 amount, uint64 fulfillBy) returns(bytes32 orderKey)
func (_Escrow *EscrowSession) CreateOrder(orderId [32]byte, merchant common.Address, amount *big.Int, fulfillBy uint64) (*types.Transaction, error) {
	return _Escrow.Contract.CreateOrder(&_Escrow.TransactOpts, orderId, merchant, amount, fulfillBy)
}

// CreateOrder is a paid mutator transaction binding the contract method 0x5c4907c2.
//
// Solidity: function createOrder(bytes32 orderId, address merchant, uint128 amount, uint64 fulfillBy) returns(bytes32 orderKey)
func (_Escrow *EscrowTransactorSession) CreateOrder(orderId [32]byte, merchant common.Address, amount *big.Int, fulfillBy uint64) (*types.Transaction, error) {
	return _Escrow.Contract.CreateOrder(&_Escrow.TransactOpts, orderId, merchant, amount, fulfillBy)
}

// Dispute is a paid mutator transaction binding the contract method 0xadd98c70.
//
// Solidity: function dispute(bytes32 orderKey) returns()
func (_Escrow *EscrowTransactor) Dispute(opts *bind.TransactOpts, orderKey [32]byte) (*types.Transaction, error) {
	return _Escrow.contract.Transact(opts, "dispute", orderKey)
}

// Dispute is a paid mutator transaction binding the contract method 0xadd98c70.
//
// Solidity: function dispute(bytes32 orderKey) returns()
func (_Escrow *EscrowSession) Dispute(orderKey [32]byte) (*types.Transaction, error) {
	return _Escrow.Contract.Dispute(&_Escrow.TransactOpts, orderKey)
}

// Dispute is a paid mutator transaction binding the contract method 0xadd98c70.
//
// Solidity: function dispute(bytes32 orderKey) returns()
func (_Escrow *EscrowTransactorSession) Dispute(orderKey [32]byte) (*types.Transaction, error) {
	return _Escrow.Contract.Dispute(&_Escrow.TransactOpts, orderKey)
}

// MarkFulfilled is a paid mutator transaction binding the contract method 0x337ffe20.
//
// Solidity: function markFulfilled(bytes32 orderKey, bytes32 proofHash) returns()
func (_Escrow *EscrowTransactor) MarkFulfilled(opts *bind.TransactOpts, orderKey [32]byte, proofHash [32]byte) (*types.Transaction, error) {
	return _Escrow.contract.Transact(opts, "markFulfilled", orderKey, proofHash)
}

// MarkFulfilled is a paid mutator transaction binding the contract method 0x337ffe20.
//
// Solidity: function markFulfilled(bytes32 orderKey, bytes32 proofHash) returns()
func (_Escrow *EscrowSession) MarkFulfilled(orderKey [32]byte, proofHash [32]byte) (*types.Transaction, error) {
	return _Escrow.Contract.MarkFulfilled(&_Escrow.TransactOpts, orderKey, proofHash)
}

// MarkFulfilled is a paid mutator transaction binding the contract method 0x337ffe20.
//
// Solidity: function markFulfilled(bytes32 orderKey, bytes32 proofHash) returns()
func (_Escrow *EscrowTransactorSession) MarkFulfilled(orderKey [32]byte, proofHash [32]byte) (*types.Transaction, error) {
	return _Escrow.Contract.MarkFulfilled(&_Escrow.TransactOpts, orderKey, proofHash)
}

// Refund is a paid mutator transaction binding the contract method 0x7249fbb6.
//
// Solidity: function refund(bytes32 orderKey) returns()
func (_Escrow *EscrowTransactor) Refund(opts *bind.TransactOpts, orderKey [32]byte) (*types.Transaction, error) {
	return _Escrow.contract.Transact(opts, "refund", orderKey)
}

// Refund is a paid mutator transaction binding the contract method 0x7249fbb6.
//
// Solidity: function refund(bytes32 orderKey) returns()
func (_Escrow *EscrowSession) Refund(orderKey [32]byte) (*types.Transaction, error) {
	return _Escrow.Contract.Refund(&_Escrow.TransactOpts, orderKey)
}

// Refund is a paid mutator transaction binding the contract method 0x7249fbb6.
//
// Solidity: function refund(bytes32 orderKey) returns()
func (_Escrow *EscrowTransactorSession) Refund(orderKey [32]byte) (*types.Transaction, error) {
	return _Escrow.Contract.Refund(&_Escrow.TransactOpts, orderKey)
}

// Release is a paid mutator transaction binding the contract method 0x67d42a8b.
//
// Solidity: function release(bytes32 orderKey) returns()
func (_Escrow *EscrowTransactor) Release(opts *bind.TransactOpts, orderKey [32]byte) (*types.Transaction, error) {
	return _Escrow.contract.Transact(opts, "release", orderKey)
}

// Release is a paid mutator transaction binding the contract method 0x67d42a8b.
//
// Solidity: function release(bytes32 orderKey) returns()
func (_Escrow *EscrowSession) Release(orderKey [32]byte) (*types.Transaction, error) {
	return _Escrow.Contract.Release(&_Escrow.TransactOpts, orderKey)
}

// Release is a paid mutator transaction binding the contract method 0x67d42a8b.
//
// Solidity: function release(bytes32 orderKey) returns()
func (_Escrow *EscrowTransactorSession) Release(orderKey [32]byte) (*types.Transaction, error) {
	return _Escrow.Contract.Release(&_Escrow.TransactOpts, orderKey)
}

// Resolve is a paid mutator transaction binding the contract method 0xa86f9d9e.
//
// Solidity: function resolve(bytes32 orderKey, bool refundBuyer) returns()
func (_Escrow *EscrowTransactor) Resolve(opts *bind.TransactOpts, orderKey [32]byte, refundBuyer bool) (*types.Transaction, error) {
	return _Escrow.contract.Transact(opts, "resolve", orderKey, refundBuyer)
}

// Resolve is a paid mutator transaction binding the contract method 0xa86f9d9e.
//
// Solidity: function resolve(bytes32 orderKey, bool refundBuyer) returns()
func (_Escrow *EscrowSession) Resolve(orderKey [32]byte, refundBuyer bool) (*types.Transaction, error) {
	return _Escrow.Contract.Resolve(&_Escrow.TransactOpts, orderKey, refundBuyer)
}

// Resolve is a paid mutator transaction binding the contract method 0xa86f9d9e.
//
// Solidity: function resolve(bytes32 orderKey, bool refundBuyer) returns()
func (_Escrow *EscrowTransactorSession) Resolve(orderKey [32]byte, refundBuyer bool) (*types.Transaction, error) {
	return _Escrow.Contract.Resolve(&_Escrow.TransactOpts, orderKey, refundBuyer)
}

// EscrowOrderCreatedIterator is returned from FilterOrderCreated and is used to iterate over the raw logs and unpacked data for OrderCreated events raised by the Escrow contract.
type EscrowOrderCreatedIterator struct {
	Event *EscrowOrderCreated // Event containing the contract specifics and raw log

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
func (it *EscrowOrderCreatedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(EscrowOrderCreated)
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
		it.Event = new(EscrowOrderCreated)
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
func (it *EscrowOrderCreatedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *EscrowOrderCreatedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// EscrowOrderCreated represents a OrderCreated event raised by the Escrow contract.
type EscrowOrderCreated struct {
	OrderKey  [32]byte
	Buyer     common.Address
	Merchant  common.Address
	OrderId   [32]byte
	Amount    *big.Int
	FulfillBy uint64
	Raw       types.Log // Blockchain specific contextual infos
}

// FilterOrderCreated is a free log retrieval operation binding the contract event 0xf35b5b6e483248fef6bcc69f70851a3f78057afb5e20023d3fc7a54fa06fb609.
//
// Solidity: event OrderCreated(bytes32 indexed orderKey, address indexed buyer, address indexed merchant, bytes32 orderId, uint128 amount, uint64 fulfillBy)
func (_Escrow *EscrowFilterer) FilterOrderCreated(opts *bind.FilterOpts, orderKey [][32]byte, buyer []common.Address, merchant []common.Address) (*EscrowOrderCreatedIterator, error) {

	var orderKeyRule []interface{}
	for _, orderKeyItem := range orderKey {
		orderKeyRule = append(orderKeyRule, orderKeyItem)
	}
	var buyerRule []interface{}
	for _, buyerItem := range buyer {
		buyerRule = append(buyerRule, buyerItem)
	}
	var merchantRule []interface{}
	for _, merchantItem := range merchant {
		merchantRule = append(merchantRule, merchantItem)
	}

	logs, sub, err := _Escrow.contract.FilterLogs(opts, "OrderCreated", orderKeyRule, buyerRule, merchantRule)
	if err != nil {
		return nil, err
	}
	return &EscrowOrderCreatedIterator{contract: _Escrow.contract, event: "OrderCreated", logs: logs, sub: sub}, nil
}

// WatchOrderCreated is a free log subscription operation binding the contract event 0xf35b5b6e483248fef6bcc69f70851a3f78057afb5e20023d3fc7a54fa06fb609.
//
// Solidity: event OrderCreated(bytes32 indexed orderKey, address indexed buyer, address indexed merchant, bytes32 orderId, uint128 amount, uint64 fulfillBy)
func (_Escrow *EscrowFilterer) WatchOrderCreated(opts *bind.WatchOpts, sink chan<- *EscrowOrderCreated, orderKey [][32]byte, buyer []common.Address, merchant []common.Address) (event.Subscription, error) {

	var orderKeyRule []interface{}
	for _, orderKeyItem := range orderKey {
		orderKeyRule = append(orderKeyRule, orderKeyItem)
	}
	var buyerRule []interface{}
	for _, buyerItem := range buyer {
		buyerRule = append(buyerRule, buyerItem)
	}
	var merchantRule []interface{}
	for _, merchantItem := range merchant {
		merchantRule = append(merchantRule, merchantItem)
	}

	logs, sub, err := _Escrow.contract.WatchLogs(opts, "OrderCreated", orderKeyRule, buyerRule, merchantRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(EscrowOrderCreated)
				if err := _Escrow.contract.UnpackLog(event, "OrderCreated", log); err != nil {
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

// ParseOrderCreated is a log parse operation binding the contract event 0xf35b5b6e483248fef6bcc69f70851a3f78057afb5e20023d3fc7a54fa06fb609.
//
// Solidity: event OrderCreated(bytes32 indexed orderKey, address indexed buyer, address indexed merchant, bytes32 orderId, uint128 amount, uint64 fulfillBy)
func (_Escrow *EscrowFilterer) ParseOrderCreated(log types.Log) (*EscrowOrderCreated, error) {
	event := new(EscrowOrderCreated)
	if err := _Escrow.contract.UnpackLog(event, "OrderCreated", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// EscrowOrderDisputedIterator is returned from FilterOrderDisputed and is used to iterate over the raw logs and unpacked data for OrderDisputed events raised by the Escrow contract.
type EscrowOrderDisputedIterator struct {
	Event *EscrowOrderDisputed // Event containing the contract specifics and raw log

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
func (it *EscrowOrderDisputedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(EscrowOrderDisputed)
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
		it.Event = new(EscrowOrderDisputed)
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
func (it *EscrowOrderDisputedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *EscrowOrderDisputedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// EscrowOrderDisputed represents a OrderDisputed event raised by the Escrow contract.
type EscrowOrderDisputed struct {
	OrderKey [32]byte
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterOrderDisputed is a free log retrieval operation binding the contract event 0xba31d1c6a62857a9606ab53b2fb2b582479c9fdc6cd4d984db83539045be2244.
//
// Solidity: event OrderDisputed(bytes32 indexed orderKey)
func (_Escrow *EscrowFilterer) FilterOrderDisputed(opts *bind.FilterOpts, orderKey [][32]byte) (*EscrowOrderDisputedIterator, error) {

	var orderKeyRule []interface{}
	for _, orderKeyItem := range orderKey {
		orderKeyRule = append(orderKeyRule, orderKeyItem)
	}

	logs, sub, err := _Escrow.contract.FilterLogs(opts, "OrderDisputed", orderKeyRule)
	if err != nil {
		return nil, err
	}
	return &EscrowOrderDisputedIterator{contract: _Escrow.contract, event: "OrderDisputed", logs: logs, sub: sub}, nil
}

// WatchOrderDisputed is a free log subscription operation binding the contract event 0xba31d1c6a62857a9606ab53b2fb2b582479c9fdc6cd4d984db83539045be2244.
//
// Solidity: event OrderDisputed(bytes32 indexed orderKey)
func (_Escrow *EscrowFilterer) WatchOrderDisputed(opts *bind.WatchOpts, sink chan<- *EscrowOrderDisputed, orderKey [][32]byte) (event.Subscription, error) {

	var orderKeyRule []interface{}
	for _, orderKeyItem := range orderKey {
		orderKeyRule = append(orderKeyRule, orderKeyItem)
	}

	logs, sub, err := _Escrow.contract.WatchLogs(opts, "OrderDisputed", orderKeyRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(EscrowOrderDisputed)
				if err := _Escrow.contract.UnpackLog(event, "OrderDisputed", log); err != nil {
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

// ParseOrderDisputed is a log parse operation binding the contract event 0xba31d1c6a62857a9606ab53b2fb2b582479c9fdc6cd4d984db83539045be2244.
//
// Solidity: event OrderDisputed(bytes32 indexed orderKey)
func (_Escrow *EscrowFilterer) ParseOrderDisputed(log types.Log) (*EscrowOrderDisputed, error) {
	event := new(EscrowOrderDisputed)
	if err := _Escrow.contract.UnpackLog(event, "OrderDisputed", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// EscrowOrderFulfilledIterator is returned from FilterOrderFulfilled and is used to iterate over the raw logs and unpacked data for OrderFulfilled events raised by the Escrow contract.
type EscrowOrderFulfilledIterator struct {
	Event *EscrowOrderFulfilled // Event containing the contract specifics and raw log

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
func (it *EscrowOrderFulfilledIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(EscrowOrderFulfilled)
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
		it.Event = new(EscrowOrderFulfilled)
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
func (it *EscrowOrderFulfilledIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *EscrowOrderFulfilledIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// EscrowOrderFulfilled represents a OrderFulfilled event raised by the Escrow contract.
type EscrowOrderFulfilled struct {
	OrderKey  [32]byte
	ProofHash [32]byte
	Raw       types.Log // Blockchain specific contextual infos
}

// FilterOrderFulfilled is a free log retrieval operation binding the contract event 0xb7a2c671678ec2e7d3e101ae1c09937511268861f39f1c9404beb377707b2495.
//
// Solidity: event OrderFulfilled(bytes32 indexed orderKey, bytes32 proofHash)
func (_Escrow *EscrowFilterer) FilterOrderFulfilled(opts *bind.FilterOpts, orderKey [][32]byte) (*EscrowOrderFulfilledIterator, error) {

	var orderKeyRule []interface{}
	for _, orderKeyItem := range orderKey {
		orderKeyRule = append(orderKeyRule, orderKeyItem)
	}

	logs, sub, err := _Escrow.contract.FilterLogs(opts, "OrderFulfilled", orderKeyRule)
	if err != nil {
		return nil, err
	}
	return &EscrowOrderFulfilledIterator{contract: _Escrow.contract, event: "OrderFulfilled", logs: logs, sub: sub}, nil
}

// WatchOrderFulfilled is a free log subscription operation binding the contract event 0xb7a2c671678ec2e7d3e101ae1c09937511268861f39f1c9404beb377707b2495.
//
// Solidity: event OrderFulfilled(bytes32 indexed orderKey, bytes32 proofHash)
func (_Escrow *EscrowFilterer) WatchOrderFulfilled(opts *bind.WatchOpts, sink chan<- *EscrowOrderFulfilled, orderKey [][32]byte) (event.Subscription, error) {

	var orderKeyRule []interface{}
	for _, orderKeyItem := range orderKey {
		orderKeyRule = append(orderKeyRule, orderKeyItem)
	}

	logs, sub, err := _Escrow.contract.WatchLogs(opts, "OrderFulfilled", orderKeyRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(EscrowOrderFulfilled)
				if err := _Escrow.contract.UnpackLog(event, "OrderFulfilled", log); err != nil {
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

// ParseOrderFulfilled is a log parse operation binding the contract event 0xb7a2c671678ec2e7d3e101ae1c09937511268861f39f1c9404beb377707b2495.
//
// Solidity: event OrderFulfilled(bytes32 indexed orderKey, bytes32 proofHash)
func (_Escrow *EscrowFilterer) ParseOrderFulfilled(log types.Log) (*EscrowOrderFulfilled, error) {
	event := new(EscrowOrderFulfilled)
	if err := _Escrow.contract.UnpackLog(event, "OrderFulfilled", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// EscrowOrderRefundedIterator is returned from FilterOrderRefunded and is used to iterate over the raw logs and unpacked data for OrderRefunded events raised by the Escrow contract.
type EscrowOrderRefundedIterator struct {
	Event *EscrowOrderRefunded // Event containing the contract specifics and raw log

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
func (it *EscrowOrderRefundedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(EscrowOrderRefunded)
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
		it.Event = new(EscrowOrderRefunded)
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
func (it *EscrowOrderRefundedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *EscrowOrderRefundedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// EscrowOrderRefunded represents a OrderRefunded event raised by the Escrow contract.
type EscrowOrderRefunded struct {
	OrderKey [32]byte
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterOrderRefunded is a free log retrieval operation binding the contract event 0xa60671d8537ed193e567f86ddf28cf35dc67073b5ad80a2d41359cfa78db0a1e.
//
// Solidity: event OrderRefunded(bytes32 indexed orderKey)
func (_Escrow *EscrowFilterer) FilterOrderRefunded(opts *bind.FilterOpts, orderKey [][32]byte) (*EscrowOrderRefundedIterator, error) {

	var orderKeyRule []interface{}
	for _, orderKeyItem := range orderKey {
		orderKeyRule = append(orderKeyRule, orderKeyItem)
	}

	logs, sub, err := _Escrow.contract.FilterLogs(opts, "OrderRefunded", orderKeyRule)
	if err != nil {
		return nil, err
	}
	return &EscrowOrderRefundedIterator{contract: _Escrow.contract, event: "OrderRefunded", logs: logs, sub: sub}, nil
}

// WatchOrderRefunded is a free log subscription operation binding the contract event 0xa60671d8537ed193e567f86ddf28cf35dc67073b5ad80a2d41359cfa78db0a1e.
//
// Solidity: event OrderRefunded(bytes32 indexed orderKey)
func (_Escrow *EscrowFilterer) WatchOrderRefunded(opts *bind.WatchOpts, sink chan<- *EscrowOrderRefunded, orderKey [][32]byte) (event.Subscription, error) {

	var orderKeyRule []interface{}
	for _, orderKeyItem := range orderKey {
		orderKeyRule = append(orderKeyRule, orderKeyItem)
	}

	logs, sub, err := _Escrow.contract.WatchLogs(opts, "OrderRefunded", orderKeyRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(EscrowOrderRefunded)
				if err := _Escrow.contract.UnpackLog(event, "OrderRefunded", log); err != nil {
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

// ParseOrderRefunded is a log parse operation binding the contract event 0xa60671d8537ed193e567f86ddf28cf35dc67073b5ad80a2d41359cfa78db0a1e.
//
// Solidity: event OrderRefunded(bytes32 indexed orderKey)
func (_Escrow *EscrowFilterer) ParseOrderRefunded(log types.Log) (*EscrowOrderRefunded, error) {
	event := new(EscrowOrderRefunded)
	if err := _Escrow.contract.UnpackLog(event, "OrderRefunded", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// EscrowOrderReleasedIterator is returned from FilterOrderReleased and is used to iterate over the raw logs and unpacked data for OrderReleased events raised by the Escrow contract.
type EscrowOrderReleasedIterator struct {
	Event *EscrowOrderReleased // Event containing the contract specifics and raw log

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
func (it *EscrowOrderReleasedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(EscrowOrderReleased)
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
		it.Event = new(EscrowOrderReleased)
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
func (it *EscrowOrderReleasedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *EscrowOrderReleasedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// EscrowOrderReleased represents a OrderReleased event raised by the Escrow contract.
type EscrowOrderReleased struct {
	OrderKey [32]byte
	Raw      types.Log // Blockchain specific contextual infos
}

// FilterOrderReleased is a free log retrieval operation binding the contract event 0x3f47505b423d0d46877759f1d7b32656b9fefcead21b4be11dd375416c0ab7b7.
//
// Solidity: event OrderReleased(bytes32 indexed orderKey)
func (_Escrow *EscrowFilterer) FilterOrderReleased(opts *bind.FilterOpts, orderKey [][32]byte) (*EscrowOrderReleasedIterator, error) {

	var orderKeyRule []interface{}
	for _, orderKeyItem := range orderKey {
		orderKeyRule = append(orderKeyRule, orderKeyItem)
	}

	logs, sub, err := _Escrow.contract.FilterLogs(opts, "OrderReleased", orderKeyRule)
	if err != nil {
		return nil, err
	}
	return &EscrowOrderReleasedIterator{contract: _Escrow.contract, event: "OrderReleased", logs: logs, sub: sub}, nil
}

// WatchOrderReleased is a free log subscription operation binding the contract event 0x3f47505b423d0d46877759f1d7b32656b9fefcead21b4be11dd375416c0ab7b7.
//
// Solidity: event OrderReleased(bytes32 indexed orderKey)
func (_Escrow *EscrowFilterer) WatchOrderReleased(opts *bind.WatchOpts, sink chan<- *EscrowOrderReleased, orderKey [][32]byte) (event.Subscription, error) {

	var orderKeyRule []interface{}
	for _, orderKeyItem := range orderKey {
		orderKeyRule = append(orderKeyRule, orderKeyItem)
	}

	logs, sub, err := _Escrow.contract.WatchLogs(opts, "OrderReleased", orderKeyRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(EscrowOrderReleased)
				if err := _Escrow.contract.UnpackLog(event, "OrderReleased", log); err != nil {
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

// ParseOrderReleased is a log parse operation binding the contract event 0x3f47505b423d0d46877759f1d7b32656b9fefcead21b4be11dd375416c0ab7b7.
//
// Solidity: event OrderReleased(bytes32 indexed orderKey)
func (_Escrow *EscrowFilterer) ParseOrderReleased(log types.Log) (*EscrowOrderReleased, error) {
	event := new(EscrowOrderReleased)
	if err := _Escrow.contract.UnpackLog(event, "OrderReleased", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}
