// Code generated - DO NOT EDIT.
// This file is a generated binding and any manual changes will be lost.

package testbind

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

// MockTUSD8MetaData contains all meta data concerning the MockTUSD8 contract.
var MockTUSD8MetaData = &bind.MetaData{
	ABI: "[{\"type\":\"constructor\",\"inputs\":[{\"name\":\"minter_\",\"type\":\"address\",\"internalType\":\"address\"}],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"DOMAIN_SEPARATOR\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"RECEIVE_WITH_AUTHORIZATION_TYPEHASH\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"TRANSFER_WITH_AUTHORIZATION_TYPEHASH\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"allowance\",\"inputs\":[{\"name\":\"owner\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"spender\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[{\"name\":\"\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"approve\",\"inputs\":[{\"name\":\"spender\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"value\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"authorizationState\",\"inputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"balanceOf\",\"inputs\":[{\"name\":\"account\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[{\"name\":\"\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"decimals\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"uint8\",\"internalType\":\"uint8\"}],\"stateMutability\":\"pure\"},{\"type\":\"function\",\"name\":\"eip712Domain\",\"inputs\":[],\"outputs\":[{\"name\":\"fields\",\"type\":\"bytes1\",\"internalType\":\"bytes1\"},{\"name\":\"name\",\"type\":\"string\",\"internalType\":\"string\"},{\"name\":\"version\",\"type\":\"string\",\"internalType\":\"string\"},{\"name\":\"chainId\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"verifyingContract\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"salt\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"extensions\",\"type\":\"uint256[]\",\"internalType\":\"uint256[]\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"mint\",\"inputs\":[{\"name\":\"to\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"amount\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"minter\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"address\",\"internalType\":\"address\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"name\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"string\",\"internalType\":\"string\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"receiveWithAuthorization\",\"inputs\":[{\"name\":\"from\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"to\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"value\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"validAfter\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"validBefore\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"nonce\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"signature\",\"type\":\"bytes\",\"internalType\":\"bytes\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"receiveWithAuthorization\",\"inputs\":[{\"name\":\"from\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"to\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"value\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"validAfter\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"validBefore\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"nonce\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"v\",\"type\":\"uint8\",\"internalType\":\"uint8\"},{\"name\":\"r\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"s\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"symbol\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"string\",\"internalType\":\"string\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"totalSupply\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"transfer\",\"inputs\":[{\"name\":\"to\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"value\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"transferFrom\",\"inputs\":[{\"name\":\"from\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"to\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"value\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"outputs\":[{\"name\":\"\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"transferWithAuthorization\",\"inputs\":[{\"name\":\"from\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"to\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"value\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"validAfter\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"validBefore\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"nonce\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"signature\",\"type\":\"bytes\",\"internalType\":\"bytes\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"transferWithAuthorization\",\"inputs\":[{\"name\":\"from\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"to\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"value\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"validAfter\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"validBefore\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"nonce\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"v\",\"type\":\"uint8\",\"internalType\":\"uint8\"},{\"name\":\"r\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"s\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"}],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"version\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"string\",\"internalType\":\"string\"}],\"stateMutability\":\"pure\"},{\"type\":\"event\",\"name\":\"Approval\",\"inputs\":[{\"name\":\"owner\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"spender\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"value\",\"type\":\"uint256\",\"indexed\":false,\"internalType\":\"uint256\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"AuthorizationUsed\",\"inputs\":[{\"name\":\"authorizer\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"nonce\",\"type\":\"bytes32\",\"indexed\":true,\"internalType\":\"bytes32\"}],\"anonymous\":false},{\"type\":\"event\",\"name\":\"EIP712DomainChanged\",\"inputs\":[],\"anonymous\":false},{\"type\":\"event\",\"name\":\"Transfer\",\"inputs\":[{\"name\":\"from\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"to\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"value\",\"type\":\"uint256\",\"indexed\":false,\"internalType\":\"uint256\"}],\"anonymous\":false},{\"type\":\"error\",\"name\":\"AuthAlreadyUsed\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"AuthExpired\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"AuthNotYetValid\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"CallerNotPayee\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ERC20InsufficientAllowance\",\"inputs\":[{\"name\":\"spender\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"allowance\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"needed\",\"type\":\"uint256\",\"internalType\":\"uint256\"}]},{\"type\":\"error\",\"name\":\"ERC20InsufficientBalance\",\"inputs\":[{\"name\":\"sender\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"balance\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"needed\",\"type\":\"uint256\",\"internalType\":\"uint256\"}]},{\"type\":\"error\",\"name\":\"ERC20InvalidApprover\",\"inputs\":[{\"name\":\"approver\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"ERC20InvalidReceiver\",\"inputs\":[{\"name\":\"receiver\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"ERC20InvalidSender\",\"inputs\":[{\"name\":\"sender\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"ERC20InvalidSpender\",\"inputs\":[{\"name\":\"spender\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"InvalidShortString\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"InvalidSignature\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"NotMinter\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"StringTooLong\",\"inputs\":[{\"name\":\"str\",\"type\":\"string\",\"internalType\":\"string\"}]}]",
	Bin: "0x610180604052348015610010575f5ffd5b5060405161179738038061179783398101604081905261002f916101fd565b604051806040016040528060058152602001640e8aaa688760db1b815250604051806040016040528060018152602001601960f91b815250604051806040016040528060058152602001640e8aaa688760db1b815250604051806040016040528060058152602001640e8aaa688760db1b81525081600390816100b291906102c2565b5060046100bf82826102c2565b506100cf91508390506005610185565b610120526100de816006610185565b61014052815160208084019190912060e052815190820120610100524660a05261016a60e05161010051604080517f8b73c3c69bb8fe3d512ecc4cf759cc79239f7b179b0ffacaa9a75d522b39400f60208201529081019290925260608201524660808201523060a08201525f9060c00160405160208183030381529060405280519060200120905090565b60805250503060c0526001600160a01b0316610160526103ea565b5f6020835110156101a057610199836101b7565b90506101b1565b816101ab84826102c2565b5060ff90505b92915050565b5f5f829050601f815111156101ea578260405163305a27a960e01b81526004016101e1919061037c565b60405180910390fd5b80516101f5826103c7565b179392505050565b5f6020828403121561020d575f5ffd5b81516001600160a01b0381168114610223575f5ffd5b9392505050565b634e487b7160e01b5f52604160045260245ffd5b600181811c9082168061025257607f821691505b60208210810361027057634e487b7160e01b5f52602260045260245ffd5b50919050565b601f8211156102bd57805f5260205f20601f840160051c8101602085101561029b5750805b601f840160051c820191505b818110156102ba575f81556001016102a7565b50505b505050565b81516001600160401b038111156102db576102db61022a565b6102ef816102e9845461023e565b84610276565b6020601f821160018114610321575f831561030a5750848201515b5f19600385901b1c1916600184901b1784556102ba565b5f84815260208120601f198516915b828110156103505787850151825560209485019460019092019101610330565b508482101561036d57868401515f19600387901b60f8161c191681555b50505050600190811b01905550565b602081525f82518060208401525f5b818110156103a8576020818601810151604086840101520161038b565b505f604082850101526040601f19601f83011684010191505092915050565b80516020808301519190811015610270575f1960209190910360031b1b16919050565b60805160a05160c05160e0516101005161012051610140516101605161134b61044c5f395f8181610159015261046601525f6109a501525f61097801525f6108ed01525f6108c501525f61082001525f61084a01525f610874015261134b5ff3fe608060405234801561000f575f5ffd5b5060043610610132575f3560e01c80637f2eecc3116100b4578063a9059cbb11610079578063a9059cbb146102d0578063cf092995146102e3578063dd62ed3e146102f6578063e3ee160e1461032e578063e94a010214610341578063ef55bec61461036e575f5ffd5b80637f2eecc31461024c57806384b0196e1461027357806388b7ab631461028e57806395d89b41146102a1578063a0cc6a68146102a9575f5ffd5b8063313ce567116100fa578063313ce567146101db5780633644e515146101ea57806340c10f19146101f257806354fd4d501461020757806370a0823114610224575f5ffd5b806306fdde03146101365780630754617214610154578063095ea7b31461019357806318160ddd146101b657806323b872dd146101c8575b5f5ffd5b61013e610381565b60405161014b9190611000565b60405180910390f35b61017b7f000000000000000000000000000000000000000000000000000000000000000081565b6040516001600160a01b03909116815260200161014b565b6101a66101a1366004611034565b610411565b604051901515815260200161014b565b6002545b60405190815260200161014b565b6101a66101d636600461105c565b61042a565b6040516006815260200161014b565b6101ba61044d565b610205610200366004611034565b61045b565b005b6040805180820190915260018152601960f91b602082015261013e565b6101ba610232366004611096565b6001600160a01b03165f9081526020819052604090205490565b6101ba7fd099cc98ef71107a616c4f0f941f04c322d8e254fe26b3c6668db87aae413de881565b61027b6104b2565b60405161014b97969594939291906110af565b61020561029c366004611145565b6104f4565b61013e610597565b6101ba7f7c7c6cdb67a18743f49ec6fa9b35f50d52ed05cbed4cc592e13b44501c1a226781565b6101a66102de366004611034565b6105a6565b6102056102f1366004611145565b6105b3565b6101ba6103043660046111f7565b6001600160a01b039182165f90815260016020908152604080832093909416825291909152205490565b61020561033c366004611228565b610618565b6101a661034f366004611034565b600760209081525f928352604080842090915290825290205460ff1681565b61020561037c366004611228565b61069f565b606060038054610390906112aa565b80601f01602080910402602001604051908101604052809291908181526020018280546103bc906112aa565b80156104075780601f106103de57610100808354040283529160200191610407565b820191905f5260205f20905b8154815290600101906020018083116103ea57829003601f168201915b5050505050905090565b5f3361041e818585610725565b60019150505b92915050565b5f33610437858285610737565b6104428585856107b7565b506001949350505050565b5f610456610814565b905090565b336001600160a01b037f000000000000000000000000000000000000000000000000000000000000000016146104a457604051633e34a41b60e21b815260040160405180910390fd5b6104ae828261093d565b5050565b5f6060805f5f5f60606104c3610971565b6104cb61099e565b604080515f80825260208201909252600f60f81b9b939a50919850469750309650945092509050565b336001600160a01b0388161461051d57604051630476d41960e01b815260040160405180910390fd5b6105827fd099cc98ef71107a616c4f0f941f04c322d8e254fe26b3c6668db87aae413de889898989898989898080601f0160208091040260200160405190810160405280939291908181526020018383808284375f920191909152506109cb92505050565b61058d8888886107b7565b5050505050505050565b606060048054610390906112aa565b5f3361041e8185856107b7565b6105827f7c7c6cdb67a18743f49ec6fa9b35f50d52ed05cbed4cc592e13b44501c1a226789898989898989898080601f0160208091040260200160405190810160405280939291908181526020018383808284375f920191909152506109cb92505050565b6106897f7c7c6cdb67a18743f49ec6fa9b35f50d52ed05cbed4cc592e13b44501c1a22678a8a8a8a8a8a89898c60405160200161067593929190928352602083019190915260f81b6001600160f81b031916604082015260410190565b6040516020818303038152906040526109cb565b6106948989896107b7565b505050505050505050565b336001600160a01b038916146106c857604051630476d41960e01b815260040160405180910390fd5b6106897fd099cc98ef71107a616c4f0f941f04c322d8e254fe26b3c6668db87aae413de88a8a8a8a8a8a89898c60405160200161067593929190928352602083019190915260f81b6001600160f81b031916604082015260410190565b6107328383836001610b7b565b505050565b6001600160a01b038381165f908152600160209081526040808320938616835292905220545f1981146107b157818110156107a357604051637dc7a0d960e11b81526001600160a01b038416600482015260248101829052604481018390526064015b60405180910390fd5b6107b184848484035f610b7b565b50505050565b6001600160a01b0383166107e057604051634b637e8f60e11b81525f600482015260240161079a565b6001600160a01b0382166108095760405163ec442f0560e01b81525f600482015260240161079a565b610732838383610c4d565b5f306001600160a01b037f00000000000000000000000000000000000000000000000000000000000000001614801561086c57507f000000000000000000000000000000000000000000000000000000000000000046145b1561089657507f000000000000000000000000000000000000000000000000000000000000000090565b610456604080517f8b73c3c69bb8fe3d512ecc4cf759cc79239f7b179b0ffacaa9a75d522b39400f60208201527f0000000000000000000000000000000000000000000000000000000000000000918101919091527f000000000000000000000000000000000000000000000000000000000000000060608201524660808201523060a08201525f9060c00160405160208183030381529060405280519060200120905090565b6001600160a01b0382166109665760405163ec442f0560e01b81525f600482015260240161079a565b6104ae5f8383610c4d565b60606104567f00000000000000000000000000000000000000000000000000000000000000006005610d73565b60606104567f00000000000000000000000000000000000000000000000000000000000000006006610d73565b8342116109eb57604051636d2675bb60e01b815260040160405180910390fd5b824210610a0b5760405163a4c9136760e01b815260040160405180910390fd5b6001600160a01b0387165f90815260076020908152604080832085845290915290205460ff1615610a4f5760405163ae6a662560e01b815260040160405180910390fd5b60408051602081018a90526001600160a01b03808a169282019290925290871660608201526080810186905260a0810185905260c0810184905260e081018390525f90610ab5906101000160405160208183030381529060405280519060200120610e1c565b90505f5f610ac38385610e48565b5090925090505f816003811115610adc57610adc6112e2565b141580610afb5750896001600160a01b0316826001600160a01b031614155b15610b1957604051638baa579f60e01b815260040160405180910390fd5b6001600160a01b038a165f818152600760209081526040808320898452909152808220805460ff19166001179055518792917f98de503528ee59b575ef0c0a2576a82497bfc029a5685b209e9ec333479b10a591a35050505050505050505050565b6001600160a01b038416610ba45760405163e602df0560e01b81525f600482015260240161079a565b6001600160a01b038316610bcd57604051634a1406b160e11b81525f600482015260240161079a565b6001600160a01b038085165f90815260016020908152604080832093871683529290522082905580156107b157826001600160a01b0316846001600160a01b03167f8c5be1e5ebec7d5bd14f71427d1e84f3dd0314c0f7b2291e5b200ac8c7c3b92584604051610c3f91815260200190565b60405180910390a350505050565b6001600160a01b038316610c77578060025f828254610c6c91906112f6565b90915550610ce79050565b6001600160a01b0383165f9081526020819052604090205481811015610cc95760405163391434e360e21b81526001600160a01b0385166004820152602481018290526044810183905260640161079a565b6001600160a01b0384165f9081526020819052604090209082900390555b6001600160a01b038216610d0357600280548290039055610d21565b6001600160a01b0382165f9081526020819052604090208054820190555b816001600160a01b0316836001600160a01b03167fddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef83604051610d6691815260200190565b60405180910390a3505050565b606060ff8314610d8d57610d8683610e91565b9050610424565b818054610d99906112aa565b80601f0160208091040260200160405190810160405280929190818152602001828054610dc5906112aa565b8015610e105780601f10610de757610100808354040283529160200191610e10565b820191905f5260205f20905b815481529060010190602001808311610df357829003601f168201915b50505050509050610424565b5f610424610e28610814565b8360405161190160f01b8152600281019290925260228201526042902090565b5f5f5f8351604103610e7f576020840151604085015160608601515f1a610e7188828585610ece565b955095509550505050610e8a565b505081515f91506002905b9250925092565b60605f610e9d83610f96565b6040805160208082528183019092529192505f91906020820181803683375050509182525060208101929092525090565b5f80807f7fffffffffffffffffffffffffffffff5d576e7357a4501ddfe92f46681b20a0841115610f0757505f91506003905082610f8c565b604080515f808252602082018084528a905260ff891692820192909252606081018790526080810186905260019060a0016020604051602081039080840390855afa158015610f58573d5f5f3e3d5ffd5b5050604051601f1901519150506001600160a01b038116610f8357505f925060019150829050610f8c565b92505f91508190505b9450945094915050565b5f60ff8216601f81111561042457604051632cd44ac360e21b815260040160405180910390fd5b5f81518084525f5b81811015610fe157602081850181015186830182015201610fc5565b505f602082860101526020601f19601f83011685010191505092915050565b602081525f6110126020830184610fbd565b9392505050565b80356001600160a01b038116811461102f575f5ffd5b919050565b5f5f60408385031215611045575f5ffd5b61104e83611019565b946020939093013593505050565b5f5f5f6060848603121561106e575f5ffd5b61107784611019565b925061108560208501611019565b929592945050506040919091013590565b5f602082840312156110a6575f5ffd5b61101282611019565b60ff60f81b8816815260e060208201525f6110cd60e0830189610fbd565b82810360408401526110df8189610fbd565b606084018890526001600160a01b038716608085015260a0840186905283810360c0850152845180825260208087019350909101905f5b81811015611134578351835260209384019390920191600101611116565b50909b9a5050505050505050505050565b5f5f5f5f5f5f5f5f60e0898b03121561115c575f5ffd5b61116589611019565b975061117360208a01611019565b965060408901359550606089013594506080890135935060a0890135925060c089013567ffffffffffffffff8111156111aa575f5ffd5b8901601f81018b136111ba575f5ffd5b803567ffffffffffffffff8111156111d0575f5ffd5b8b60208284010111156111e1575f5ffd5b989b979a50959850939692959194602001935050565b5f5f60408385031215611208575f5ffd5b61121183611019565b915061121f60208401611019565b90509250929050565b5f5f5f5f5f5f5f5f5f6101208a8c031215611241575f5ffd5b61124a8a611019565b985061125860208b01611019565b975060408a0135965060608a0135955060808a0135945060a08a0135935060c08a013560ff81168114611289575f5ffd5b989b979a50959894979396929550929360e081013593506101000135919050565b600181811c908216806112be57607f821691505b6020821081036112dc57634e487b7160e01b5f52602260045260245ffd5b50919050565b634e487b7160e01b5f52602160045260245ffd5b8082018082111561042457634e487b7160e01b5f52601160045260245ffdfea264697066735822122040daee931f63a43a33e27f03903a0dda27098a74ac8b6e2efe52cf42b7784b5c64736f6c634300081c0033",
}

// MockTUSD8ABI is the input ABI used to generate the binding from.
// Deprecated: Use MockTUSD8MetaData.ABI instead.
var MockTUSD8ABI = MockTUSD8MetaData.ABI

// MockTUSD8Bin is the compiled bytecode used for deploying new contracts.
// Deprecated: Use MockTUSD8MetaData.Bin instead.
var MockTUSD8Bin = MockTUSD8MetaData.Bin

// DeployMockTUSD8 deploys a new Ethereum contract, binding an instance of MockTUSD8 to it.
func DeployMockTUSD8(auth *bind.TransactOpts, backend bind.ContractBackend, minter_ common.Address) (common.Address, *types.Transaction, *MockTUSD8, error) {
	parsed, err := MockTUSD8MetaData.GetAbi()
	if err != nil {
		return common.Address{}, nil, nil, err
	}
	if parsed == nil {
		return common.Address{}, nil, nil, errors.New("GetABI returned nil")
	}

	address, tx, contract, err := bind.DeployContract(auth, *parsed, common.FromHex(MockTUSD8Bin), backend, minter_)
	if err != nil {
		return common.Address{}, nil, nil, err
	}
	return address, tx, &MockTUSD8{MockTUSD8Caller: MockTUSD8Caller{contract: contract}, MockTUSD8Transactor: MockTUSD8Transactor{contract: contract}, MockTUSD8Filterer: MockTUSD8Filterer{contract: contract}}, nil
}

// MockTUSD8 is an auto generated Go binding around an Ethereum contract.
type MockTUSD8 struct {
	MockTUSD8Caller     // Read-only binding to the contract
	MockTUSD8Transactor // Write-only binding to the contract
	MockTUSD8Filterer   // Log filterer for contract events
}

// MockTUSD8Caller is an auto generated read-only Go binding around an Ethereum contract.
type MockTUSD8Caller struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// MockTUSD8Transactor is an auto generated write-only Go binding around an Ethereum contract.
type MockTUSD8Transactor struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// MockTUSD8Filterer is an auto generated log filtering Go binding around an Ethereum contract events.
type MockTUSD8Filterer struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// MockTUSD8Session is an auto generated Go binding around an Ethereum contract,
// with pre-set call and transact options.
type MockTUSD8Session struct {
	Contract     *MockTUSD8        // Generic contract binding to set the session for
	CallOpts     bind.CallOpts     // Call options to use throughout this session
	TransactOpts bind.TransactOpts // Transaction auth options to use throughout this session
}

// MockTUSD8CallerSession is an auto generated read-only Go binding around an Ethereum contract,
// with pre-set call options.
type MockTUSD8CallerSession struct {
	Contract *MockTUSD8Caller // Generic contract caller binding to set the session for
	CallOpts bind.CallOpts    // Call options to use throughout this session
}

// MockTUSD8TransactorSession is an auto generated write-only Go binding around an Ethereum contract,
// with pre-set transact options.
type MockTUSD8TransactorSession struct {
	Contract     *MockTUSD8Transactor // Generic contract transactor binding to set the session for
	TransactOpts bind.TransactOpts    // Transaction auth options to use throughout this session
}

// MockTUSD8Raw is an auto generated low-level Go binding around an Ethereum contract.
type MockTUSD8Raw struct {
	Contract *MockTUSD8 // Generic contract binding to access the raw methods on
}

// MockTUSD8CallerRaw is an auto generated low-level read-only Go binding around an Ethereum contract.
type MockTUSD8CallerRaw struct {
	Contract *MockTUSD8Caller // Generic read-only contract binding to access the raw methods on
}

// MockTUSD8TransactorRaw is an auto generated low-level write-only Go binding around an Ethereum contract.
type MockTUSD8TransactorRaw struct {
	Contract *MockTUSD8Transactor // Generic write-only contract binding to access the raw methods on
}

// NewMockTUSD8 creates a new instance of MockTUSD8, bound to a specific deployed contract.
func NewMockTUSD8(address common.Address, backend bind.ContractBackend) (*MockTUSD8, error) {
	contract, err := bindMockTUSD8(address, backend, backend, backend)
	if err != nil {
		return nil, err
	}
	return &MockTUSD8{MockTUSD8Caller: MockTUSD8Caller{contract: contract}, MockTUSD8Transactor: MockTUSD8Transactor{contract: contract}, MockTUSD8Filterer: MockTUSD8Filterer{contract: contract}}, nil
}

// NewMockTUSD8Caller creates a new read-only instance of MockTUSD8, bound to a specific deployed contract.
func NewMockTUSD8Caller(address common.Address, caller bind.ContractCaller) (*MockTUSD8Caller, error) {
	contract, err := bindMockTUSD8(address, caller, nil, nil)
	if err != nil {
		return nil, err
	}
	return &MockTUSD8Caller{contract: contract}, nil
}

// NewMockTUSD8Transactor creates a new write-only instance of MockTUSD8, bound to a specific deployed contract.
func NewMockTUSD8Transactor(address common.Address, transactor bind.ContractTransactor) (*MockTUSD8Transactor, error) {
	contract, err := bindMockTUSD8(address, nil, transactor, nil)
	if err != nil {
		return nil, err
	}
	return &MockTUSD8Transactor{contract: contract}, nil
}

// NewMockTUSD8Filterer creates a new log filterer instance of MockTUSD8, bound to a specific deployed contract.
func NewMockTUSD8Filterer(address common.Address, filterer bind.ContractFilterer) (*MockTUSD8Filterer, error) {
	contract, err := bindMockTUSD8(address, nil, nil, filterer)
	if err != nil {
		return nil, err
	}
	return &MockTUSD8Filterer{contract: contract}, nil
}

// bindMockTUSD8 binds a generic wrapper to an already deployed contract.
func bindMockTUSD8(address common.Address, caller bind.ContractCaller, transactor bind.ContractTransactor, filterer bind.ContractFilterer) (*bind.BoundContract, error) {
	parsed, err := MockTUSD8MetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	return bind.NewBoundContract(address, *parsed, caller, transactor, filterer), nil
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_MockTUSD8 *MockTUSD8Raw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _MockTUSD8.Contract.MockTUSD8Caller.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_MockTUSD8 *MockTUSD8Raw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _MockTUSD8.Contract.MockTUSD8Transactor.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_MockTUSD8 *MockTUSD8Raw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _MockTUSD8.Contract.MockTUSD8Transactor.contract.Transact(opts, method, params...)
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_MockTUSD8 *MockTUSD8CallerRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _MockTUSD8.Contract.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_MockTUSD8 *MockTUSD8TransactorRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _MockTUSD8.Contract.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_MockTUSD8 *MockTUSD8TransactorRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _MockTUSD8.Contract.contract.Transact(opts, method, params...)
}

// DOMAINSEPARATOR is a free data retrieval call binding the contract method 0x3644e515.
//
// Solidity: function DOMAIN_SEPARATOR() view returns(bytes32)
func (_MockTUSD8 *MockTUSD8Caller) DOMAINSEPARATOR(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _MockTUSD8.contract.Call(opts, &out, "DOMAIN_SEPARATOR")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// DOMAINSEPARATOR is a free data retrieval call binding the contract method 0x3644e515.
//
// Solidity: function DOMAIN_SEPARATOR() view returns(bytes32)
func (_MockTUSD8 *MockTUSD8Session) DOMAINSEPARATOR() ([32]byte, error) {
	return _MockTUSD8.Contract.DOMAINSEPARATOR(&_MockTUSD8.CallOpts)
}

// DOMAINSEPARATOR is a free data retrieval call binding the contract method 0x3644e515.
//
// Solidity: function DOMAIN_SEPARATOR() view returns(bytes32)
func (_MockTUSD8 *MockTUSD8CallerSession) DOMAINSEPARATOR() ([32]byte, error) {
	return _MockTUSD8.Contract.DOMAINSEPARATOR(&_MockTUSD8.CallOpts)
}

// RECEIVEWITHAUTHORIZATIONTYPEHASH is a free data retrieval call binding the contract method 0x7f2eecc3.
//
// Solidity: function RECEIVE_WITH_AUTHORIZATION_TYPEHASH() view returns(bytes32)
func (_MockTUSD8 *MockTUSD8Caller) RECEIVEWITHAUTHORIZATIONTYPEHASH(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _MockTUSD8.contract.Call(opts, &out, "RECEIVE_WITH_AUTHORIZATION_TYPEHASH")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// RECEIVEWITHAUTHORIZATIONTYPEHASH is a free data retrieval call binding the contract method 0x7f2eecc3.
//
// Solidity: function RECEIVE_WITH_AUTHORIZATION_TYPEHASH() view returns(bytes32)
func (_MockTUSD8 *MockTUSD8Session) RECEIVEWITHAUTHORIZATIONTYPEHASH() ([32]byte, error) {
	return _MockTUSD8.Contract.RECEIVEWITHAUTHORIZATIONTYPEHASH(&_MockTUSD8.CallOpts)
}

// RECEIVEWITHAUTHORIZATIONTYPEHASH is a free data retrieval call binding the contract method 0x7f2eecc3.
//
// Solidity: function RECEIVE_WITH_AUTHORIZATION_TYPEHASH() view returns(bytes32)
func (_MockTUSD8 *MockTUSD8CallerSession) RECEIVEWITHAUTHORIZATIONTYPEHASH() ([32]byte, error) {
	return _MockTUSD8.Contract.RECEIVEWITHAUTHORIZATIONTYPEHASH(&_MockTUSD8.CallOpts)
}

// TRANSFERWITHAUTHORIZATIONTYPEHASH is a free data retrieval call binding the contract method 0xa0cc6a68.
//
// Solidity: function TRANSFER_WITH_AUTHORIZATION_TYPEHASH() view returns(bytes32)
func (_MockTUSD8 *MockTUSD8Caller) TRANSFERWITHAUTHORIZATIONTYPEHASH(opts *bind.CallOpts) ([32]byte, error) {
	var out []interface{}
	err := _MockTUSD8.contract.Call(opts, &out, "TRANSFER_WITH_AUTHORIZATION_TYPEHASH")

	if err != nil {
		return *new([32]byte), err
	}

	out0 := *abi.ConvertType(out[0], new([32]byte)).(*[32]byte)

	return out0, err

}

// TRANSFERWITHAUTHORIZATIONTYPEHASH is a free data retrieval call binding the contract method 0xa0cc6a68.
//
// Solidity: function TRANSFER_WITH_AUTHORIZATION_TYPEHASH() view returns(bytes32)
func (_MockTUSD8 *MockTUSD8Session) TRANSFERWITHAUTHORIZATIONTYPEHASH() ([32]byte, error) {
	return _MockTUSD8.Contract.TRANSFERWITHAUTHORIZATIONTYPEHASH(&_MockTUSD8.CallOpts)
}

// TRANSFERWITHAUTHORIZATIONTYPEHASH is a free data retrieval call binding the contract method 0xa0cc6a68.
//
// Solidity: function TRANSFER_WITH_AUTHORIZATION_TYPEHASH() view returns(bytes32)
func (_MockTUSD8 *MockTUSD8CallerSession) TRANSFERWITHAUTHORIZATIONTYPEHASH() ([32]byte, error) {
	return _MockTUSD8.Contract.TRANSFERWITHAUTHORIZATIONTYPEHASH(&_MockTUSD8.CallOpts)
}

// Allowance is a free data retrieval call binding the contract method 0xdd62ed3e.
//
// Solidity: function allowance(address owner, address spender) view returns(uint256)
func (_MockTUSD8 *MockTUSD8Caller) Allowance(opts *bind.CallOpts, owner common.Address, spender common.Address) (*big.Int, error) {
	var out []interface{}
	err := _MockTUSD8.contract.Call(opts, &out, "allowance", owner, spender)

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// Allowance is a free data retrieval call binding the contract method 0xdd62ed3e.
//
// Solidity: function allowance(address owner, address spender) view returns(uint256)
func (_MockTUSD8 *MockTUSD8Session) Allowance(owner common.Address, spender common.Address) (*big.Int, error) {
	return _MockTUSD8.Contract.Allowance(&_MockTUSD8.CallOpts, owner, spender)
}

// Allowance is a free data retrieval call binding the contract method 0xdd62ed3e.
//
// Solidity: function allowance(address owner, address spender) view returns(uint256)
func (_MockTUSD8 *MockTUSD8CallerSession) Allowance(owner common.Address, spender common.Address) (*big.Int, error) {
	return _MockTUSD8.Contract.Allowance(&_MockTUSD8.CallOpts, owner, spender)
}

// AuthorizationState is a free data retrieval call binding the contract method 0xe94a0102.
//
// Solidity: function authorizationState(address , bytes32 ) view returns(bool)
func (_MockTUSD8 *MockTUSD8Caller) AuthorizationState(opts *bind.CallOpts, arg0 common.Address, arg1 [32]byte) (bool, error) {
	var out []interface{}
	err := _MockTUSD8.contract.Call(opts, &out, "authorizationState", arg0, arg1)

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// AuthorizationState is a free data retrieval call binding the contract method 0xe94a0102.
//
// Solidity: function authorizationState(address , bytes32 ) view returns(bool)
func (_MockTUSD8 *MockTUSD8Session) AuthorizationState(arg0 common.Address, arg1 [32]byte) (bool, error) {
	return _MockTUSD8.Contract.AuthorizationState(&_MockTUSD8.CallOpts, arg0, arg1)
}

// AuthorizationState is a free data retrieval call binding the contract method 0xe94a0102.
//
// Solidity: function authorizationState(address , bytes32 ) view returns(bool)
func (_MockTUSD8 *MockTUSD8CallerSession) AuthorizationState(arg0 common.Address, arg1 [32]byte) (bool, error) {
	return _MockTUSD8.Contract.AuthorizationState(&_MockTUSD8.CallOpts, arg0, arg1)
}

// BalanceOf is a free data retrieval call binding the contract method 0x70a08231.
//
// Solidity: function balanceOf(address account) view returns(uint256)
func (_MockTUSD8 *MockTUSD8Caller) BalanceOf(opts *bind.CallOpts, account common.Address) (*big.Int, error) {
	var out []interface{}
	err := _MockTUSD8.contract.Call(opts, &out, "balanceOf", account)

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// BalanceOf is a free data retrieval call binding the contract method 0x70a08231.
//
// Solidity: function balanceOf(address account) view returns(uint256)
func (_MockTUSD8 *MockTUSD8Session) BalanceOf(account common.Address) (*big.Int, error) {
	return _MockTUSD8.Contract.BalanceOf(&_MockTUSD8.CallOpts, account)
}

// BalanceOf is a free data retrieval call binding the contract method 0x70a08231.
//
// Solidity: function balanceOf(address account) view returns(uint256)
func (_MockTUSD8 *MockTUSD8CallerSession) BalanceOf(account common.Address) (*big.Int, error) {
	return _MockTUSD8.Contract.BalanceOf(&_MockTUSD8.CallOpts, account)
}

// Decimals is a free data retrieval call binding the contract method 0x313ce567.
//
// Solidity: function decimals() pure returns(uint8)
func (_MockTUSD8 *MockTUSD8Caller) Decimals(opts *bind.CallOpts) (uint8, error) {
	var out []interface{}
	err := _MockTUSD8.contract.Call(opts, &out, "decimals")

	if err != nil {
		return *new(uint8), err
	}

	out0 := *abi.ConvertType(out[0], new(uint8)).(*uint8)

	return out0, err

}

// Decimals is a free data retrieval call binding the contract method 0x313ce567.
//
// Solidity: function decimals() pure returns(uint8)
func (_MockTUSD8 *MockTUSD8Session) Decimals() (uint8, error) {
	return _MockTUSD8.Contract.Decimals(&_MockTUSD8.CallOpts)
}

// Decimals is a free data retrieval call binding the contract method 0x313ce567.
//
// Solidity: function decimals() pure returns(uint8)
func (_MockTUSD8 *MockTUSD8CallerSession) Decimals() (uint8, error) {
	return _MockTUSD8.Contract.Decimals(&_MockTUSD8.CallOpts)
}

// Eip712Domain is a free data retrieval call binding the contract method 0x84b0196e.
//
// Solidity: function eip712Domain() view returns(bytes1 fields, string name, string version, uint256 chainId, address verifyingContract, bytes32 salt, uint256[] extensions)
func (_MockTUSD8 *MockTUSD8Caller) Eip712Domain(opts *bind.CallOpts) (struct {
	Fields            [1]byte
	Name              string
	Version           string
	ChainId           *big.Int
	VerifyingContract common.Address
	Salt              [32]byte
	Extensions        []*big.Int
}, error) {
	var out []interface{}
	err := _MockTUSD8.contract.Call(opts, &out, "eip712Domain")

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
func (_MockTUSD8 *MockTUSD8Session) Eip712Domain() (struct {
	Fields            [1]byte
	Name              string
	Version           string
	ChainId           *big.Int
	VerifyingContract common.Address
	Salt              [32]byte
	Extensions        []*big.Int
}, error) {
	return _MockTUSD8.Contract.Eip712Domain(&_MockTUSD8.CallOpts)
}

// Eip712Domain is a free data retrieval call binding the contract method 0x84b0196e.
//
// Solidity: function eip712Domain() view returns(bytes1 fields, string name, string version, uint256 chainId, address verifyingContract, bytes32 salt, uint256[] extensions)
func (_MockTUSD8 *MockTUSD8CallerSession) Eip712Domain() (struct {
	Fields            [1]byte
	Name              string
	Version           string
	ChainId           *big.Int
	VerifyingContract common.Address
	Salt              [32]byte
	Extensions        []*big.Int
}, error) {
	return _MockTUSD8.Contract.Eip712Domain(&_MockTUSD8.CallOpts)
}

// Minter is a free data retrieval call binding the contract method 0x07546172.
//
// Solidity: function minter() view returns(address)
func (_MockTUSD8 *MockTUSD8Caller) Minter(opts *bind.CallOpts) (common.Address, error) {
	var out []interface{}
	err := _MockTUSD8.contract.Call(opts, &out, "minter")

	if err != nil {
		return *new(common.Address), err
	}

	out0 := *abi.ConvertType(out[0], new(common.Address)).(*common.Address)

	return out0, err

}

// Minter is a free data retrieval call binding the contract method 0x07546172.
//
// Solidity: function minter() view returns(address)
func (_MockTUSD8 *MockTUSD8Session) Minter() (common.Address, error) {
	return _MockTUSD8.Contract.Minter(&_MockTUSD8.CallOpts)
}

// Minter is a free data retrieval call binding the contract method 0x07546172.
//
// Solidity: function minter() view returns(address)
func (_MockTUSD8 *MockTUSD8CallerSession) Minter() (common.Address, error) {
	return _MockTUSD8.Contract.Minter(&_MockTUSD8.CallOpts)
}

// Name is a free data retrieval call binding the contract method 0x06fdde03.
//
// Solidity: function name() view returns(string)
func (_MockTUSD8 *MockTUSD8Caller) Name(opts *bind.CallOpts) (string, error) {
	var out []interface{}
	err := _MockTUSD8.contract.Call(opts, &out, "name")

	if err != nil {
		return *new(string), err
	}

	out0 := *abi.ConvertType(out[0], new(string)).(*string)

	return out0, err

}

// Name is a free data retrieval call binding the contract method 0x06fdde03.
//
// Solidity: function name() view returns(string)
func (_MockTUSD8 *MockTUSD8Session) Name() (string, error) {
	return _MockTUSD8.Contract.Name(&_MockTUSD8.CallOpts)
}

// Name is a free data retrieval call binding the contract method 0x06fdde03.
//
// Solidity: function name() view returns(string)
func (_MockTUSD8 *MockTUSD8CallerSession) Name() (string, error) {
	return _MockTUSD8.Contract.Name(&_MockTUSD8.CallOpts)
}

// Symbol is a free data retrieval call binding the contract method 0x95d89b41.
//
// Solidity: function symbol() view returns(string)
func (_MockTUSD8 *MockTUSD8Caller) Symbol(opts *bind.CallOpts) (string, error) {
	var out []interface{}
	err := _MockTUSD8.contract.Call(opts, &out, "symbol")

	if err != nil {
		return *new(string), err
	}

	out0 := *abi.ConvertType(out[0], new(string)).(*string)

	return out0, err

}

// Symbol is a free data retrieval call binding the contract method 0x95d89b41.
//
// Solidity: function symbol() view returns(string)
func (_MockTUSD8 *MockTUSD8Session) Symbol() (string, error) {
	return _MockTUSD8.Contract.Symbol(&_MockTUSD8.CallOpts)
}

// Symbol is a free data retrieval call binding the contract method 0x95d89b41.
//
// Solidity: function symbol() view returns(string)
func (_MockTUSD8 *MockTUSD8CallerSession) Symbol() (string, error) {
	return _MockTUSD8.Contract.Symbol(&_MockTUSD8.CallOpts)
}

// TotalSupply is a free data retrieval call binding the contract method 0x18160ddd.
//
// Solidity: function totalSupply() view returns(uint256)
func (_MockTUSD8 *MockTUSD8Caller) TotalSupply(opts *bind.CallOpts) (*big.Int, error) {
	var out []interface{}
	err := _MockTUSD8.contract.Call(opts, &out, "totalSupply")

	if err != nil {
		return *new(*big.Int), err
	}

	out0 := *abi.ConvertType(out[0], new(*big.Int)).(**big.Int)

	return out0, err

}

// TotalSupply is a free data retrieval call binding the contract method 0x18160ddd.
//
// Solidity: function totalSupply() view returns(uint256)
func (_MockTUSD8 *MockTUSD8Session) TotalSupply() (*big.Int, error) {
	return _MockTUSD8.Contract.TotalSupply(&_MockTUSD8.CallOpts)
}

// TotalSupply is a free data retrieval call binding the contract method 0x18160ddd.
//
// Solidity: function totalSupply() view returns(uint256)
func (_MockTUSD8 *MockTUSD8CallerSession) TotalSupply() (*big.Int, error) {
	return _MockTUSD8.Contract.TotalSupply(&_MockTUSD8.CallOpts)
}

// Version is a free data retrieval call binding the contract method 0x54fd4d50.
//
// Solidity: function version() pure returns(string)
func (_MockTUSD8 *MockTUSD8Caller) Version(opts *bind.CallOpts) (string, error) {
	var out []interface{}
	err := _MockTUSD8.contract.Call(opts, &out, "version")

	if err != nil {
		return *new(string), err
	}

	out0 := *abi.ConvertType(out[0], new(string)).(*string)

	return out0, err

}

// Version is a free data retrieval call binding the contract method 0x54fd4d50.
//
// Solidity: function version() pure returns(string)
func (_MockTUSD8 *MockTUSD8Session) Version() (string, error) {
	return _MockTUSD8.Contract.Version(&_MockTUSD8.CallOpts)
}

// Version is a free data retrieval call binding the contract method 0x54fd4d50.
//
// Solidity: function version() pure returns(string)
func (_MockTUSD8 *MockTUSD8CallerSession) Version() (string, error) {
	return _MockTUSD8.Contract.Version(&_MockTUSD8.CallOpts)
}

// Approve is a paid mutator transaction binding the contract method 0x095ea7b3.
//
// Solidity: function approve(address spender, uint256 value) returns(bool)
func (_MockTUSD8 *MockTUSD8Transactor) Approve(opts *bind.TransactOpts, spender common.Address, value *big.Int) (*types.Transaction, error) {
	return _MockTUSD8.contract.Transact(opts, "approve", spender, value)
}

// Approve is a paid mutator transaction binding the contract method 0x095ea7b3.
//
// Solidity: function approve(address spender, uint256 value) returns(bool)
func (_MockTUSD8 *MockTUSD8Session) Approve(spender common.Address, value *big.Int) (*types.Transaction, error) {
	return _MockTUSD8.Contract.Approve(&_MockTUSD8.TransactOpts, spender, value)
}

// Approve is a paid mutator transaction binding the contract method 0x095ea7b3.
//
// Solidity: function approve(address spender, uint256 value) returns(bool)
func (_MockTUSD8 *MockTUSD8TransactorSession) Approve(spender common.Address, value *big.Int) (*types.Transaction, error) {
	return _MockTUSD8.Contract.Approve(&_MockTUSD8.TransactOpts, spender, value)
}

// Mint is a paid mutator transaction binding the contract method 0x40c10f19.
//
// Solidity: function mint(address to, uint256 amount) returns()
func (_MockTUSD8 *MockTUSD8Transactor) Mint(opts *bind.TransactOpts, to common.Address, amount *big.Int) (*types.Transaction, error) {
	return _MockTUSD8.contract.Transact(opts, "mint", to, amount)
}

// Mint is a paid mutator transaction binding the contract method 0x40c10f19.
//
// Solidity: function mint(address to, uint256 amount) returns()
func (_MockTUSD8 *MockTUSD8Session) Mint(to common.Address, amount *big.Int) (*types.Transaction, error) {
	return _MockTUSD8.Contract.Mint(&_MockTUSD8.TransactOpts, to, amount)
}

// Mint is a paid mutator transaction binding the contract method 0x40c10f19.
//
// Solidity: function mint(address to, uint256 amount) returns()
func (_MockTUSD8 *MockTUSD8TransactorSession) Mint(to common.Address, amount *big.Int) (*types.Transaction, error) {
	return _MockTUSD8.Contract.Mint(&_MockTUSD8.TransactOpts, to, amount)
}

// ReceiveWithAuthorization is a paid mutator transaction binding the contract method 0x88b7ab63.
//
// Solidity: function receiveWithAuthorization(address from, address to, uint256 value, uint256 validAfter, uint256 validBefore, bytes32 nonce, bytes signature) returns()
func (_MockTUSD8 *MockTUSD8Transactor) ReceiveWithAuthorization(opts *bind.TransactOpts, from common.Address, to common.Address, value *big.Int, validAfter *big.Int, validBefore *big.Int, nonce [32]byte, signature []byte) (*types.Transaction, error) {
	return _MockTUSD8.contract.Transact(opts, "receiveWithAuthorization", from, to, value, validAfter, validBefore, nonce, signature)
}

// ReceiveWithAuthorization is a paid mutator transaction binding the contract method 0x88b7ab63.
//
// Solidity: function receiveWithAuthorization(address from, address to, uint256 value, uint256 validAfter, uint256 validBefore, bytes32 nonce, bytes signature) returns()
func (_MockTUSD8 *MockTUSD8Session) ReceiveWithAuthorization(from common.Address, to common.Address, value *big.Int, validAfter *big.Int, validBefore *big.Int, nonce [32]byte, signature []byte) (*types.Transaction, error) {
	return _MockTUSD8.Contract.ReceiveWithAuthorization(&_MockTUSD8.TransactOpts, from, to, value, validAfter, validBefore, nonce, signature)
}

// ReceiveWithAuthorization is a paid mutator transaction binding the contract method 0x88b7ab63.
//
// Solidity: function receiveWithAuthorization(address from, address to, uint256 value, uint256 validAfter, uint256 validBefore, bytes32 nonce, bytes signature) returns()
func (_MockTUSD8 *MockTUSD8TransactorSession) ReceiveWithAuthorization(from common.Address, to common.Address, value *big.Int, validAfter *big.Int, validBefore *big.Int, nonce [32]byte, signature []byte) (*types.Transaction, error) {
	return _MockTUSD8.Contract.ReceiveWithAuthorization(&_MockTUSD8.TransactOpts, from, to, value, validAfter, validBefore, nonce, signature)
}

// ReceiveWithAuthorization0 is a paid mutator transaction binding the contract method 0xef55bec6.
//
// Solidity: function receiveWithAuthorization(address from, address to, uint256 value, uint256 validAfter, uint256 validBefore, bytes32 nonce, uint8 v, bytes32 r, bytes32 s) returns()
func (_MockTUSD8 *MockTUSD8Transactor) ReceiveWithAuthorization0(opts *bind.TransactOpts, from common.Address, to common.Address, value *big.Int, validAfter *big.Int, validBefore *big.Int, nonce [32]byte, v uint8, r [32]byte, s [32]byte) (*types.Transaction, error) {
	return _MockTUSD8.contract.Transact(opts, "receiveWithAuthorization0", from, to, value, validAfter, validBefore, nonce, v, r, s)
}

// ReceiveWithAuthorization0 is a paid mutator transaction binding the contract method 0xef55bec6.
//
// Solidity: function receiveWithAuthorization(address from, address to, uint256 value, uint256 validAfter, uint256 validBefore, bytes32 nonce, uint8 v, bytes32 r, bytes32 s) returns()
func (_MockTUSD8 *MockTUSD8Session) ReceiveWithAuthorization0(from common.Address, to common.Address, value *big.Int, validAfter *big.Int, validBefore *big.Int, nonce [32]byte, v uint8, r [32]byte, s [32]byte) (*types.Transaction, error) {
	return _MockTUSD8.Contract.ReceiveWithAuthorization0(&_MockTUSD8.TransactOpts, from, to, value, validAfter, validBefore, nonce, v, r, s)
}

// ReceiveWithAuthorization0 is a paid mutator transaction binding the contract method 0xef55bec6.
//
// Solidity: function receiveWithAuthorization(address from, address to, uint256 value, uint256 validAfter, uint256 validBefore, bytes32 nonce, uint8 v, bytes32 r, bytes32 s) returns()
func (_MockTUSD8 *MockTUSD8TransactorSession) ReceiveWithAuthorization0(from common.Address, to common.Address, value *big.Int, validAfter *big.Int, validBefore *big.Int, nonce [32]byte, v uint8, r [32]byte, s [32]byte) (*types.Transaction, error) {
	return _MockTUSD8.Contract.ReceiveWithAuthorization0(&_MockTUSD8.TransactOpts, from, to, value, validAfter, validBefore, nonce, v, r, s)
}

// Transfer is a paid mutator transaction binding the contract method 0xa9059cbb.
//
// Solidity: function transfer(address to, uint256 value) returns(bool)
func (_MockTUSD8 *MockTUSD8Transactor) Transfer(opts *bind.TransactOpts, to common.Address, value *big.Int) (*types.Transaction, error) {
	return _MockTUSD8.contract.Transact(opts, "transfer", to, value)
}

// Transfer is a paid mutator transaction binding the contract method 0xa9059cbb.
//
// Solidity: function transfer(address to, uint256 value) returns(bool)
func (_MockTUSD8 *MockTUSD8Session) Transfer(to common.Address, value *big.Int) (*types.Transaction, error) {
	return _MockTUSD8.Contract.Transfer(&_MockTUSD8.TransactOpts, to, value)
}

// Transfer is a paid mutator transaction binding the contract method 0xa9059cbb.
//
// Solidity: function transfer(address to, uint256 value) returns(bool)
func (_MockTUSD8 *MockTUSD8TransactorSession) Transfer(to common.Address, value *big.Int) (*types.Transaction, error) {
	return _MockTUSD8.Contract.Transfer(&_MockTUSD8.TransactOpts, to, value)
}

// TransferFrom is a paid mutator transaction binding the contract method 0x23b872dd.
//
// Solidity: function transferFrom(address from, address to, uint256 value) returns(bool)
func (_MockTUSD8 *MockTUSD8Transactor) TransferFrom(opts *bind.TransactOpts, from common.Address, to common.Address, value *big.Int) (*types.Transaction, error) {
	return _MockTUSD8.contract.Transact(opts, "transferFrom", from, to, value)
}

// TransferFrom is a paid mutator transaction binding the contract method 0x23b872dd.
//
// Solidity: function transferFrom(address from, address to, uint256 value) returns(bool)
func (_MockTUSD8 *MockTUSD8Session) TransferFrom(from common.Address, to common.Address, value *big.Int) (*types.Transaction, error) {
	return _MockTUSD8.Contract.TransferFrom(&_MockTUSD8.TransactOpts, from, to, value)
}

// TransferFrom is a paid mutator transaction binding the contract method 0x23b872dd.
//
// Solidity: function transferFrom(address from, address to, uint256 value) returns(bool)
func (_MockTUSD8 *MockTUSD8TransactorSession) TransferFrom(from common.Address, to common.Address, value *big.Int) (*types.Transaction, error) {
	return _MockTUSD8.Contract.TransferFrom(&_MockTUSD8.TransactOpts, from, to, value)
}

// TransferWithAuthorization is a paid mutator transaction binding the contract method 0xcf092995.
//
// Solidity: function transferWithAuthorization(address from, address to, uint256 value, uint256 validAfter, uint256 validBefore, bytes32 nonce, bytes signature) returns()
func (_MockTUSD8 *MockTUSD8Transactor) TransferWithAuthorization(opts *bind.TransactOpts, from common.Address, to common.Address, value *big.Int, validAfter *big.Int, validBefore *big.Int, nonce [32]byte, signature []byte) (*types.Transaction, error) {
	return _MockTUSD8.contract.Transact(opts, "transferWithAuthorization", from, to, value, validAfter, validBefore, nonce, signature)
}

// TransferWithAuthorization is a paid mutator transaction binding the contract method 0xcf092995.
//
// Solidity: function transferWithAuthorization(address from, address to, uint256 value, uint256 validAfter, uint256 validBefore, bytes32 nonce, bytes signature) returns()
func (_MockTUSD8 *MockTUSD8Session) TransferWithAuthorization(from common.Address, to common.Address, value *big.Int, validAfter *big.Int, validBefore *big.Int, nonce [32]byte, signature []byte) (*types.Transaction, error) {
	return _MockTUSD8.Contract.TransferWithAuthorization(&_MockTUSD8.TransactOpts, from, to, value, validAfter, validBefore, nonce, signature)
}

// TransferWithAuthorization is a paid mutator transaction binding the contract method 0xcf092995.
//
// Solidity: function transferWithAuthorization(address from, address to, uint256 value, uint256 validAfter, uint256 validBefore, bytes32 nonce, bytes signature) returns()
func (_MockTUSD8 *MockTUSD8TransactorSession) TransferWithAuthorization(from common.Address, to common.Address, value *big.Int, validAfter *big.Int, validBefore *big.Int, nonce [32]byte, signature []byte) (*types.Transaction, error) {
	return _MockTUSD8.Contract.TransferWithAuthorization(&_MockTUSD8.TransactOpts, from, to, value, validAfter, validBefore, nonce, signature)
}

// TransferWithAuthorization0 is a paid mutator transaction binding the contract method 0xe3ee160e.
//
// Solidity: function transferWithAuthorization(address from, address to, uint256 value, uint256 validAfter, uint256 validBefore, bytes32 nonce, uint8 v, bytes32 r, bytes32 s) returns()
func (_MockTUSD8 *MockTUSD8Transactor) TransferWithAuthorization0(opts *bind.TransactOpts, from common.Address, to common.Address, value *big.Int, validAfter *big.Int, validBefore *big.Int, nonce [32]byte, v uint8, r [32]byte, s [32]byte) (*types.Transaction, error) {
	return _MockTUSD8.contract.Transact(opts, "transferWithAuthorization0", from, to, value, validAfter, validBefore, nonce, v, r, s)
}

// TransferWithAuthorization0 is a paid mutator transaction binding the contract method 0xe3ee160e.
//
// Solidity: function transferWithAuthorization(address from, address to, uint256 value, uint256 validAfter, uint256 validBefore, bytes32 nonce, uint8 v, bytes32 r, bytes32 s) returns()
func (_MockTUSD8 *MockTUSD8Session) TransferWithAuthorization0(from common.Address, to common.Address, value *big.Int, validAfter *big.Int, validBefore *big.Int, nonce [32]byte, v uint8, r [32]byte, s [32]byte) (*types.Transaction, error) {
	return _MockTUSD8.Contract.TransferWithAuthorization0(&_MockTUSD8.TransactOpts, from, to, value, validAfter, validBefore, nonce, v, r, s)
}

// TransferWithAuthorization0 is a paid mutator transaction binding the contract method 0xe3ee160e.
//
// Solidity: function transferWithAuthorization(address from, address to, uint256 value, uint256 validAfter, uint256 validBefore, bytes32 nonce, uint8 v, bytes32 r, bytes32 s) returns()
func (_MockTUSD8 *MockTUSD8TransactorSession) TransferWithAuthorization0(from common.Address, to common.Address, value *big.Int, validAfter *big.Int, validBefore *big.Int, nonce [32]byte, v uint8, r [32]byte, s [32]byte) (*types.Transaction, error) {
	return _MockTUSD8.Contract.TransferWithAuthorization0(&_MockTUSD8.TransactOpts, from, to, value, validAfter, validBefore, nonce, v, r, s)
}

// MockTUSD8ApprovalIterator is returned from FilterApproval and is used to iterate over the raw logs and unpacked data for Approval events raised by the MockTUSD8 contract.
type MockTUSD8ApprovalIterator struct {
	Event *MockTUSD8Approval // Event containing the contract specifics and raw log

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
func (it *MockTUSD8ApprovalIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(MockTUSD8Approval)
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
		it.Event = new(MockTUSD8Approval)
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
func (it *MockTUSD8ApprovalIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *MockTUSD8ApprovalIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// MockTUSD8Approval represents a Approval event raised by the MockTUSD8 contract.
type MockTUSD8Approval struct {
	Owner   common.Address
	Spender common.Address
	Value   *big.Int
	Raw     types.Log // Blockchain specific contextual infos
}

// FilterApproval is a free log retrieval operation binding the contract event 0x8c5be1e5ebec7d5bd14f71427d1e84f3dd0314c0f7b2291e5b200ac8c7c3b925.
//
// Solidity: event Approval(address indexed owner, address indexed spender, uint256 value)
func (_MockTUSD8 *MockTUSD8Filterer) FilterApproval(opts *bind.FilterOpts, owner []common.Address, spender []common.Address) (*MockTUSD8ApprovalIterator, error) {

	var ownerRule []interface{}
	for _, ownerItem := range owner {
		ownerRule = append(ownerRule, ownerItem)
	}
	var spenderRule []interface{}
	for _, spenderItem := range spender {
		spenderRule = append(spenderRule, spenderItem)
	}

	logs, sub, err := _MockTUSD8.contract.FilterLogs(opts, "Approval", ownerRule, spenderRule)
	if err != nil {
		return nil, err
	}
	return &MockTUSD8ApprovalIterator{contract: _MockTUSD8.contract, event: "Approval", logs: logs, sub: sub}, nil
}

// WatchApproval is a free log subscription operation binding the contract event 0x8c5be1e5ebec7d5bd14f71427d1e84f3dd0314c0f7b2291e5b200ac8c7c3b925.
//
// Solidity: event Approval(address indexed owner, address indexed spender, uint256 value)
func (_MockTUSD8 *MockTUSD8Filterer) WatchApproval(opts *bind.WatchOpts, sink chan<- *MockTUSD8Approval, owner []common.Address, spender []common.Address) (event.Subscription, error) {

	var ownerRule []interface{}
	for _, ownerItem := range owner {
		ownerRule = append(ownerRule, ownerItem)
	}
	var spenderRule []interface{}
	for _, spenderItem := range spender {
		spenderRule = append(spenderRule, spenderItem)
	}

	logs, sub, err := _MockTUSD8.contract.WatchLogs(opts, "Approval", ownerRule, spenderRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(MockTUSD8Approval)
				if err := _MockTUSD8.contract.UnpackLog(event, "Approval", log); err != nil {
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

// ParseApproval is a log parse operation binding the contract event 0x8c5be1e5ebec7d5bd14f71427d1e84f3dd0314c0f7b2291e5b200ac8c7c3b925.
//
// Solidity: event Approval(address indexed owner, address indexed spender, uint256 value)
func (_MockTUSD8 *MockTUSD8Filterer) ParseApproval(log types.Log) (*MockTUSD8Approval, error) {
	event := new(MockTUSD8Approval)
	if err := _MockTUSD8.contract.UnpackLog(event, "Approval", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// MockTUSD8AuthorizationUsedIterator is returned from FilterAuthorizationUsed and is used to iterate over the raw logs and unpacked data for AuthorizationUsed events raised by the MockTUSD8 contract.
type MockTUSD8AuthorizationUsedIterator struct {
	Event *MockTUSD8AuthorizationUsed // Event containing the contract specifics and raw log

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
func (it *MockTUSD8AuthorizationUsedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(MockTUSD8AuthorizationUsed)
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
		it.Event = new(MockTUSD8AuthorizationUsed)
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
func (it *MockTUSD8AuthorizationUsedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *MockTUSD8AuthorizationUsedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// MockTUSD8AuthorizationUsed represents a AuthorizationUsed event raised by the MockTUSD8 contract.
type MockTUSD8AuthorizationUsed struct {
	Authorizer common.Address
	Nonce      [32]byte
	Raw        types.Log // Blockchain specific contextual infos
}

// FilterAuthorizationUsed is a free log retrieval operation binding the contract event 0x98de503528ee59b575ef0c0a2576a82497bfc029a5685b209e9ec333479b10a5.
//
// Solidity: event AuthorizationUsed(address indexed authorizer, bytes32 indexed nonce)
func (_MockTUSD8 *MockTUSD8Filterer) FilterAuthorizationUsed(opts *bind.FilterOpts, authorizer []common.Address, nonce [][32]byte) (*MockTUSD8AuthorizationUsedIterator, error) {

	var authorizerRule []interface{}
	for _, authorizerItem := range authorizer {
		authorizerRule = append(authorizerRule, authorizerItem)
	}
	var nonceRule []interface{}
	for _, nonceItem := range nonce {
		nonceRule = append(nonceRule, nonceItem)
	}

	logs, sub, err := _MockTUSD8.contract.FilterLogs(opts, "AuthorizationUsed", authorizerRule, nonceRule)
	if err != nil {
		return nil, err
	}
	return &MockTUSD8AuthorizationUsedIterator{contract: _MockTUSD8.contract, event: "AuthorizationUsed", logs: logs, sub: sub}, nil
}

// WatchAuthorizationUsed is a free log subscription operation binding the contract event 0x98de503528ee59b575ef0c0a2576a82497bfc029a5685b209e9ec333479b10a5.
//
// Solidity: event AuthorizationUsed(address indexed authorizer, bytes32 indexed nonce)
func (_MockTUSD8 *MockTUSD8Filterer) WatchAuthorizationUsed(opts *bind.WatchOpts, sink chan<- *MockTUSD8AuthorizationUsed, authorizer []common.Address, nonce [][32]byte) (event.Subscription, error) {

	var authorizerRule []interface{}
	for _, authorizerItem := range authorizer {
		authorizerRule = append(authorizerRule, authorizerItem)
	}
	var nonceRule []interface{}
	for _, nonceItem := range nonce {
		nonceRule = append(nonceRule, nonceItem)
	}

	logs, sub, err := _MockTUSD8.contract.WatchLogs(opts, "AuthorizationUsed", authorizerRule, nonceRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(MockTUSD8AuthorizationUsed)
				if err := _MockTUSD8.contract.UnpackLog(event, "AuthorizationUsed", log); err != nil {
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

// ParseAuthorizationUsed is a log parse operation binding the contract event 0x98de503528ee59b575ef0c0a2576a82497bfc029a5685b209e9ec333479b10a5.
//
// Solidity: event AuthorizationUsed(address indexed authorizer, bytes32 indexed nonce)
func (_MockTUSD8 *MockTUSD8Filterer) ParseAuthorizationUsed(log types.Log) (*MockTUSD8AuthorizationUsed, error) {
	event := new(MockTUSD8AuthorizationUsed)
	if err := _MockTUSD8.contract.UnpackLog(event, "AuthorizationUsed", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// MockTUSD8EIP712DomainChangedIterator is returned from FilterEIP712DomainChanged and is used to iterate over the raw logs and unpacked data for EIP712DomainChanged events raised by the MockTUSD8 contract.
type MockTUSD8EIP712DomainChangedIterator struct {
	Event *MockTUSD8EIP712DomainChanged // Event containing the contract specifics and raw log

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
func (it *MockTUSD8EIP712DomainChangedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(MockTUSD8EIP712DomainChanged)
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
		it.Event = new(MockTUSD8EIP712DomainChanged)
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
func (it *MockTUSD8EIP712DomainChangedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *MockTUSD8EIP712DomainChangedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// MockTUSD8EIP712DomainChanged represents a EIP712DomainChanged event raised by the MockTUSD8 contract.
type MockTUSD8EIP712DomainChanged struct {
	Raw types.Log // Blockchain specific contextual infos
}

// FilterEIP712DomainChanged is a free log retrieval operation binding the contract event 0x0a6387c9ea3628b88a633bb4f3b151770f70085117a15f9bf3787cda53f13d31.
//
// Solidity: event EIP712DomainChanged()
func (_MockTUSD8 *MockTUSD8Filterer) FilterEIP712DomainChanged(opts *bind.FilterOpts) (*MockTUSD8EIP712DomainChangedIterator, error) {

	logs, sub, err := _MockTUSD8.contract.FilterLogs(opts, "EIP712DomainChanged")
	if err != nil {
		return nil, err
	}
	return &MockTUSD8EIP712DomainChangedIterator{contract: _MockTUSD8.contract, event: "EIP712DomainChanged", logs: logs, sub: sub}, nil
}

// WatchEIP712DomainChanged is a free log subscription operation binding the contract event 0x0a6387c9ea3628b88a633bb4f3b151770f70085117a15f9bf3787cda53f13d31.
//
// Solidity: event EIP712DomainChanged()
func (_MockTUSD8 *MockTUSD8Filterer) WatchEIP712DomainChanged(opts *bind.WatchOpts, sink chan<- *MockTUSD8EIP712DomainChanged) (event.Subscription, error) {

	logs, sub, err := _MockTUSD8.contract.WatchLogs(opts, "EIP712DomainChanged")
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(MockTUSD8EIP712DomainChanged)
				if err := _MockTUSD8.contract.UnpackLog(event, "EIP712DomainChanged", log); err != nil {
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
func (_MockTUSD8 *MockTUSD8Filterer) ParseEIP712DomainChanged(log types.Log) (*MockTUSD8EIP712DomainChanged, error) {
	event := new(MockTUSD8EIP712DomainChanged)
	if err := _MockTUSD8.contract.UnpackLog(event, "EIP712DomainChanged", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}

// MockTUSD8TransferIterator is returned from FilterTransfer and is used to iterate over the raw logs and unpacked data for Transfer events raised by the MockTUSD8 contract.
type MockTUSD8TransferIterator struct {
	Event *MockTUSD8Transfer // Event containing the contract specifics and raw log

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
func (it *MockTUSD8TransferIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(MockTUSD8Transfer)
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
		it.Event = new(MockTUSD8Transfer)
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
func (it *MockTUSD8TransferIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *MockTUSD8TransferIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// MockTUSD8Transfer represents a Transfer event raised by the MockTUSD8 contract.
type MockTUSD8Transfer struct {
	From  common.Address
	To    common.Address
	Value *big.Int
	Raw   types.Log // Blockchain specific contextual infos
}

// FilterTransfer is a free log retrieval operation binding the contract event 0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef.
//
// Solidity: event Transfer(address indexed from, address indexed to, uint256 value)
func (_MockTUSD8 *MockTUSD8Filterer) FilterTransfer(opts *bind.FilterOpts, from []common.Address, to []common.Address) (*MockTUSD8TransferIterator, error) {

	var fromRule []interface{}
	for _, fromItem := range from {
		fromRule = append(fromRule, fromItem)
	}
	var toRule []interface{}
	for _, toItem := range to {
		toRule = append(toRule, toItem)
	}

	logs, sub, err := _MockTUSD8.contract.FilterLogs(opts, "Transfer", fromRule, toRule)
	if err != nil {
		return nil, err
	}
	return &MockTUSD8TransferIterator{contract: _MockTUSD8.contract, event: "Transfer", logs: logs, sub: sub}, nil
}

// WatchTransfer is a free log subscription operation binding the contract event 0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef.
//
// Solidity: event Transfer(address indexed from, address indexed to, uint256 value)
func (_MockTUSD8 *MockTUSD8Filterer) WatchTransfer(opts *bind.WatchOpts, sink chan<- *MockTUSD8Transfer, from []common.Address, to []common.Address) (event.Subscription, error) {

	var fromRule []interface{}
	for _, fromItem := range from {
		fromRule = append(fromRule, fromItem)
	}
	var toRule []interface{}
	for _, toItem := range to {
		toRule = append(toRule, toItem)
	}

	logs, sub, err := _MockTUSD8.contract.WatchLogs(opts, "Transfer", fromRule, toRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(MockTUSD8Transfer)
				if err := _MockTUSD8.contract.UnpackLog(event, "Transfer", log); err != nil {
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

// ParseTransfer is a log parse operation binding the contract event 0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef.
//
// Solidity: event Transfer(address indexed from, address indexed to, uint256 value)
func (_MockTUSD8 *MockTUSD8Filterer) ParseTransfer(log types.Log) (*MockTUSD8Transfer, error) {
	event := new(MockTUSD8Transfer)
	if err := _MockTUSD8.contract.UnpackLog(event, "Transfer", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}
