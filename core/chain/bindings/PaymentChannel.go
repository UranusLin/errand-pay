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

// PaymentChannelChannel is an auto generated low-level Go binding around an user-defined struct.
type PaymentChannelChannel struct {
	Payer            common.Address
	Payee            common.Address
	Token            common.Address
	AuthorizedSigner common.Address
	Deposit          *big.Int
	Settled          *big.Int
	CloseRequestedAt uint64
	Finalized        bool
}

// PaymentChannelMetaData contains all meta data concerning the PaymentChannel contract.
var PaymentChannelMetaData = &bind.MetaData{
	ABI: "[{\"type\":\"constructor\",\"inputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"CLOSE_GRACE_PERIOD\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"uint64\",\"internalType\":\"uint64\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"VOUCHER_TYPEHASH\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"close\",\"inputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"cumulativeAmount\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"signature\",\"type\":\"bytes\",\"internalType\":\"bytes\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"computeChannelId\",\"inputs\":[{\"name\":\"payer\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"payee\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"salt\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"authorizedSigner\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"eip712Domain\",\"inputs\":[],\"outputs\":[{\"name\":\"fields\",\"type\":\"bytes1\",\"internalType\":\"bytes1\"},{\"name\":\"name\",\"type\":\"string\",\"internalType\":\"string\"},{\"name\":\"version\",\"type\":\"string\",\"internalType\":\"string\"},{\"name\":\"chainId\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"verifyingContract\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"salt\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"extensions\",\"type\":\"uint256[]\",\"internalType\":\"uint256[]\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"getChannel\",\"inputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[{\"name\":\"\",\"type\":\"tuple\",\"internalType\":\"structPaymentChannel.Channel\",\"components\":[{\"name\":\"payer\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"payee\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"authorizedSigner\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"deposit\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"settled\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"closeRequestedAt\",\"type\":\"uint64\",\"internalType\":\"uint64\"},{\"name\":\"finalized\",\"type\":\"bool\",\"internalType\":\"bool\"}]}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"getVoucherDigest\",\"inputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"cumulativeAmount\",\"type\":\"uint128\",\"internalType\":\"uint128\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"open\",\"inputs\":[{\"name\":\"payee\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"deposit\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"salt\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"authorizedSigner\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"openWithAuthorization\",\"inputs\":[{\"name\":\"payer\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"payee\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"deposit\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"salt\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"authorizedSigner\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"validAfter\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"validBefore\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"signature\",\"type\":\"bytes\",\"internalType\":\"bytes\"}],\"outputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"requestClose\",\"inputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"settle\",\"inputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"cumulativeAmount\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"signature\",\"type\":\"bytes\",\"internalType\":\"bytes\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"topUp\",\"inputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"additionalDeposit\",\"type\":\"uint128\",\"internalType\":\"uint128\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"topUpWithAuthorization\",\"inputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"additionalDeposit\",\"type\":\"uint128\",\"internalType\":\"uint128\"},{\"name\":\"topUpSalt\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"validAfter\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"validBefore\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"signature\",\"type\":\"bytes\",\"internalType\":\"bytes\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"withdraw\",\"inputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"event\",\"name\":\"CloseRequested\",\"inputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"at\",\"type\":\"uint64\",\"indexed\":false,\"internalType\":\"uint64\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"Closed\",\"inputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"settled\",\"type\":\"uint128\",\"indexed\":false,\"internalType\":\"uint128\"},{\"name\":\"refunded\",\"type\":\"uint128\",\"indexed\":false,\"internalType\":\"uint128\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"EIP712DomainChanged\",\"inputs\":[],\"anonymous\":false},{\"type\":\"event\",\"name\":\"Opened\",\"inputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"payer\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"payee\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"token\",\"type\":\"address\",\"indexed\":false,\"internalType\":\"address\"},{\"name\":\"authorizedSigner\",\"type\":\"address\",\"indexed\":false,\"internalType\":\"address\"},{\"name\":\"deposit\",\"type\":\"uint128\",\"indexed\":false,\"internalType\":\"uint128\"},{\"name\":\"salt\",\"type\":\"bytes32\",\"indexed\":false,\"internalType\":\"bytes32\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"Settled\",\"inputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"cumulativeAmount\",\"type\":\"uint128\",\"indexed\":false,\"internalType\":\"uint128\"},{\"name\":\"delta\",\"type\":\"uint128\",\"indexed\":false,\"internalType\":\"uint128\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"ToppedUp\",\"inputs\":[{\"name\":\"channelId\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"},{\"name\":\"additionalDeposit\",\"type\":\"uint128\",\"indexed\":false,\"internalType\":\"uint128\"},{\"name\":\"newDeposit\",\"type\":\"uint128\",\"indexed\":false,\"internalType\":\"uint128\"}],\"anonymous\":false},{\"type\":\"error\",\"name\":\"AmountExceedsDeposit\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"AmountNotIncreasing\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ChannelExists\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ChannelFinalized\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ChannelNotFound\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"CloseNotRequested\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"DepositNotReceived\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"GraceNotElapsed\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"InvalidShortString\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"InvalidSignature\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"NotPayee\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"NotPayer\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ReentrancyGuardReentrantCall\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"SafeERC20FailedOperation\",\"inputs\":[{\"name\":\"token\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"StringTooLong\",\"inputs\":[{\"name\":\"str\",\"type\":\"string\",\"internalType\":\"string\"}]},{\"type\":\"error\",\"name\":\"ZeroDeposit\",\"inputs\":[]}]",
	Bin: "0x610160604052348015610010575f5ffd5b50604080518082018252601381527f45564d205061796d656e74204368616e6e656c00000000000000000000000000602080830191909152825180840190935260018352603160f81b9083015290610068825f610116565b61012052610077816001610116565b61014052815160208084019190912060e052815190820120610100524660a05261010360e05161010051604080517f8b73c3c69bb8fe3d512ecc4cf759cc79239f7b179b0ffacaa9a75d522b39400f60208201529081019290925260608201524660808201523060a08201525f9060c00160405160208183030381529060405280519060200120905090565b60805250503060c052600160025561034e565b5f6020835110156101315761012a83610148565b9050610142565b8161013c8482610226565b5060ff90505b92915050565b5f5f829050601f8151111561017b578260405163305a27a960e01b815260040161017291906102e0565b60405180910390fd5b80516101868261032b565b179392505050565b634e487b7160e01b5f52604160045260245ffd5b600181811c908216806101b657607f821691505b6020821081036101d457634e487b7160e01b5f52602260045260245ffd5b50919050565b601f82111561022157805f5260205f20601f840160051c810160208510156101ff5750805b601f840160051c820191505b8181101561021e575f815560010161020b565b50505b505050565b81516001600160401b0381111561023f5761023f61018e565b6102538161024d84546101a2565b846101da565b6020601f821160018114610285575f831561026e5750848201515b5f19600385901b1c1916600184901b17845561021e565b5f84815260208120601f198516915b828110156102b45787850151825560209485019460019092019101610294565b50848210156102d157868401515f19600387901b60f8161c191681555b50505050600190811b01905550565b602081525f82518060208401525f5b8181101561030c57602081860181015160408684010152016102ef565b505f604082850101526040601f19601f83011684010191505092915050565b805160208083015191908110156101d4575f1960209190910360031b1b16919050565b60805160a05160c05160e051610100516101205161014051611df061039f5f395f61110901525f6110d801525f61151201525f6114ea01525f61144501525f61146f01525f6114990152611df05ff3fe608060405234801561000f575f5ffd5b50600436106100e5575f3560e01c8063862bb19911610088578063956c832711610063578063956c8327146102bb5780639f6f687a146102dd578063c79ea485146102f0578063d62db92814610303575f5ffd5b8063862bb1991461026e5780638e19899e1461028157806394739e8714610294575f5ffd5b80635af3dc68116100c35780635af3dc68146101375780636bf5fe6f1461014a578063831c2b821461015d57806384b0196e14610253575f5ffd5b80630d65c51d146100e957806336d5175d146100fe578063516d3b8814610124575b5f5ffd5b6100fc6100f7366004611842565b610316565b005b61011161010c3660046118ae565b610560565b6040519081526020015b60405180910390f35b6100fc610132366004611842565b6106d4565b61011161014536600461195f565b610831565b6100fc6101583660046119b9565b61089a565b61024661016b3660046119b9565b60408051610100810182525f80825260208201819052918101829052606081018290526080810182905260a0810182905260c0810182905260e0810191909152505f9081526003602081815260409283902083516101008101855281546001600160a01b039081168252600183015481169382019390935260028201548316948101949094529182015416606083015260048101546001600160801b038082166080850152600160801b9091041660a08301526005015467ffffffffffffffff811660c0830152600160401b900460ff16151560e082015290565b60405161011b91906119d0565b61025b610944565b60405161011b9796959493929190611ac4565b61011161027c366004611b5a565b610986565b6100fc61028f3660046119b9565b6109f2565b6101117fe97c93f01d3ef8eaba1586553df13308f236815bf4ea49c7b696895d8f5ea68a81565b6102c461038481565b60405167ffffffffffffffff909116815260200161011b565b6100fc6102eb366004611b5a565b610b6a565b6101116102fe366004611b84565b610bd8565b6100fc610311366004611bbd565b610c06565b61031e610d7b565b5f61032885610da3565b60018101549091506001600160a01b03163314610358576040516356cab67b60e01b815260040160405180910390fd5b60048101546001600160801b03600160801b9091048116908516811115610392576040516332d2c1a360e01b815260040160405180910390fd5b60048201546001600160801b039081169086168110156103c5576040516317a1ae2760e31b815260040160405180910390fd5b816001600160801b0316866001600160801b03161480156103e4575083155b6103f5576103f58388888888610e0a565b5f6104008388611c46565b90505f61040d8884611c46565b6004860180546001600160801b03908116600160801b8c83160217909155600587018054600160401b60ff60401b1990911617905590915082161561049257604080516001600160801b03808b168252841660208201528a917f10547c28612a0d013e2eb7fc188b775c280cfa2327d943c730f1ba4d2f55b4e9910160405180910390a25b604080516001600160801b03808b168252831660208201528a917f235168593e6cd0e7c04fc0a67c602a1c900c24b12bf5e9f3c62e22f0ca9c29a8910160405180910390a260028501546001600160a01b03166001600160801b03831615610519576001860154610519906001600160a01b0383811691166001600160801b038616610e85565b6001600160801b0382161561054a57855461054a906001600160a01b0383811691166001600160801b038516610e85565b50505050505061055a6001600255565b50505050565b5f610569610d7b565b6001600160a01b03861661057b578a95505b6105898b8b8b8b8b8b610ee9565b604080516001600160a01b03808f166020830152808e1692820192909252818c166060820152608081018a905290881660a08201529091505f9060c00160408051601f198184030181529082905280516020909101206370a0823160e01b825230600483015291505f906001600160a01b038c16906370a0823190602401602060405180830381865afa158015610622573d5f5f3e3d5ffd5b505050506040513d601f19601f820116820180604052508101906106469190611c65565b90508a6001600160a01b03166388b7ab638e308d8b8b888c8c6040518963ffffffff1660e01b8152600401610682989796959493929190611c7c565b5f604051808303815f87803b158015610699575f5ffd5b505af11580156106ab573d5f5f3e3d5ffd5b505050506106ba8b828c611036565b50506106c66001600255565b9a9950505050505050505050565b6106dc610d7b565b5f6106e685610da3565b60018101549091506001600160a01b03163314610716576040516356cab67b60e01b815260040160405180910390fd5b60048101546001600160801b03600160801b9091048116908516811061074f576040516332d2c1a360e01b815260040160405180910390fd5b60048201546001600160801b039081169086161115610781576040516317a1ae2760e31b815260040160405180910390fd5b61078e8287878787610e0a565b5f6107998287611c46565b6004840180546001600160801b03898116600160801b81029282169290921790925560408051918252918316602082015291925088917f10547c28612a0d013e2eb7fc188b775c280cfa2327d943c730f1ba4d2f55b4e9910160405180910390a260018301546002840154610824916001600160a01b0391821691166001600160801b038416610e85565b50505061055a6001600255565b604080516001600160a01b0380881660208301528087169282019290925281851660608201526080810184905290821660a08201523060c08201524660e08201525f90610100016040516020818303038152906040528051906020012090505b95945050505050565b5f6108a482610da3565b80549091506001600160a01b031633146108d157604051631435e35760e01b815260040160405180910390fd5b600581015467ffffffffffffffff165f036109405760058101805467ffffffffffffffff19164267ffffffffffffffff811691821790925560405190815283907f9fd5c1db29e4aeb4f968f62fc18602aad1cca0f99be64b456a6c4f4052d63b149060200160405180910390a2505b5050565b5f6060805f5f5f60606109556110d1565b61095d611102565b604080515f80825260208201909252600f60f81b9b939a50919850469750309650945092509050565b604080517fe97c93f01d3ef8eaba1586553df13308f236815bf4ea49c7b696895d8f5ea68a60208201529081018390526001600160801b03821660608201525f906109e9906080016040516020818303038152906040528051906020012061112f565b90505b92915050565b6109fa610d7b565b5f610a0482610da3565b80549091506001600160a01b03163314610a3157604051631435e35760e01b815260040160405180910390fd5b600581015467ffffffffffffffff165f819003610a615760405163f15dbef360e01b815260040160405180910390fd5b610a7761038467ffffffffffffffff8316611cee565b421015610a9757604051633937f51f60e01b815260040160405180910390fd5b60048201545f90610aba906001600160801b03600160801b820481169116611c46565b60058401805460ff60401b1916600160401b1790556004840154604080516001600160801b03600160801b90930483168152918316602083015291925085917f235168593e6cd0e7c04fc0a67c602a1c900c24b12bf5e9f3c62e22f0ca9c29a8910160405180910390a26001600160801b03811615610b5a5782546002840154610b5a916001600160a01b0391821691166001600160801b038416610e85565b505050610b676001600255565b50565b610b72610d7b565b5f610b7c83610da3565b80549091506001600160a01b03163314610ba957604051631435e35760e01b815260040160405180910390fd5b610bb483828461115b565b6002810154610bcd906001600160a01b0316338461121a565b506109406001600255565b5f610be1610d7b565b610bef338787878787610ee9565b9050610bfc85338661121a565b6108916001600255565b610c0e610d7b565b5f610c1888610da3565b80549091506001600160a01b0316610c3189838a61115b565b60408051602081018b90526001600160801b038a16918101919091526001600160a01b0382166060820152608081018890525f9060a00160408051808303601f1901815290829052805160209091012060028501546370a0823160e01b83523060048401529092506001600160a01b0316905f9082906370a0823190602401602060405180830381865afa158015610ccb573d5f5f3e3d5ffd5b505050506040513d601f19601f82011682018060405250810190610cef9190611c65565b9050816001600160a01b03166388b7ab6385308e8d8d898e8e6040518963ffffffff1660e01b8152600401610d2b989796959493929190611c7c565b5f604051808303815f87803b158015610d42575f5ffd5b505af1158015610d54573d5f5f3e3d5ffd5b50505050610d6382828d611036565b5050505050610d726001600255565b50505050505050565b6002805403610d9d57604051633ee5aeb560e01b815260040160405180910390fd5b60028055565b5f81815260036020526040902080546001600160a01b0316610dd857604051630781f76560e21b815260040160405180910390fd5b6005810154600160401b900460ff1615610e055760405163c9f3b55960e01b815260040160405180910390fd5b919050565b6003850154610e61906001600160a01b0316610e268686610986565b84848080601f0160208091040260200160405190810160405280939291908181526020018383808284375f920191909152506112ad92505050565b610e7e57604051638baa579f60e01b815260040160405180910390fd5b5050505050565b6040516001600160a01b03838116602483015260448201839052610ee491859182169063a9059cbb906064015b604051602081830303815290604052915060e01b6020820180516001600160e01b038381831617835250505050611320565b505050565b5f836001600160801b03165f03610f13576040516356316e8760e01b815260040160405180910390fd5b6001600160a01b038216610f25578691505b610f328787878686610831565b5f8181526003602052604090208054919250906001600160a01b031615610f6c5760405163346000cf60e21b815260040160405180910390fd5b80546001600160a01b03199081166001600160a01b038a8116918217845560018401805484168b831690811790915560028501805485168b84169081179091556003860180549095169288169283179094556004850180546001600160801b0319166001600160801b038b1690811790915560408051958652602086019390935291840191909152606083018790529184907f84baad9100f1d4abdf52cb7be5395991d630ba7005d3207d9f5caccac3e6a35e9060800160405180910390a4509695505050505050565b6040516370a0823160e01b81523060048201526001600160801b0382169083906001600160a01b038616906370a0823190602401602060405180830381865afa158015611085573d5f5f3e3d5ffd5b505050506040513d601f19601f820116820180604052508101906110a99190611c65565b6110b39190611d01565b14610ee4576040516303f8f1eb60e31b815260040160405180910390fd5b60606110fd7f00000000000000000000000000000000000000000000000000000000000000005f611390565b905090565b60606110fd7f00000000000000000000000000000000000000000000000000000000000000006001611390565b5f6109ec61113b611439565b8360405161190160f01b8152600281019290925260228201526042902090565b806001600160801b03165f03611184576040516356316e8760e01b815260040160405180910390fd5b60048201545f9061119f9083906001600160801b0316611d14565b6004840180546001600160801b0319166001600160801b0383811691821790925560058601805467ffffffffffffffff19169055604080519286168352602083019190915291925085917f618ca7dc15aafc2ad86ffeb49cee3537543216259d1e509e00e9c9c0b0a57a98910160405180910390a250505050565b6040516370a0823160e01b81523060048201525f906001600160a01b038516906370a0823190602401602060405180830381865afa15801561125e573d5f5f3e3d5ffd5b505050506040513d601f19601f820116820180604052508101906112829190611c65565b90506112a26001600160a01b03851684306001600160801b038616611562565b61055a848284611036565b5f836001600160a01b03163b5f0361130b575f5f6112cb858561159b565b5090925090505f8160038111156112e4576112e4611d33565b1480156113025750856001600160a01b0316826001600160a01b0316145b92505050611319565b6113168484846115e4565b90505b9392505050565b5f5f60205f8451602086015f885af18061133f576040513d5f823e3d81fd5b50505f513d91508115611356578060011415611363565b6001600160a01b0384163b155b1561055a57604051635274afe760e01b81526001600160a01b038516600482015260240160405180910390fd5b606060ff83146113aa576113a3836116bb565b90506109ec565b8180546113b690611d47565b80601f01602080910402602001604051908101604052809291908181526020018280546113e290611d47565b801561142d5780601f106114045761010080835404028352916020019161142d565b820191905f5260205f20905b81548152906001019060200180831161141057829003601f168201915b505050505090506109ec565b5f306001600160a01b037f00000000000000000000000000000000000000000000000000000000000000001614801561149157507f000000000000000000000000000000000000000000000000000000000000000046145b156114bb57507f000000000000000000000000000000000000000000000000000000000000000090565b6110fd604080517f8b73c3c69bb8fe3d512ecc4cf759cc79239f7b179b0ffacaa9a75d522b39400f60208201527f0000000000000000000000000000000000000000000000000000000000000000918101919091527f000000000000000000000000000000000000000000000000000000000000000060608201524660808201523060a08201525f9060c00160405160208183030381529060405280519060200120905090565b6040516001600160a01b03848116602483015283811660448301526064820183905261055a9186918216906323b872dd90608401610eb2565b5f5f5f83516041036115d2576020840151604085015160608601515f1a6115c4888285856116f8565b9550955095505050506115dd565b505081515f91506002905b9250925092565b5f5f5f856001600160a01b03168585604051602401611604929190611d7f565b60408051601f198184030181529181526020820180516001600160e01b0316630b135d3f60e11b179052516116399190611d9f565b5f60405180830381855afa9150503d805f8114611671576040519150601f19603f3d011682016040523d82523d5f602084013e611676565b606091505b509150915081801561168a57506020815110155b80156116b157508051630b135d3f60e11b906116af9083016020908101908401611c65565b145b9695505050505050565b60605f6116c7836117c0565b6040805160208082528183019092529192505f91906020820181803683375050509182525060208101929092525090565b5f80807f7fffffffffffffffffffffffffffffff5d576e7357a4501ddfe92f46681b20a084111561173157505f915060039050826117b6565b604080515f808252602082018084528a905260ff891692820192909252606081018790526080810186905260019060a0016020604051602081039080840390855afa158015611782573d5f5f3e3d5ffd5b5050604051601f1901519150506001600160a01b0381166117ad57505f9250600191508290506117b6565b92505f91508190505b9450945094915050565b5f60ff8216601f8111156109ec57604051632cd44ac360e21b815260040160405180910390fd5b80356001600160801b0381168114610e05575f5ffd5b5f5f83601f84011261180d575f5ffd5b50813567ffffffffffffffff811115611824575f5ffd5b60208301915083602082850101111561183b575f5ffd5b9250929050565b5f5f5f5f60608587031215611855575f5ffd5b84359350611865602086016117e7565b9250604085013567ffffffffffffffff811115611880575f5ffd5b61188c878288016117fd565b95989497509550505050565b80356001600160a01b0381168114610e05575f5ffd5b5f5f5f5f5f5f5f5f5f5f6101208b8d0312156118c8575f5ffd5b6118d18b611898565b99506118df60208c01611898565b98506118ed60408c01611898565b97506118fb60608c016117e7565b965060808b0135955061191060a08c01611898565b945060c08b0135935060e08b013592506101008b013567ffffffffffffffff81111561193a575f5ffd5b6119468d828e016117fd565b915080935050809150509295989b9194979a5092959850565b5f5f5f5f5f60a08688031215611973575f5ffd5b61197c86611898565b945061198a60208701611898565b935061199860408701611898565b9250606086013591506119ad60808701611898565b90509295509295909350565b5f602082840312156119c9575f5ffd5b5035919050565b81516001600160a01b03908116825260208084015182169083015260408084015182169083015260608084015191821690830152610100820190506080830151611a2560808401826001600160801b03169052565b5060a0830151611a4060a08401826001600160801b03169052565b5060c0830151611a5c60c084018267ffffffffffffffff169052565b5060e0830151611a7060e084018215159052565b5092915050565b5f5b83811015611a91578181015183820152602001611a79565b50505f910152565b5f8151808452611ab0816020860160208601611a77565b601f01601f19169290920160200192915050565b60ff60f81b8816815260e060208201525f611ae260e0830189611a99565b8281036040840152611af48189611a99565b606084018890526001600160a01b038716608085015260a0840186905283810360c0850152845180825260208087019350909101905f5b81811015611b49578351835260209384019390920191600101611b2b565b50909b9a5050505050505050505050565b5f5f60408385031215611b6b575f5ffd5b82359150611b7b602084016117e7565b90509250929050565b5f5f5f5f5f60a08688031215611b98575f5ffd5b611ba186611898565b9450611baf60208701611898565b9350611998604087016117e7565b5f5f5f5f5f5f5f60c0888a031215611bd3575f5ffd5b87359650611be3602089016117e7565b955060408801359450606088013593506080880135925060a088013567ffffffffffffffff811115611c13575f5ffd5b611c1f8a828b016117fd565b989b979a50959850939692959293505050565b634e487b7160e01b5f52601160045260245ffd5b6001600160801b0382811682821603908111156109ec576109ec611c32565b5f60208284031215611c75575f5ffd5b5051919050565b6001600160a01b038981168252881660208201526001600160801b0387166040820152606081018690526080810185905260a0810184905260e060c08201819052810182905281836101008301375f81830161010090810191909152601f909201601f19160101979650505050505050565b808201808211156109ec576109ec611c32565b818103818111156109ec576109ec611c32565b6001600160801b0381811683821601908111156109ec576109ec611c32565b634e487b7160e01b5f52602160045260245ffd5b600181811c90821680611d5b57607f821691505b602082108103611d7957634e487b7160e01b5f52602260045260245ffd5b50919050565b828152604060208201525f611d976040830184611a99565b949350505050565b5f8251611db0818460208701611a77565b919091019291505056fea2646970667358221220ad696d24871ecc660dcea6dfbfd4f704714f47ebfd8d3e3c3c7cc022645c282564736f6c634300081c0033",
}

