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

// FlipRevertMetaData contains all meta data concerning the FlipRevert contract.
var FlipRevertMetaData = &bind.MetaData{
	ABI: "[{\"type\":\"function\",\"name\":\"flip\",\"inputs\":[],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"flipped\",\"inputs\":[],\"outputs\":[{\"name\":\"\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"poke\",\"inputs\":[],\"outputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"event\",\"name\":\"Poked\",\"inputs\":[{\"name\":\"caller\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"}],\"anonymous\":false},{\"type\":\"error\",\"name\":\"Flipped\",\"inputs\":[]}]",
	Bin: "0x6080604052348015600e575f5ffd5b5060f98061001b5f395ff3fe6080604052348015600e575f5ffd5b5060043610603a575f3560e01c80630710579e14603e5780631817835814605d578063cde4efa9146065575b5f5ffd5b5f5460499060ff1681565b604051901515815260200160405180910390f35b60636075565b005b60635f805460ff19166001179055565b5f5460ff16156097576040516380435e8f60e01b815260040160405180910390fd5b60405133907fa31b3b303c759fa7ee31d89a1a6fb7eb704d8fe5c87aa4f60f54468ff121bee8905f90a256fea2646970667358221220ff49cd7fa10820837bbac13e8d9eb6a62bc274d131ad77dabe643c5f1324941c64736f6c634300081c0033",
}

// FlipRevertABI is the input ABI used to generate the binding from.
// Deprecated: Use FlipRevertMetaData.ABI instead.
var FlipRevertABI = FlipRevertMetaData.ABI

// FlipRevertBin is the compiled bytecode used for deploying new contracts.
// Deprecated: Use FlipRevertMetaData.Bin instead.
var FlipRevertBin = FlipRevertMetaData.Bin

// DeployFlipRevert deploys a new Ethereum contract, binding an instance of FlipRevert to it.
func DeployFlipRevert(auth *bind.TransactOpts, backend bind.ContractBackend) (common.Address, *types.Transaction, *FlipRevert, error) {
	parsed, err := FlipRevertMetaData.GetAbi()
	if err != nil {
		return common.Address{}, nil, nil, err
	}
	if parsed == nil {
		return common.Address{}, nil, nil, errors.New("GetABI returned nil")
	}

	address, tx, contract, err := bind.DeployContract(auth, *parsed, common.FromHex(FlipRevertBin), backend)
	if err != nil {
		return common.Address{}, nil, nil, err
	}
	return address, tx, &FlipRevert{FlipRevertCaller: FlipRevertCaller{contract: contract}, FlipRevertTransactor: FlipRevertTransactor{contract: contract}, FlipRevertFilterer: FlipRevertFilterer{contract: contract}}, nil
}

// FlipRevert is an auto generated Go binding around an Ethereum contract.
type FlipRevert struct {
	FlipRevertCaller     // Read-only binding to the contract
	FlipRevertTransactor // Write-only binding to the contract
	FlipRevertFilterer   // Log filterer for contract events
}

// FlipRevertCaller is an auto generated read-only Go binding around an Ethereum contract.
type FlipRevertCaller struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// FlipRevertTransactor is an auto generated write-only Go binding around an Ethereum contract.
type FlipRevertTransactor struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// FlipRevertFilterer is an auto generated log filtering Go binding around an Ethereum contract events.
type FlipRevertFilterer struct {
	contract *bind.BoundContract // Generic contract wrapper for the low level calls
}

// FlipRevertSession is an auto generated Go binding around an Ethereum contract,
// with pre-set call and transact options.
type FlipRevertSession struct {
	Contract     *FlipRevert       // Generic contract binding to set the session for
	CallOpts     bind.CallOpts     // Call options to use throughout this session
	TransactOpts bind.TransactOpts // Transaction auth options to use throughout this session
}

// FlipRevertCallerSession is an auto generated read-only Go binding around an Ethereum contract,
// with pre-set call options.
type FlipRevertCallerSession struct {
	Contract *FlipRevertCaller // Generic contract caller binding to set the session for
	CallOpts bind.CallOpts     // Call options to use throughout this session
}

// FlipRevertTransactorSession is an auto generated write-only Go binding around an Ethereum contract,
// with pre-set transact options.
type FlipRevertTransactorSession struct {
	Contract     *FlipRevertTransactor // Generic contract transactor binding to set the session for
	TransactOpts bind.TransactOpts     // Transaction auth options to use throughout this session
}

// FlipRevertRaw is an auto generated low-level Go binding around an Ethereum contract.
type FlipRevertRaw struct {
	Contract *FlipRevert // Generic contract binding to access the raw methods on
}

// FlipRevertCallerRaw is an auto generated low-level read-only Go binding around an Ethereum contract.
type FlipRevertCallerRaw struct {
	Contract *FlipRevertCaller // Generic read-only contract binding to access the raw methods on
}

