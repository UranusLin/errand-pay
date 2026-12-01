// Package indexer turns contract events into Postgres rows (the event log plus
// per-vault projections) that the dashboard API reads.
package indexer

import (
	"encoding/json"
	"fmt"
	"math/big"
	"reflect"
	"strconv"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"

	"github.com/UranusLin/errand-pay/core/chain/bindings"
)

// kind says which of our contracts emitted a log; the same event name can mean
// different things on different contracts, so decoding is per kind.
type kind int

const (
	kindVault kind = iota
	kindFactory
	kindEscrow
	kindChannel
)

const unknownEvent = "unknown"

type decoder struct {
	abis map[kind]*abi.ABI
}

func newDecoder() (*decoder, error) {
	d := &decoder{abis: map[kind]*abi.ABI{}}
	for k, md := range map[kind]interface {
		GetAbi() (*abi.ABI, error)
	}{
		kindVault:   bindings.AgentVaultMetaData,
		kindFactory: bindings.AgentVaultFactoryMetaData,
		kindEscrow:  bindings.EscrowMetaData,
		kindChannel: bindings.PaymentChannelMetaData,
	} {
		a, err := md.GetAbi()
		if err != nil {
			return nil, fmt.Errorf("parse abi: %w", err)
		}
		d.abis[k] = a
	}
	return d, nil
}

// decoded is a log after topic0 lookup. args holds the raw typed values (used
// by projections); payload is the JSON form stored in events.payload.
type decoded struct {
	name    string
	args    map[string]any
	payload json.RawMessage
}

// decode never fails: logs that match no event, or whose data cannot be
// unpacked, become name "unknown" with the raw topics and data as payload, so a
// surprising log never wedges the indexer.
func (d *decoder) decode(k kind, lg types.Log) decoded {
	if len(lg.Topics) > 0 {
		if ev, err := d.abis[k].EventByID(lg.Topics[0]); err == nil {
			if args, err := unpack(ev, lg); err == nil {
				if payload, err := json.Marshal(jsonArgs(ev, args)); err == nil {
					return decoded{name: ev.Name, args: args, payload: payload}
				}
			}
		}
	}
	topics := make([]string, len(lg.Topics))
	for i, t := range lg.Topics {
		topics[i] = t.Hex()
	}
	payload, _ := json.Marshal(map[string]any{"topics": topics, "data": "0x" + common.Bytes2Hex(lg.Data)})
	return decoded{name: unknownEvent, payload: payload}
}

func unpack(ev *abi.Event, lg types.Log) (map[string]any, error) {
	args := map[string]any{}
	if err := ev.Inputs.NonIndexed().UnpackIntoMap(args, lg.Data); err != nil {
		return nil, err
	}
	var indexed abi.Arguments
	for _, in := range ev.Inputs {
		if in.Indexed {
			indexed = append(indexed, in)
		}
	}
	if len(lg.Topics) != len(indexed)+1 {
		return nil, fmt.Errorf("%s: %d topics, want %d", ev.Name, len(lg.Topics), len(indexed)+1)
	}
	if err := abi.ParseTopicsIntoMap(args, indexed, lg.Topics[1:]); err != nil {
		return nil, err
	}
	return args, nil
}

func jsonArgs(ev *abi.Event, args map[string]any) map[string]any {
	out := make(map[string]any, len(ev.Inputs))
	for _, in := range ev.Inputs {
		out[in.Name] = jsonValue(in.Type, reflect.ValueOf(args[in.Name]))
	}
	return out
}

// jsonValue renders an ABI value for the payload: addresses checksummed,
// integers as decimal strings, bytes as 0x hex.
func jsonValue(t abi.Type, v reflect.Value) any {
	if !v.IsValid() {
		return nil
	}
	switch t.T {
	case abi.AddressTy:
		return v.Interface().(common.Address).Hex()
	case abi.UintTy, abi.IntTy:
		if b, ok := v.Interface().(*big.Int); ok {
			return b.String()
		}
		if v.CanUint() {
			return strconv.FormatUint(v.Uint(), 10)
		}
		return strconv.FormatInt(v.Int(), 10)
	case abi.BoolTy:
		return v.Bool()
	case abi.StringTy:
		return v.String()
	case abi.BytesTy:
		return "0x" + common.Bytes2Hex(v.Bytes())
	case abi.FixedBytesTy:
		b := make([]byte, v.Len())
		reflect.Copy(reflect.ValueOf(b), v)
		return "0x" + common.Bytes2Hex(b)
	case abi.TupleTy:
		m := make(map[string]any, len(t.TupleElems))
		for i, el := range t.TupleElems {
			m[t.TupleRawNames[i]] = jsonValue(*el, v.Field(i))
		}
		return m
	case abi.SliceTy, abi.ArrayTy:
		out := make([]any, v.Len())
		for i := range out {
			out[i] = jsonValue(*t.Elem, v.Index(i))
		}
		return out
	default:
		return fmt.Sprint(v.Interface())
	}
}

func (d decoded) addr(k string) common.Address {
	a, _ := d.args[k].(common.Address)
	return a
}

func (d decoded) hash(k string) common.Hash {
	b, _ := d.args[k].([32]byte)
	return common.Hash(b)
}

// num returns an integer argument (any width) as a decimal string for numeric
// columns.
func (d decoded) num(k string) string {
	if b, ok := d.args[k].(*big.Int); ok {
		return b.String()
	}
	v := reflect.ValueOf(d.args[k])
	if v.IsValid() && v.CanUint() {
		return strconv.FormatUint(v.Uint(), 10)
	}
	return "0"
}

func (d decoded) u64(k string) int64 {
	v := reflect.ValueOf(d.args[k])
	if v.IsValid() && v.CanUint() {
		return int64(v.Uint())
	}
	if b, ok := d.args[k].(*big.Int); ok {
		return b.Int64()
	}
	return 0
}