// PaymentChannelABI is the input ABI used to generate the binding from.
// Deprecated: Use PaymentChannelMetaData.ABI instead.
var PaymentChannelABI = PaymentChannelMetaData.ABI

// PaymentChannelBin is the compiled bytecode used for deploying new contracts.
// Deprecated: Use PaymentChannelMetaData.Bin instead.
var PaymentChannelBin = PaymentChannelMetaData.Bin

// DeployPaymentChannel deploys a new Ethereum contract, binding an instance of PaymentChannel to it.
func DeployPaymentChannel(auth *bind.TransactOpts, backend bind.ContractBackend) (common.Address, *types.Transaction, *PaymentChannel, error) {
	parsed, err := PaymentChannelMetaData.GetAbi()
	if err != nil {
		return common.Address{}, nil, nil, err
	}
	if parsed == nil {
		return common.Address{}, nil, nil, errors.New("GetABI returned nil")
	}

	address, tx, contract, err := bind.DeployContract(auth, *parsed, common.FromHex(PaymentChannelBin), backend)
	if err != nil {
		return common.Address{}, nil, nil, err
	}
	return address, tx, &PaymentChannel{PaymentChannelCaller: PaymentChannelCaller{contract: contract}, PaymentChannelTransactor: PaymentChannelTransactor{contract: contract}, PaymentChannelFilterer: PaymentChannelFilterer{contract: contract}}, nil
}