// FlipRevertTransactorRaw is an auto generated low-level write-only Go binding around an Ethereum contract.
type FlipRevertTransactorRaw struct {
	Contract *FlipRevertTransactor // Generic write-only contract binding to access the raw methods on
}

// NewFlipRevert creates a new instance of FlipRevert, bound to a specific deployed contract.
func NewFlipRevert(address common.Address, backend bind.ContractBackend) (*FlipRevert, error) {
	contract, err := bindFlipRevert(address, backend, backend, backend)
	if err != nil {
		return nil, err
	}
	return &FlipRevert{FlipRevertCaller: FlipRevertCaller{contract: contract}, FlipRevertTransactor: FlipRevertTransactor{contract: contract}, FlipRevertFilterer: FlipRevertFilterer{contract: contract}}, nil
}

// NewFlipRevertCaller creates a new read-only instance of FlipRevert, bound to a specific deployed contract.
func NewFlipRevertCaller(address common.Address, caller bind.ContractCaller) (*FlipRevertCaller, error) {
	contract, err := bindFlipRevert(address, caller, nil, nil)
	if err != nil {
		return nil, err
	}
	return &FlipRevertCaller{contract: contract}, nil
}

// NewFlipRevertTransactor creates a new write-only instance of FlipRevert, bound to a specific deployed contract.
func NewFlipRevertTransactor(address common.Address, transactor bind.ContractTransactor) (*FlipRevertTransactor, error) {
	contract, err := bindFlipRevert(address, nil, transactor, nil)
	if err != nil {
		return nil, err
	}
	return &FlipRevertTransactor{contract: contract}, nil
}

// NewFlipRevertFilterer creates a new log filterer instance of FlipRevert, bound to a specific deployed contract.
func NewFlipRevertFilterer(address common.Address, filterer bind.ContractFilterer) (*FlipRevertFilterer, error) {
	contract, err := bindFlipRevert(address, nil, nil, filterer)
	if err != nil {
		return nil, err
	}
	return &FlipRevertFilterer{contract: contract}, nil
}

// bindFlipRevert binds a generic wrapper to an already deployed contract.
func bindFlipRevert(address common.Address, caller bind.ContractCaller, transactor bind.ContractTransactor, filterer bind.ContractFilterer) (*bind.BoundContract, error) {
	parsed, err := FlipRevertMetaData.GetAbi()
	if err != nil {
		return nil, err
	}
	return bind.NewBoundContract(address, *parsed, caller, transactor, filterer), nil
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_FlipRevert *FlipRevertRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _FlipRevert.Contract.FlipRevertCaller.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_FlipRevert *FlipRevertRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _FlipRevert.Contract.FlipRevertTransactor.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_FlipRevert *FlipRevertRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _FlipRevert.Contract.FlipRevertTransactor.contract.Transact(opts, method, params...)
}

// Call invokes the (constant) contract method with params as input values and
// sets the output to result. The result type might be a single field for simple
// returns, a slice of interfaces for anonymous returns and a struct for named
// returns.
func (_FlipRevert *FlipRevertCallerRaw) Call(opts *bind.CallOpts, result *[]interface{}, method string, params ...interface{}) error {
	return _FlipRevert.Contract.contract.Call(opts, result, method, params...)
}

// Transfer initiates a plain transaction to move funds to the contract, calling
// its default method if one is available.
func (_FlipRevert *FlipRevertTransactorRaw) Transfer(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _FlipRevert.Contract.contract.Transfer(opts)
}

// Transact invokes the (paid) contract method with params as input values.
func (_FlipRevert *FlipRevertTransactorRaw) Transact(opts *bind.TransactOpts, method string, params ...interface{}) (*types.Transaction, error) {
	return _FlipRevert.Contract.contract.Transact(opts, method, params...)
}

// Flipped is a free data retrieval call binding the contract method 0x0710579e.
//
// Solidity: function flipped() view returns(bool)
func (_FlipRevert *FlipRevertCaller) Flipped(opts *bind.CallOpts) (bool, error) {
	var out []interface{}
	err := _FlipRevert.contract.Call(opts, &out, "flipped")

	if err != nil {
		return *new(bool), err
	}

	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)

	return out0, err

}

// Flipped is a free data retrieval call binding the contract method 0x0710579e.
//
// Solidity: function flipped() view returns(bool)
func (_FlipRevert *FlipRevertSession) Flipped() (bool, error) {
	return _FlipRevert.Contract.Flipped(&_FlipRevert.CallOpts)
}

// Flipped is a free data retrieval call binding the contract method 0x0710579e.
//
// Solidity: function flipped() view returns(bool)
func (_FlipRevert *FlipRevertCallerSession) Flipped() (bool, error) {
	return _FlipRevert.Contract.Flipped(&_FlipRevert.CallOpts)
}

// Flip is a paid mutator transaction binding the contract method 0xcde4efa9.
//
// Solidity: function flip() returns()
func (_FlipRevert *FlipRevertTransactor) Flip(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _FlipRevert.contract.Transact(opts, "flip")
}

