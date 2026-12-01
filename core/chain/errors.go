package chain

import (
	"fmt"
	"strings"
	"sync"

	"github.com/ethereum/go-ethereum/accounts/abi"

	"github.com/UranusLin/errand-pay/core/chain/bindings"
)

// RevertError is a decoded EVM revert. Name is empty when the revert data does
// not match any known error; Raw always carries the original bytes.
type RevertError struct {
	Name string
	Args []any
	Raw  []byte
}

// Error implements error.
func (e *RevertError) Error() string {
	if e.Name == "" {
		return fmt.Sprintf("execution reverted (unrecognised data 0x%x)", e.Raw)
	}
	if len(e.Args) == 0 {
		return "execution reverted: " + e.Name
	}
	parts := make([]string, len(e.Args))
	for i, a := range e.Args {
		parts[i] = fmt.Sprint(a)
	}
	return fmt.Sprintf("execution reverted: %s(%s)", e.Name, strings.Join(parts, ", "))
}

var (
	errorString = abi.NewError("Error", abi.Arguments{{Type: mustType("string")}})
	panicCode   = abi.NewError("Panic", abi.Arguments{{Type: mustType("uint256")}})

	revertMu    sync.RWMutex
	revertTable = buildRevertTable()
)

// RegisterErrors adds the custom errors of extra ABIs to the table used by
// DecodeRevert. It exists so tests can decode errors of test-only contracts;
// production code does not need it. Safe for concurrent use.
func RegisterErrors(extra ...*abi.ABI) {
	revertMu.Lock()
	defer revertMu.Unlock()
	for _, a := range extra {
		for _, e := range a.Errors {
			revertTable[[4]byte(e.ID[:4])] = e
		}
	}
}

func mustType(t string) abi.Type {
	typ, err := abi.NewType(t, "", nil)
	if err != nil {
		panic(err)
	}
	return typ
}

func buildRevertTable() map[[4]byte]abi.Error {
	table := map[[4]byte]abi.Error{
		[4]byte(errorString.ID[:4]): errorString,
		[4]byte(panicCode.ID[:4]):   panicCode,
	}
	for _, md := range []interface {
		GetAbi() (*abi.ABI, error)
	}{
		bindings.AgentVaultMetaData,
		bindings.AgentVaultFactoryMetaData,
		bindings.EscrowMetaData,
		bindings.PaymentChannelMetaData,
	} {
		parsed, err := md.GetAbi()
		if err != nil {
			panic(fmt.Sprintf("chain: parse embedded ABI: %v", err)) // generated code; cannot happen
		}
		for _, e := range parsed.Errors {
			table[[4]byte(e.ID[:4])] = e
		}
	}
	return table
}

// DecodeRevert decodes revert data using the custom errors of AgentVault,
// AgentVaultFactory, Escrow and PaymentChannel (including inherited
// OpenZeppelin errors present in their ABIs) plus Error(string) and
// Panic(uint256). It never returns nil: empty, short, unknown or malformed
// data yields a RevertError with an empty Name and the input preserved in Raw.
func DecodeRevert(data []byte) *RevertError {
	out := &RevertError{Raw: data}
	if len(data) < 4 {
		return out
	}
	revertMu.RLock()
	e, ok := revertTable[[4]byte(data[:4])]
	revertMu.RUnlock()
	if !ok {
		return out
	}
	args, err := e.Inputs.Unpack(data[4:])
	if err != nil {
		return out
	}
	out.Name = e.Name
	if len(args) > 0 {
		out.Args = args
	}
	return out
}