// PaymentChannel is an auto generated Go binding around an Ethereum contract.
type PaymentChannel struct {
	PaymentChannelCaller     // Read-only binding to the contract
	PaymentChannelTransactor // Write-only binding to the contract
	PaymentChannelFilterer   // Log filterer for contract events
}

// PaymentChannelCaller is an auto generated read-only Go binding around an Ethereum contract.
type PaymentChannelCaller struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// PaymentChannelTransactor is an auto generated write-only Go binding around an Ethereum contract.
type PaymentChannelTransactor struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// PaymentChannelFilterer is an auto generated log filtering Go binding around an Ethereum contract events.
type PaymentChannelFilterer struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// PaymentChannelSession is an auto generated Go binding around an Ethereum contract,
// with pre-set call and transact options.
type PaymentChannelSession struct {
	Contract     *PaymentChannel   // Generic contract binding to set the session for
	CallOpts     bind.CallOpts     // Call options to use throughout this session
	TransactOpts bind.TransactOpts // Transaction auth options to use throughout this session
}

// PaymentChannelCallerSession is an auto generated read-only Go binding around an Ethereum contract,
// with pre-set call options.
type PaymentChannelCallerSession struct {
	Contract *PaymentChannelCaller // Generic contract caller binding to set the session for
	CallOpts bind.CallOpts         // Call options to use throughout this session
}

