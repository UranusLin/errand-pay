package chain

import (
	"fmt"
	"math/big"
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
		return revertedPrefix + e.Name
	}
	parts := make([]string, len(e.Args))
	for i, a := range e.Args {
		parts[i] = fmt.Sprint(a)
	}
	return fmt.Sprintf(revertedPrefix+"%s(%s)", e.Name, strings.Join(parts, ", "))
}

// Reason is the human-readable reason of a standard revert: the message of
// Error(string), or "panic 0x<code>" for Panic(uint256). It is "" for custom
// errors and undecodable data. The text comes from the contract: untrusted.
func (e *RevertError) Reason() string {
	if len(e.Args) != 1 {
		return ""
	}
	switch e.Name {
	case "Error":
		if s, ok := e.Args[0].(string); ok {
			return s
		}
	case "Panic":
		if n, ok := e.Args[0].(*big.Int); ok && n.Sign() >= 0 {
			return fmt.Sprintf("panic 0x%x", n)
		}
	}
	return ""
}

const revertedPrefix = "execution reverted: "

// ReasonFromDetail recovers RevertError.Reason from what the relayer stores:
// the error name and RevertError.Error() of the decoded revert. Any detail
// that is not exactly that shape (broadcast or RPC errors, "reason
// unavailable", relayer-generated failures) yields "".
func ReasonFromDetail(name, detail string) string {
	switch name {
	case "Error":
		inner, ok := strings.CutPrefix(detail, revertedPrefix+"Error(")
		if !ok || !strings.HasSuffix(inner, ")") {
			return ""
		}
		return strings.TrimSuffix(inner, ")")
	case "Panic":
		inner, ok := strings.CutPrefix(detail, revertedPrefix+"Panic(")
		if !ok || !strings.HasSuffix(inner, ")") {
			return ""
		}
		digits := strings.TrimSuffix(inner, ")")
		if digits == "" || strings.Trim(digits, "0123456789") != "" {
			return ""
		}
		n, ok := new(big.Int).SetString(digits, 10)
		if !ok {
			return ""
		}
		return (&RevertError{Name: "Panic", Args: []any{n}}).Reason()
	}
	return ""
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