// Flip is a paid mutator transaction binding the contract method 0xcde4efa9.
//
// Solidity: function flip() returns()
func (_FlipRevert *FlipRevertSession) Flip() (*types.Transaction, error) {
	return _FlipRevert.Contract.Flip(&_FlipRevert.TransactOpts)
}

// Flip is a paid mutator transaction binding the contract method 0xcde4efa9.
//
// Solidity: function flip() returns()
func (_FlipRevert *FlipRevertTransactorSession) Flip() (*types.Transaction, error) {
	return _FlipRevert.Contract.Flip(&_FlipRevert.TransactOpts)
}

// Poke is a paid mutator transaction binding the contract method 0x18178358.
//
// Solidity: function poke() returns()
func (_FlipRevert *FlipRevertTransactor) Poke(opts *bind.TransactOpts) (*types.Transaction, error) {
	return _FlipRevert.contract.Transact(opts, "poke")
}

// Poke is a paid mutator transaction binding the contract method 0x18178358.
//
// Solidity: function poke() returns()
func (_FlipRevert *FlipRevertSession) Poke() (*types.Transaction, error) {
	return _FlipRevert.Contract.Poke(&_FlipRevert.TransactOpts)
}

// Poke is a paid mutator transaction binding the contract method 0x18178358.
//
// Solidity: function poke() returns()
func (_FlipRevert *FlipRevertTransactorSession) Poke() (*types.Transaction, error) {
	return _FlipRevert.Contract.Poke(&_FlipRevert.TransactOpts)
}

// FlipRevertPokedIterator is returned from FilterPoked and is used to iterate over the raw logs and unpacked data for Poked events raised by the FlipRevert contract.
type FlipRevertPokedIterator struct {
	Event *FlipRevertPoked // Event containing the contract specifics and raw log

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
func (it *FlipRevertPokedIterator) Next() bool {
	// If the iterator failed, stop iterating
	if it.fail != nil {
		return false
	}
	// If the iterator completed, deliver directly whatever's available
	if it.done {
		select {
		case log := <-it.logs:
			it.Event = new(FlipRevertPoked)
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
		it.Event = new(FlipRevertPoked)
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
func (it *FlipRevertPokedIterator) Error() error {
	return it.fail
}

// Close terminates the iteration process, releasing any pending underlying
// resources.
func (it *FlipRevertPokedIterator) Close() error {
	it.sub.Unsubscribe()
	return nil
}

// FlipRevertPoked represents a Poked event raised by the FlipRevert contract.
type FlipRevertPoked struct {
	Caller common.Address
	Raw    types.Log // Blockchain specific contextual infos
}

// FilterPoked is a free log retrieval operation binding the contract event 0xa31b3b303c759fa7ee31d89a1a6fb7eb704d8fe5c87aa4f60f54468ff121bee8.
//
// Solidity: event Poked(address indexed caller)
func (_FlipRevert *FlipRevertFilterer) FilterPoked(opts *bind.FilterOpts, caller []common.Address) (*FlipRevertPokedIterator, error) {

	var callerRule []interface{}
	for _, callerItem := range caller {
		callerRule = append(callerRule, callerItem)
	}

	logs, sub, err := _FlipRevert.contract.FilterLogs(opts, "Poked", callerRule)
	if err != nil {
		return nil, err
	}
	return &FlipRevertPokedIterator{contract: _FlipRevert.contract, event: "Poked", logs: logs, sub: sub}, nil
}

// WatchPoked is a free log subscription operation binding the contract event 0xa31b3b303c759fa7ee31d89a1a6fb7eb704d8fe5c87aa4f60f54468ff121bee8.
//
// Solidity: event Poked(address indexed caller)
func (_FlipRevert *FlipRevertFilterer) WatchPoked(opts *bind.WatchOpts, sink chan<- *FlipRevertPoked, caller []common.Address) (event.Subscription, error) {

	var callerRule []interface{}
	for _, callerItem := range caller {
		callerRule = append(callerRule, callerItem)
	}

	logs, sub, err := _FlipRevert.contract.WatchLogs(opts, "Poked", callerRule)
	if err != nil {
		return nil, err
	}
	return event.NewSubscription(func(quit <-chan struct{}) error {
		defer sub.Unsubscribe()
		for {
			select {
			case log := <-logs:
				// New log arrived, parse the event and forward to the user
				event := new(FlipRevertPoked)
				if err := _FlipRevert.contract.UnpackLog(event, "Poked", log); err != nil {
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

// ParsePoked is a log parse operation binding the contract event 0xa31b3b303c759fa7ee31d89a1a6fb7eb704d8fe5c87aa4f60f54468ff121bee8.
//
// Solidity: event Poked(address indexed caller)
func (_FlipRevert *FlipRevertFilterer) ParsePoked(log types.Log) (*FlipRevertPoked, error) {
	event := new(FlipRevertPoked)
	if err := _FlipRevert.contract.UnpackLog(event, "Poked", log); err != nil {
		return nil, err
	}
	event.Raw = log
	return event, nil
}