// PaymentChannelTransactorSession is an auto generated write-only Go binding around an Ethereum contract,
// with pre-set transact options.
type PaymentChannelTransactorSession struct {
	Contract     *PaymentChannelTransactor // Generic contract transactor binding to set the session for
	TransactOpts bind.TransactOpts         // Transaction auth options to use throughout this session
}

// PaymentChannelRaw is an auto generated low-level Go binding around an Ethereum contract.
type PaymentChannelRaw struct {
	Contract *PaymentChannel // Generic contract binding to access the raw methods on
}

// PaymentChannelCallerRaw is an auto generated low-level read-only Go binding around an Ethereum contract.
type PaymentChannelCallerRaw struct {
	Contract *PaymentChannelCaller // Generic read-only contract binding to access the raw methods on
}

// PaymentChannelTransactorRaw is an auto generated low-level write-only Go binding around an Ethereum contract.
type PaymentChannelTransactorRaw struct {
	Contract *PaymentChannelTransactor // Generic write-only contract binding to access the raw methods on
}

// NewPaymentChannel creates a new instance of PaymentChannel, bound to a specific deployed contract.
func NewPaymentChannel(address common.Address, backend bind.ContractBackend) (*PaymentChannel, error) {
	contract, err := bindPaymentChannel(address, backend, backend, backend)
	if err != nil {
		return nil, err
	}
	return &PaymentChannel{PaymentChannelCaller: PaymentChannelCaller{contract: contract}, PaymentChannelTransactor: PaymentChannelTransactor{contract: contract}, PaymentChannelFilterer: PaymentChannelFilterer{contract: contract}}, nil
}

// NewPaymentChannelCaller creates a new read-only instance of PaymentChannel, bound to a specific deployed contract.
func NewPaymentChannelCaller(address common.Address, caller bind.ContractCaller) (*PaymentChannelCaller, error) {
	contract, err := bindPaymentChannel(address, caller, nil, nil)
	if err != nil {
		return nil, err
	}
	return &PaymentChannelCaller{contract: contract}, nil
}

// NewPaymentChannelTransactor creates a new write-only instance of PaymentChannel, bound to a specific deployed contract.
func NewPaymentChannelTransactor(address common.Address, transactor bind.ContractTransactor) (*PaymentChannelTransactor, error) {
	contract, err := bindPaymentChannel(address, nil, transactor, nil)
	if err != nil {
		return nil, err
	}
	return &PaymentChannelTransactor{contract: contract}, nil
}

// NewPaymentChannelFilterer creates a new log filterer instance of PaymentChannel, bound to a specific deployed contract.
func NewPaymentChannelFilterer(address common.Address, filterer bind.ContractFilterer) (*PaymentChannelFilterer, error) {
	contract, err := bindPaymentChannel(address, nil, nil, filterer)
	if err != nil {
		return nil, err
	}
	return &PaymentChannelFilterer{contract: contract}, nil
}

// bindPaymentChannel binds a generic wrapper to an already deployed contract.
func bindPaymentChannel(address common.Address, caller bind.ContractCaller, transactor bind.ContractTransactor, filterer bind.ContractFilterer) (*bind.BoundContract, error) {
	parsed, err := PaymentChannelMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	return bind.NewBoundContract(address, *parsed, caller, transactor, filterer), nil
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_PaymentChannel *PaymentChannelRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _PaymentChannel.Contract.PaymentChannelCaller.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_PaymentChannel *PaymentChannelRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _PaymentChannel.Contract.PaymentChannelTransactor.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_PaymentChannel *PaymentChannelRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _PaymentChannel.Contract.PaymentChannelTransactor.contract.Transact(opts, method, params...)
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_PaymentChannel *PaymentChannelCallerRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _PaymentChannel.Contract.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_PaymentChannel *PaymentChannelTransactorRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _PaymentChannel.Contract.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_PaymentChannel *PaymentChannelTransactorRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _PaymentChannel.Contract.contract.Transact(opts, method, params...)
}

// CLOSEGRACEPERIOD is a free data retrieval call binding the contract method 0x956c8327.
//
// Solidity: function CLOSE_GRACE_PERIOD() view returns(uint64)
func (_PaymentChannel *PaymentChannelCaller) CLOSEGRACEPERIOD(opts *bind.CallOpts) (uint64, error) {
	var out []interface{}
	err := _PaymentChannel.contract.Call(opts, &out, "CLOSE_GRACE_PERIOD")

	if err != nil {
		return *new(uint64), err
	}

	out0 := *abi.ConvertType(out[0], new(uint64)).(*uint64)

	return out0, err

}

// CLOSEGRACEPERIOD is a free data retrieval call binding the contract method 0x956c8327.
//
// Solidity: function CLOSE_GRACE_PERIOD() view returns(uint64)
func (_PaymentChannel *PaymentChannelSession) CLOSEGRACEPERIOD() (uint64, error) {
	return _PaymentChannel.Contract.CLOSEGRACEPERIOD(&_PaymentChannel.CallOpts)
}

// CLOSEGRACEPERIOD is a free data retrieval call binding the contract method 0x956c8327.
//
// Solidity: function CLOSE_GRACE_PERIOD() view returns(uint64)
func (_PaymentChannel *PaymentChannelCallerSession) CLOSEGRACEPERIOD() (uint64, error) {
	return _PaymentChannel.Contract.CLOSEGRACEPERIOD(&_PaymentChannel.CallOpts)
}

// VOUCHERTYPEHASH is a free data retrieval call binding the contract method 0x94739e87.
//
// Solidity: function VOUCHER_TYPEHASH() view returns(bytes32)
func (_PaymentChannel *PaymentChannelCaller) VOUCHERTYPEHASH(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _PaymentChannel.contract.Call(opts, &out, "VOUCHER_TYPEHASH")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// VOUCHERTYPEHASH is a free data retrieval call binding the contract method 0x94739e87.
//
// Solidity: function VOUCHER_TYPEHASH() view returns(bytes32)
func (_PaymentChannel *PaymentChannelSession) VOUCHERTYPEHASH() ([32]byte, error) {
	return _PaymentChannel.Contract.VOUCHERTYPEHASH(&_PaymentChannel.CallOpts)
}

// VOUCHERTYPEHASH is a free data retrieval call binding the contract method 0x94739e87.
//
// Solidity: function VOUCHER_TYPEHASH() view returns(bytes32)
func (_PaymentChannel *PaymentChannelCallerSession) VOUCHERTYPEHASH() ([32]byte, error) {
	return _PaymentChannel.Contract.VOUCHERTYPEHASH(&_PaymentChannel.CallOpts)
}

// ComputeChannelId is a free data retrieval call binding the contract method 0x5af3dc68.
//
// Solidity: function computeChannelId(address payer, address payee, address token, bytes32 salt, address authorizedSigner) view returns(bytes32)
func (_PaymentChannel *PaymentChannelCaller) ComputeChannelId(opts *bind.CallOpts, payer common.Address, payee common.Address, token common.Address, salt [32]byte, authorizedSigner common.Address) ([32]byte, error) {
	var out []interface{}
	err := _PaymentChannel.contract.Call(opts, &out, "computeChannelId", payer, payee, token, salt, authorizedSigner)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// ComputeChannelId is a free data retrieval call binding the contract method 0x5af3dc68.
//
// Solidity: function computeChannelId(address payer, address payee, address token, bytes32 salt, address authorizedSigner) view returns(bytes32)
func (_PaymentChannel *PaymentChannelSession) ComputeChannelId(payer common.Address, payee common.Address, token common.Address, salt [32]byte, authorizedSigner common.Address) ([32]byte, error) {
	return _PaymentChannel.Contract.ComputeChannelId(&_PaymentChannel.CallOpts, payer, payee, token, salt, authorizedSigner)
}

// ComputeChannelId is a free data retrieval call binding the contract method 0x5af3dc68.
//
// Solidity: function computeChannelId(address payer, address payee, address token, bytes32 salt, address authorizedSigner) view returns(bytes32)
func (_PaymentChannel *PaymentChannelCallerSession) ComputeChannelId(payer common.Address, payee common.Address, token common.Address, salt [32]byte, authorizedSigner common.Address) ([32]byte, error) {
	return _PaymentChannel.Contract.ComputeChannelId(&_PaymentChannel.CallOpts, payer, payee, token, salt, authorizedSigner)
}

// Eip712Domain is a free data retrieval call binding the contract method 0x84b0196e.
//
// Solidity: function eip712Domain() view returns(bytes1 fields, string name, string version, uint256 chainId, address verifyingContract, bytes32 salt, uint256[] extensions)
func (_PaymentChannel *PaymentChannelCaller) Eip712Domain(opts *bind.CallOpts) (struct {
	Fields            [1]byte
	Name              string
	Version           string
	ChainId           *big.Int
	VerifyingContract common.Address
	Salt              [32]byte
	Extensions        []*big.Int
}, error) {
	var out []interface{}
	err := _PaymentChannel.contract.Call(opts, &out, "eip712Domain")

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
func (_PaymentChannel *PaymentChannelSession) Eip712Domain() (struct {
	Fields            [1]byte
	Name              string
	Version           string
	ChainId           *big.Int
	VerifyingContract common.Address
	Salt              [32]byte
	Extensions        []*big.Int
}, error) {
	return _PaymentChannel.Contract.Eip712Domain(&_PaymentChannel.CallOpts)
}

// Eip712Domain is a free data retrieval call binding the contract method 0x84b0196e.
//
// Solidity: function eip712Domain() view returns(bytes1 fields, string name, string version, uint256 chainId, address verifyingContract, bytes32 salt, uint256[] extensions)
func (_PaymentChannel *PaymentChannelCallerSession) Eip712Domain() (struct {
	Fields            [1]byte
	Name              string
	Version           string
	ChainId           *big.Int
	VerifyingContract common.Address
	Salt              [32]byte
	Extensions        []*big.Int
}, error) {
	return _PaymentChannel.Contract.Eip712Domain(&_PaymentChannel.CallOpts)
}

// GetChannel is a free data retrieval call binding the contract method 0x831c2b82.
//
// Solidity: function getChannel(bytes32 channelId) view returns((address,address,address,address,uint128,uint128,uint64,bool))
func (_PaymentChannel *PaymentChannelCaller) GetChannel(opts *bind.CallOpts, channelId [32]byte) (PaymentChannelChannel, error) {
	var out []interface{}
	err := _PaymentChannel.contract.Call(opts, &out, "getChannel", channelId)

	if err != nil {
		return *new(PaymentChannelChannel), err
	}

	out0 := *abi.ConvertType(out[0], new(PaymentChannelChannel)).(*PaymentChannelChannel)

	return out0, err

}

// GetChannel is a free data retrieval call binding the contract method 0x831c2b82.
//
// Solidity: function getChannel(bytes32 channelId) view returns((address,address,address,address,uint128,uint128,uint64,bool))
func (_PaymentChannel *PaymentChannelSession) GetChannel(channelId [32]byte) (PaymentChannelChannel, error) {
	return _PaymentChannel.Contract.GetChannel(&_PaymentChannel.CallOpts, channelId)
}

// GetChannel is a free data retrieval call binding the contract method 0x831c2b82.
//
// Solidity: function getChannel(bytes32 channelId) view returns((address,address,address,address,uint128,uint128,uint64,bool))
func (_PaymentChannel *PaymentChannelCallerSession) GetChannel(channelId [32]byte) (PaymentChannelChannel, error) {
	return _PaymentChannel.Contract.GetChannel(&_PaymentChannel.CallOpts, channelId)
}

// GetVoucherDigest is a free data retrieval call binding the contract method 0x862bb199.
//
// Solidity: function getVoucherDigest(bytes32 channelId, uint128 cumulativeAmount) view returns(bytes32)
func (_PaymentChannel *PaymentChannelCaller) GetVoucherDigest(opts *bind.CallOpts, channelId [32]byte, cumulativeAmount *big.Int) ([32]byte, error) {
	var out []interface{}
	err := _PaymentChannel.contract.Call(opts, &out, "getVoucherDigest", channelId, cumulativeAmount)

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// GetVoucherDigest is a free data retrieval call binding the contract method 0x862bb199.
//
// Solidity: function getVoucherDigest(bytes32 channelId, uint128 cumulativeAmount) view returns(bytes32)
func (_PaymentChannel *PaymentChannelSession) GetVoucherDigest(channelId [32]byte, cumulativeAmount *big.Int) ([32]byte, error) {
	return _PaymentChannel.Contract.GetVoucherDigest(&_PaymentChannel.CallOpts, channelId, cumulativeAmount)
}

// GetVoucherDigest is a free data retrieval call binding the contract method 0x862bb199.
//
// Solidity: function getVoucherDigest(bytes32 channelId, uint128 cumulativeAmount) view returns(bytes32)
func (_PaymentChannel *PaymentChannelCallerSession) GetVoucherDigest(channelId [32]byte, cumulativeAmount *big.Int) ([32]byte, error) {
	return _PaymentChannel.Contract.GetVoucherDigest(&_PaymentChannel.CallOpts, channelId, cumulativeAmount)
}

// Close is a paid mutator transaction binding the contract method 0x0d65c51d.
//
// Solidity: function close(bytes32 channelId, uint128 cumulativeAmount, bytes signature) returns()
func (_PaymentChannel *PaymentChannelTransactor) Close(opts *bind.TransactOpts, channelId [32]byte, cumulativeAmount *big.Int, signature []byte) (*types.Transaction, error) {
	return _PaymentChannel.contract.Transact(opts, "close", channelId, cumulativeAmount, signature)
}

// Close is a paid mutator transaction binding the contract method 0x0d65c51d.
//
// Solidity: function close(bytes32 channelId, uint128 cumulativeAmount, bytes signature) returns()
func (_PaymentChannel *PaymentChannelSession) Close(channelId [32]byte, cumulativeAmount *big.Int, signature []byte) (*types.Transaction, error) {
	return _PaymentChannel.Contract.Close(&_PaymentChannel.TransactOpts, channelId, cumulativeAmount, signature)
}

// Close is a paid mutator transaction binding the contract method 0x0d65c51d.
//
// Solidity: function close(bytes32 channelId, uint128 cumulativeAmount, bytes signature) returns()
func (_PaymentChannel *PaymentChannelTransactorSession) Close(channelId [32]byte, cumulativeAmount *big.Int, signature []byte) (*types.Transaction, error) {
	return _PaymentChannel.Contract.Close(&_PaymentChannel.TransactOpts, channelId, cumulativeAmount, signature)
}

// Open is a paid mutator transaction binding the contract method 0xc79ea485.
//
// Solidity: function open(address payee, address token, uint128 deposit, bytes32 salt, address authorizedSigner) returns(bytes32 channelId)
func (_PaymentChannel *PaymentChannelTransactor) Open(opts *bind.TransactOpts, payee common.Address, token common.Address, deposit *big.Int, salt [32]byte, authorizedSigner common.Address) (*types.Transaction, error) {
	return _PaymentChannel.contract.Transact(opts, "open", payee, token, deposit, salt, authorizedSigner)
}

// Open is a paid mutator transaction binding the contract method 0xc79ea485.
//
// Solidity: function open(address payee, address token, uint128 deposit, bytes32 salt, address authorizedSigner) returns(bytes32 channelId)
func (_PaymentChannel *PaymentChannelSession) Open(payee common.Address, token common.Address, deposit *big.Int, salt [32]byte, authorizedSigner common.Address) (*types.Transaction, error) {
	return _PaymentChannel.Contract.Open(&_PaymentChannel.TransactOpts, payee, token, deposit, salt, authorizedSigner)
}

// Open is a paid mutator transaction binding the contract method 0xc79ea485.
//
// Solidity: function open(address payee, address token, uint128 deposit, bytes32 salt, address authorizedSigner) returns(bytes32 channelId)
func (_PaymentChannel *PaymentChannelTransactorSession) Open(payee common.Address, token common.Address, deposit *big.Int, salt [32]byte, authorizedSigner common.Address) (*types.Transaction, error) {
	return _PaymentChannel.Contract.Open(&_PaymentChannel.TransactOpts, payee, token, deposit, salt, authorizedSigner)
}

// OpenWithAuthorization is a paid mutator transaction binding the contract method 0x36d5175d.
//
// Solidity: function openWithAuthorization(address payer, address payee, address token, uint128 deposit, bytes32 salt, address authorizedSigner, uint256 validAfter, uint256 validBefore, bytes signature) returns(bytes32 channelId)
func (_PaymentChannel *PaymentChannelTransactor) OpenWithAuthorization(opts *bind.TransactOpts, payer common.Address, payee common.Address, token common.Address, deposit *big.Int, salt [32]byte, authorizedSigner common.Address, validAfter *big.Int, validBefore *big.Int, signature []byte) (*types.Transaction, error) {
	return _PaymentChannel.contract.Transact(opts, "openWithAuthorization", payer, payee, token, deposit, salt, authorizedSigner, validAfter, validBefore, signature)
}

// OpenWithAuthorization is a paid mutator transaction binding the contract method 0x36d5175d.
//
// Solidity: function openWithAuthorization(address payer, address payee, address token, uint128 deposit, bytes32 salt, address authorizedSigner, uint256 validAfter, uint256 validBefore, bytes signature) returns(bytes32 channelId)
func (_PaymentChannel *PaymentChannelSession) OpenWithAuthorization(payer common.Address, payee common.Address, token common.Address, deposit *big.Int, salt [32]byte, authorizedSigner common.Address, validAfter *big.Int, validBefore *big.Int, signature []byte) (*types.Transaction, error) {
	return _PaymentChannel.Contract.OpenWithAuthorization(&_PaymentChannel.TransactOpts, payer, payee, token, deposit, salt, authorizedSigner, validAfter, validBefore, signature)
}

// OpenWithAuthorization is a paid mutator transaction binding the contract method 0x36d5175d.
//
// Solidity: function openWithAuthorization(address payer, address payee, address token, uint128 deposit, bytes32 salt, address authorizedSigner, uint256 validAfter, uint256 validBefore, bytes signature) returns(bytes32 channelId)
func (_PaymentChannel *PaymentChannelTransactorSession) OpenWithAuthorization(payer common.Address, payee common.Address, token common.Address, deposit *big.Int, salt [32]byte, authorizedSigner common.Address, validAfter *big.Int, validBefore *big.Int, signature []byte) (*types.Transaction, error) {
	return _PaymentChannel.Contract.OpenWithAuthorization(&_PaymentChannel.TransactOpts, payer, payee, token, deposit, salt, authorizedSigner, validAfter, validBefore, signature)
}

// RequestClose is a paid mutator transaction binding the contract method 0x6bf5fe6f.
//
// Solidity: function requestClose(bytes32 channelId) returns()
func (_PaymentChannel *PaymentChannelTransactor) RequestClose(opts *bind.TransactOpts, channelId [32]byte) (*types.Transaction, error) {
	return _PaymentChannel.contract.Transact(opts, "requestClose", channelId)
}

// RequestClose is a paid mutator transaction binding the contract method 0x6bf5fe6f.
//
// Solidity: function requestClose(bytes32 channelId) returns()
func (_PaymentChannel *PaymentChannelSession) RequestClose(channelId [32]byte) (*types.Transaction, error) {
	return _PaymentChannel.Contract.RequestClose(&_PaymentChannel.TransactOpts, channelId)
}

// RequestClose is a paid mutator transaction binding the contract method 0x6bf5fe6f.
//
// Solidity: function requestClose(bytes32 channelId) returns()
func (_PaymentChannel *PaymentChannelTransactorSession) RequestClose(channelId [32]byte) (*types.Transaction, error) {
	return _PaymentChannel.Contract.RequestClose(&_PaymentChannel.TransactOpts, channelId)
}

// Settle is a paid mutator transaction binding the contract method 0x516d3b88.
//
// Solidity: function settle(bytes32 channelId, uint128 cumulativeAmount, bytes signature) returns()
func (_PaymentChannel *PaymentChannelTransactor) Settle(opts *bind.TransactOpts, channelId [32]byte, cumulativeAmount *big.Int, signature []byte) (*types.Transaction, error) {
	return _PaymentChannel.contract.Transact(opts, "settle", channelId, cumulativeAmount, signature)
}

// Settle is a paid mutator transaction binding the contract method 0x516d3b88.
//
// Solidity: function settle(bytes32 channelId, uint128 cumulativeAmount, bytes signature) returns()
func (_PaymentChannel *PaymentChannelSession) Settle(channelId [32]byte, cumulativeAmount *big.Int, signature []byte) (*types.Transaction, error) {
	return _PaymentChannel.Contract.Settle(&_PaymentChannel.TransactOpts, channelId, cumulativeAmount, signature)
}

// Settle is a paid mutator transaction binding the contract method 0x516d3b88.
//
// Solidity: function settle(bytes32 channelId, uint128 cumulativeAmount, bytes signature) returns()
func (_PaymentChannel *PaymentChannelTransactorSession) Settle(channelId [32]byte, cumulativeAmount *big.Int, signature []byte) (*types.Transaction, error) {
	return _PaymentChannel.Contract.Settle(&_PaymentChannel.TransactOpts, channelId, cumulativeAmount, signature)
}

// TopUp is a paid mutator transaction binding the contract method 0x9f6f687a.
//
// Solidity: function topUp(bytes32 channelId, uint128 additionalDeposit) returns()
func (_PaymentChannel *PaymentChannelTransactor) TopUp(opts *bind.TransactOpts, channelId [32]byte, additionalDeposit *big.Int) (*types.Transaction, error) {
	return _PaymentChannel.contract.Transact(opts, "topUp", channelId, additionalDeposit)
}

// TopUp is a paid mutator transaction binding the contract method 0x9f6f687a.
//
// Solidity: function topUp(bytes32 channelId, uint128 additionalDeposit) returns()
func (_PaymentChannel *PaymentChannelSession) TopUp(channelId [32]byte, additionalDeposit *big.Int) (*types.Transaction, error) {
	return _PaymentChannel.Contract.TopUp(&_PaymentChannel.TransactOpts, channelId, additionalDeposit)
}

// TopUp is a paid mutator transaction binding the contract method 0x9f6f687a.
//
// Solidity: function topUp(bytes32 channelId, uint128 additionalDeposit) returns()
func (_PaymentChannel *PaymentChannelTransactorSession) TopUp(channelId [32]byte, additionalDeposit *big.Int) (*types.Transaction, error) {
	return _PaymentChannel.Contract.TopUp(&_PaymentChannel.TransactOpts, channelId, additionalDeposit)
}

// TopUpWithAuthorization is a paid mutator transaction binding the contract method 0xd62db928.
//
// Solidity: function topUpWithAuthorization(bytes32 channelId, uint128 additionalDeposit, bytes32 topUpSalt, uint256 validAfter, uint256 validBefore, bytes signature) returns()
func (_PaymentChannel *PaymentChannelTransactor) TopUpWithAuthorization(opts *bind.TransactOpts, channelId [32]byte, additionalDeposit *big.Int, topUpSalt [32]byte, validAfter *big.Int, validBefore *big.Int, signature []byte) (*types.Transaction, error) {
	return _PaymentChannel.contract.Transact(opts, "topUpWithAuthorization", channelId, additionalDeposit, topUpSalt, validAfter, validBefore, signature)
}

// TopUpWithAuthorization is a paid mutator transaction binding the contract method 0xd62db928.
//
// Solidity: function topUpWithAuthorization(bytes32 channelId, uint128 additionalDeposit, bytes32 topUpSalt, uint256 validAfter, uint256 validBefore, bytes signature) returns()
func (_PaymentChannel *PaymentChannelSession) TopUpWithAuthorization(channelId [32]byte, additionalDeposit *big.Int, topUpSalt [32]byte, validAfter *big.Int, validBefore *big.Int, signature []byte) (*types.Transaction, error) {
	return _PaymentChannel.Contract.TopUpWithAuthorization(&_PaymentChannel.TransactOpts, channelId, additionalDeposit, topUpSalt, validAfter, validBefore, signature)
}

// TopUpWithAuthorization is a paid mutator transaction binding the contract method 0xd62db928.
//
// Solidity: function topUpWithAuthorization(bytes32 channelId, uint128 additionalDeposit, bytes32 topUpSalt, uint256 validAfter, uint256 validBefore, bytes signature) returns()
func (_PaymentChannel *PaymentChannelTransactorSession) TopUpWithAuthorization(channelId [32]byte, additionalDeposit *big.Int, topUpSalt [32]byte, validAfter *big.Int, validBefore *big.Int, signature []byte) (*types.Transaction, error) {
	return _PaymentChannel.Contract.TopUpWithAuthorization(&_PaymentChannel.TransactOpts, channelId, additionalDeposit, topUpSalt, validAfter, validBefore, signature)
}

// Withdraw is a paid mutator transaction binding the contract method 0x8e19899e.
//
// Solidity: function withdraw(bytes32 channelId) returns()
func (_PaymentChannel *PaymentChannelTransactor) Withdraw(opts *bind.TransactOpts, channelId [32]byte) (*types.Transaction, error) {
	return _PaymentChannel.contract.Transact(opts, "withdraw", channelId)
}

// Withdraw is a paid mutator transaction binding the contract method 0x8e19899e.
//
// Solidity: function withdraw(bytes32 channelId) returns()
func (_PaymentChannel *PaymentChannelSession) Withdraw(channelId [32]byte) (*types.Transaction, error) {
	return _PaymentChannel.Contract.Withdraw(&_PaymentChannel.TransactOpts, channelId)
}

// Withdraw is a paid mutator transaction binding the contract method 0x8e19899e.
//
// Solidity: function withdraw(bytes32 channelId) returns()
func (_PaymentChannel *PaymentChannelTransactorSession) Withdraw(channelId [32]byte) (*types.Transaction, error) {
	return _PaymentChannel.Contract.Withdraw(&_PaymentChannel.TransactOpts, channelId)
}

// PaymentChannelCloseRequestedIterator is returned from FilterCloseRequested and is used to iterate over the raw logs and unpacked data for CloseRequested events raised by the PaymentChannel contract.
type PaymentChannelCloseRequestedIterator struct {
	Event *PaymentChannelCloseRequested // Event containing the contract specifics and raw log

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
func (it *PaymentChannelCloseRequestedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(PaymentChannelCloseRequested)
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
		it.Event = new(PaymentChannelCloseRequested)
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
func (it *PaymentChannelCloseRequestedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *PaymentChannelCloseRequestedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// PaymentChannelCloseRequested represents a CloseRequested event raised by the PaymentChannel contract.
type PaymentChannelCloseRequested struct {
	ChannelId [32]byte
	At        uint64
	Raw       types.Log // Blockchain specific contextual infos
}

// FilterCloseRequested is a free log retrieval operation binding the contract event 0x9fd5c1db29e4aeb4f968f62fc18602aad1cca0f99be64b456a6c4f4052d63b14.
//
// Solidity: event CloseRequested(bytes32 indexed channelId, uint64 at)
func (_PaymentChannel *PaymentChannelFilterer) FilterCloseRequested(opts *bind.FilterOpts, channelId [][32]byte) (*PaymentChannelCloseRequestedIterator, error) {

	var channelIdRule []interface{}
	for _, channelIdItem := range channelId {
		channelIdRule = append(channelIdRule, channelIdItem)
	}

	logs, sub, err := _PaymentChannel.contract.FilterLogs(opts, "CloseRequested", channelIdRule)
	if err != nil {
		return nil, err
	}
	return &PaymentChannelCloseRequestedIterator{contract: _PaymentChannel.contract, event: "CloseRequested", logs: logs, sub: sub}, nil
}

// WatchCloseRequested is a free log subscription operation binding the contract event 0x9fd5c1db29e4aeb4f968f62fc18602aad1cca0f99be64b456a6c4f4052d63b14.
//
// Solidity: event CloseRequested(bytes32 indexed channelId, uint64 at)
func (_PaymentChannel *PaymentChannelFilterer) WatchCloseRequested(opts *bind.WatchOpts, sink chan<- *PaymentChannelCloseRequested, channelId [][32]byte) (event.Subscription, error) {

	var channelIdRule []interface{}
	for _, channelIdItem := range channelId {
		channelIdRule = append(channelIdRule, channelIdItem)
	}

	logs, sub, err := _PaymentChannel.contract.WatchLogs(opts, "CloseRequested", channelIdRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(PaymentChannelCloseRequested)
				if err := _PaymentChannel.contract.UnpackLog(event, "CloseRequested", log); err != nil {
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

// ParseCloseRequested is a log parse operation binding the contract event 0x9fd5c1db29e4aeb4f968f62fc18602aad1cca0f99be64b456a6c4f4052d63b14.
//
// Solidity: event CloseRequested(bytes32 indexed channelId, uint64 at)
func (_PaymentChannel *PaymentChannelFilterer) ParseCloseRequested(log types.Log) (*PaymentChannelCloseRequested, error) {
	event := new(PaymentChannelCloseRequested)
	if err := _PaymentChannel.contract.UnpackLog(event, "CloseRequested", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// PaymentChannelClosedIterator is returned from FilterClosed and is used to iterate over the raw logs and unpacked data for Closed events raised by the PaymentChannel contract.
type PaymentChannelClosedIterator struct {
	Event *PaymentChannelClosed // Event containing the contract specifics and raw log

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
func (it *PaymentChannelClosedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(PaymentChannelClosed)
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
		it.Event = new(PaymentChannelClosed)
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
func (it *PaymentChannelClosedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *PaymentChannelClosedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// PaymentChannelClosed represents a Closed event raised by the PaymentChannel contract.
type PaymentChannelClosed struct {
	ChannelId [32]byte
	Settled   *big.Int
	Refunded  *big.Int
	Raw       types.Log // Blockchain specific contextual infos
}

// FilterClosed is a free log retrieval operation binding the contract event 0x235168593e6cd0e7c04fc0a67c602a1c900c24b12bf5e9f3c62e22f0ca9c29a8.
//
// Solidity: event Closed(bytes32 indexed channelId, uint128 settled, uint128 refunded)
func (_PaymentChannel *PaymentChannelFilterer) FilterClosed(opts *bind.FilterOpts, channelId [][32]byte) (*PaymentChannelClosedIterator, error) {

	var channelIdRule []interface{}
	for _, channelIdItem := range channelId {
		channelIdRule = append(channelIdRule, channelIdItem)
	}

	logs, sub, err := _PaymentChannel.contract.FilterLogs(opts, "Closed", channelIdRule)
	if err != nil {
		return nil, err
	}
	return &PaymentChannelClosedIterator{contract: _PaymentChannel.contract, event: "Closed", logs: logs, sub: sub}, nil
}

// WatchClosed is a free log subscription operation binding the contract event 0x235168593e6cd0e7c04fc0a67c602a1c900c24b12bf5e9f3c62e22f0ca9c29a8.
//
// Solidity: event Closed(bytes32 indexed channelId, uint128 settled, uint128 refunded)
func (_PaymentChannel *PaymentChannelFilterer) WatchClosed(opts *bind.WatchOpts, sink chan<- *PaymentChannelClosed, channelId [][32]byte) (event.Subscription, error) {

	var channelIdRule []interface{}
	for _, channelIdItem := range channelId {
		channelIdRule = append(channelIdRule, channelIdItem)
	}

	logs, sub, err := _PaymentChannel.contract.WatchLogs(opts, "Closed", channelIdRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(PaymentChannelClosed)
				if err := _PaymentChannel.contract.UnpackLog(event, "Closed", log); err != nil {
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

// ParseClosed is a log parse operation binding the contract event 0x235168593e6cd0e7c04fc0a67c602a1c900c24b12bf5e9f3c62e22f0ca9c29a8.
//
// Solidity: event Closed(bytes32 indexed channelId, uint128 settled, uint128 refunded)
func (_PaymentChannel *PaymentChannelFilterer) ParseClosed(log types.Log) (*PaymentChannelClosed, error) {
	event := new(PaymentChannelClosed)
	if err := _PaymentChannel.contract.UnpackLog(event, "Closed", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// PaymentChannelEIP712DomainChangedIterator is returned from FilterEIP712DomainChanged and is used to iterate over the raw logs and unpacked data for EIP712DomainChanged events raised by the PaymentChannel contract.
type PaymentChannelEIP712DomainChangedIterator struct {
	Event *PaymentChannelEIP712DomainChanged // Event containing the contract specifics and raw log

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
func (it *PaymentChannelEIP712DomainChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(PaymentChannelEIP712DomainChanged)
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
		it.Event = new(PaymentChannelEIP712DomainChanged)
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
func (it *PaymentChannelEIP712DomainChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *PaymentChannelEIP712DomainChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// PaymentChannelEIP712DomainChanged represents a EIP712DomainChanged event raised by the PaymentChannel contract.
type PaymentChannelEIP712DomainChanged struct {
	Raw types.Log // Blockchain specific contextual infos
}

// FilterEIP712DomainChanged is a free log retrieval operation binding the contract event 0x0a6387c9ea3628b88a633bb4f3b151770f70085117a15f9bf3787cda53f13d31.
//
// Solidity: event EIP712DomainChanged()
func (_PaymentChannel *PaymentChannelFilterer) FilterEIP712DomainChanged(opts *bind.FilterOpts) (*PaymentChannelEIP712DomainChangedIterator, error) {

	logs, sub, err := _PaymentChannel.contract.FilterLogs(opts, "EIP712DomainChanged")
	if err != nil {
		return nil, err
	}
	return &PaymentChannelEIP712DomainChangedIterator{contract: _PaymentChannel.contract, event: "EIP712DomainChanged", logs: logs, sub: sub}, nil
}

// WatchEIP712DomainChanged is a free log subscription operation binding the contract event 0x0a6387c9ea3628b88a633bb4f3b151770f70085117a15f9bf3787cda53f13d31.
//
// Solidity: event EIP712DomainChanged()
func (_PaymentChannel *PaymentChannelFilterer) WatchEIP712DomainChanged(opts *bind.WatchOpts, sink chan<- *PaymentChannelEIP712DomainChanged) (event.Subscription, error) {

	logs, sub, err := _PaymentChannel.contract.WatchLogs(opts, "EIP712DomainChanged")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(PaymentChannelEIP712DomainChanged)
				if err := _PaymentChannel.contract.UnpackLog(event, "EIP712DomainChanged", log); err != nil {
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
func (_PaymentChannel *PaymentChannelFilterer) ParseEIP712DomainChanged(log types.Log) (*PaymentChannelEIP712DomainChanged, error) {
	event := new(PaymentChannelEIP712DomainChanged)
	if err := _PaymentChannel.contract.UnpackLog(event, "EIP712DomainChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// PaymentChannelOpenedIterator is returned from FilterOpened and is used to iterate over the raw logs and unpacked data for Opened events raised by the PaymentChannel contract.
type PaymentChannelOpenedIterator struct {
	Event *PaymentChannelOpened // Event containing the contract specifics and raw log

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
func (it *PaymentChannelOpenedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(PaymentChannelOpened)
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
		it.Event = new(PaymentChannelOpened)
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
func (it *PaymentChannelOpenedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *PaymentChannelOpenedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// PaymentChannelOpened represents a Opened event raised by the PaymentChannel contract.
type PaymentChannelOpened struct {
	ChannelId        [32]byte
	Payer            common.Address
	Payee            common.Address
	Token            common.Address
	AuthorizedSigner common.Address
	Deposit          *big.Int
	Salt             [32]byte
	Raw              types.Log // Blockchain specific contextual infos
}

// FilterOpened is a free log retrieval operation binding the contract event 0x84baad9100f1d4abdf52cb7be5395991d630ba7005d3207d9f5caccac3e6a35e.
//
// Solidity: event Opened(bytes32 indexed channelId, address indexed payer, address indexed payee, address token, address authorizedSigner, uint128 deposit, bytes32 salt)
func (_PaymentChannel *PaymentChannelFilterer) FilterOpened(opts *bind.FilterOpts, channelId [][32]byte, payer []common.Address, payee []common.Address) (*PaymentChannelOpenedIterator, error) {

	var channelIdRule []interface{}
	for _, channelIdItem := range channelId {
		channelIdRule = append(channelIdRule, channelIdItem)
	}
	var payerRule []interface{}
	for _, payerItem := range payer {
		payerRule = append(payerRule, payerItem)
	}
	var payeeRule []interface{}
	for _, payeeItem := range payee {
		payeeRule = append(payeeRule, payeeItem)
	}

	logs, sub, err := _PaymentChannel.contract.FilterLogs(opts, "Opened", channelIdRule, payerRule, payeeRule)
	if err != nil {
		return nil, err
	}
	return &PaymentChannelOpenedIterator{contract: _PaymentChannel.contract, event: "Opened", logs: logs, sub: sub}, nil
}

// WatchOpened is a free log subscription operation binding the contract event 0x84baad9100f1d4abdf52cb7be5395991d630ba7005d3207d9f5caccac3e6a35e.
//
// Solidity: event Opened(bytes32 indexed channelId, address indexed payer, address indexed payee, address token, address authorizedSigner, uint128 deposit, bytes32 salt)
func (_PaymentChannel *PaymentChannelFilterer) WatchOpened(opts *bind.WatchOpts, sink chan<- *PaymentChannelOpened, channelId [][32]byte, payer []common.Address, payee []common.Address) (event.Subscription, error) {

	var channelIdRule []interface{}
	for _, channelIdItem := range channelId {
		channelIdRule = append(channelIdRule, channelIdItem)
	}
	var payerRule []interface{}
	for _, payerItem := range payer {
		payerRule = append(payerRule, payerItem)
	}
	var payeeRule []interface{}
	for _, payeeItem := range payee {
		payeeRule = append(payeeRule, payeeItem)
	}

	logs, sub, err := _PaymentChannel.contract.WatchLogs(opts, "Opened", channelIdRule, payerRule, payeeRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(PaymentChannelOpened)
				if err := _PaymentChannel.contract.UnpackLog(event, "Opened", log); err != nil {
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

// ParseOpened is a log parse operation binding the contract event 0x84baad9100f1d4abdf52cb7be5395991d630ba7005d3207d9f5caccac3e6a35e.
//
// Solidity: event Opened(bytes32 indexed channelId, address indexed payer, address indexed payee, address token, address authorizedSigner, uint128 deposit, bytes32 salt)
func (_PaymentChannel *PaymentChannelFilterer) ParseOpened(log types.Log) (*PaymentChannelOpened, error) {
	event := new(PaymentChannelOpened)
	if err := _PaymentChannel.contract.UnpackLog(event, "Opened", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// PaymentChannelSettledIterator is returned from FilterSettled and is used to iterate over the raw logs and unpacked data for Settled events raised by the PaymentChannel contract.
type PaymentChannelSettledIterator struct {
	Event *PaymentChannelSettled // Event containing the contract specifics and raw log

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
func (it *PaymentChannelSettledIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(PaymentChannelSettled)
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
		it.Event = new(PaymentChannelSettled)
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
func (it *PaymentChannelSettledIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *PaymentChannelSettledIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// PaymentChannelSettled represents a Settled event raised by the PaymentChannel contract.
type PaymentChannelSettled struct {
	ChannelId        [32]byte
	CumulativeAmount *big.Int
	Delta            *big.Int
	Raw              types.Log // Blockchain specific contextual infos
}

// FilterSettled is a free log retrieval operation binding the contract event 0x10547c28612a0d013e2eb7fc188b775c280cfa2327d943c730f1ba4d2f55b4e9.
//
// Solidity: event Settled(bytes32 indexed channelId, uint128 cumulativeAmount, uint128 delta)
func (_PaymentChannel *PaymentChannelFilterer) FilterSettled(opts *bind.FilterOpts, channelId [][32]byte) (*PaymentChannelSettledIterator, error) {

	var channelIdRule []interface{}
	for _, channelIdItem := range channelId {
		channelIdRule = append(channelIdRule, channelIdItem)
	}

	logs, sub, err := _PaymentChannel.contract.FilterLogs(opts, "Settled", channelIdRule)
	if err != nil {
		return nil, err
	}
	return &PaymentChannelSettledIterator{contract: _PaymentChannel.contract, event: "Settled", logs: logs, sub: sub}, nil
}

// WatchSettled is a free log subscription operation binding the contract event 0x10547c28612a0d013e2eb7fc188b775c280cfa2327d943c730f1ba4d2f55b4e9.
//
// Solidity: event Settled(bytes32 indexed channelId, uint128 cumulativeAmount, uint128 delta)
func (_PaymentChannel *PaymentChannelFilterer) WatchSettled(opts *bind.WatchOpts, sink chan<- *PaymentChannelSettled, channelId [][32]byte) (event.Subscription, error) {

	var channelIdRule []interface{}
	for _, channelIdItem := range channelId {
		channelIdRule = append(channelIdRule, channelIdItem)
	}

	logs, sub, err := _PaymentChannel.contract.WatchLogs(opts, "Settled", channelIdRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(PaymentChannelSettled)
				if err := _PaymentChannel.contract.UnpackLog(event, "Settled", log); err != nil {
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

// ParseSettled is a log parse operation binding the contract event 0x10547c28612a0d013e2eb7fc188b775c280cfa2327d943c730f1ba4d2f55b4e9.
//
// Solidity: event Settled(bytes32 indexed channelId, uint128 cumulativeAmount, uint128 delta)
func (_PaymentChannel *PaymentChannelFilterer) ParseSettled(log types.Log) (*PaymentChannelSettled, error) {
	event := new(PaymentChannelSettled)
	if err := _PaymentChannel.contract.UnpackLog(event, "Settled", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// PaymentChannelToppedUpIterator is returned from FilterToppedUp and is used to iterate over the raw logs and unpacked data for ToppedUp events raised by the PaymentChannel contract.
type PaymentChannelToppedUpIterator struct {
	Event *PaymentChannelToppedUp // Event containing the contract specifics and raw log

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
func (it *PaymentChannelToppedUpIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(PaymentChannelToppedUp)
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
		it.Event = new(PaymentChannelToppedUp)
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
func (it *PaymentChannelToppedUpIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *PaymentChannelToppedUpIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// PaymentChannelToppedUp represents a ToppedUp event raised by the PaymentChannel contract.
type PaymentChannelToppedUp struct {
	ChannelId         [32]byte
	AdditionalDeposit *big.Int
	NewDeposit        *big.Int
	Raw               types.Log // Blockchain specific contextual infos
}

// FilterToppedUp is a free log retrieval operation binding the contract event 0x618ca7dc15aafc2ad86ffeb49cee3537543216259d1e509e00e9c9c0b0a57a98.
//
// Solidity: event ToppedUp(bytes32 indexed channelId, uint128 additionalDeposit, uint128 newDeposit)
func (_PaymentChannel *PaymentChannelFilterer) FilterToppedUp(opts *bind.FilterOpts, channelId [][32]byte) (*PaymentChannelToppedUpIterator, error) {

	var channelIdRule []interface{}
	for _, channelIdItem := range channelId {
		channelIdRule = append(channelIdRule, channelIdItem)
	}

	logs, sub, err := _PaymentChannel.contract.FilterLogs(opts, "ToppedUp", channelIdRule)
	if err != nil {
		return nil, err
	}
	return &PaymentChannelToppedUpIterator{contract: _PaymentChannel.contract, event: "ToppedUp", logs: logs, sub: sub}, nil
}

// WatchToppedUp is a free log subscription operation binding the contract event 0x618ca7dc15aafc2ad86ffeb49cee3537543216259d1e509e00e9c9c0b0a57a98.
//
// Solidity: event ToppedUp(bytes32 indexed channelId, uint128 additionalDeposit, uint128 newDeposit)
func (_PaymentChannel *PaymentChannelFilterer) WatchToppedUp(opts *bind.WatchOpts, sink chan<- *PaymentChannelToppedUp, channelId [][32]byte) (event.Subscription, error) {

	var channelIdRule []interface{}
	for _, channelIdItem := range channelId {
		channelIdRule = append(channelIdRule, channelIdItem)
	}

	logs, sub, err := _PaymentChannel.contract.WatchLogs(opts, "ToppedUp", channelIdRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(PaymentChannelToppedUp)
				if err := _PaymentChannel.contract.UnpackLog(event, "ToppedUp", log); err != nil {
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

// ParseToppedUp is a log parse operation binding the contract event 0x618ca7dc15aafc2ad86ffeb49cee3537543216259d1e509e00e9c9c0b0a57a98.
//
// Solidity: event ToppedUp(bytes32 indexed channelId, uint128 additionalDeposit, uint128 newDeposit)
func (_PaymentChannel *PaymentChannelFilterer) ParseToppedUp(log types.Log) (*PaymentChannelToppedUp, error) {
	event := new(PaymentChannelToppedUp)
	if err := _PaymentChannel.contract.UnpackLog(event, "ToppedUp", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}
