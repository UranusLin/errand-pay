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
//
// The accessors (addr, hash, num, u64) record every key that is absent or of an
// unexpected type in *missing instead of returning silently zeroed values; the
// projector rolls the event back and stores it as "unknown" when that happens
// (see projector.apply), so a renamed ABI field can never write zeros into a
// projection and can never wedge a batch.
type decoded struct {
	name    string
	args    map[string]any
	payload json.RawMessage
	missing *[]string
}

// decode never fails: logs that match no event, or whose data cannot be
// unpacked, become name "unknown" with the raw topics and data as payload, so a
// surprising log never wedges the indexer.
func (d *decoder) decode(k kind, lg types.Log) decoded {
	if len(lg.Topics) > 0 {
		if ev, err := d.abis[k].EventByID(lg.Topics[0]); err == nil {
			if args, err := unpack(ev, lg); err == nil {
				if payload, err := json.Marshal(jsonArgs(ev, args)); err == nil {
					return decoded{name: ev.Name, args: args, payload: payload, missing: new([]string)}
				}
			}
		}
	}
	return unknownLog(lg, "")
}

// unknownLog renders a log as an "unknown" event; reason (when set) records why
// a recognised log was demoted.
func unknownLog(lg types.Log, reason string) decoded {
	topics := make([]string, len(lg.Topics))
	for i, t := range lg.Topics {
		topics[i] = t.Hex()
	}
	body := map[string]any{"topics": topics, "data": "0x" + common.Bytes2Hex(lg.Data)}
	if reason != "" {
		body["error"] = reason
	}
	payload, _ := json.Marshal(body)
	return decoded{name: unknownEvent, payload: payload, missing: new([]string)}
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

func (d decoded) miss(k string) {
	if d.missing != nil {
		*d.missing = append(*d.missing, k)
	}
}

func (d decoded) addr(k string) common.Address {
	a, ok := d.args[k].(common.Address)
	if !ok {
		d.miss(k)
	}
	return a
}

func (d decoded) hash(k string) common.Hash {
	b, ok := d.args[k].([32]byte)
	if !ok {
		d.miss(k)
	}
	return common.Hash(b)
}

// num returns an integer argument (any width) as a decimal string for numeric
// columns.
func (d decoded) num(k string) string {
	if b, ok := d.args[k].(*big.Int); ok && b != nil {
		return b.String()
	}
	v := reflect.ValueOf(d.args[k])
	if v.IsValid() && v.CanUint() {
		return strconv.FormatUint(v.Uint(), 10)
	}
	d.miss(k)
	return "0"
}

func (d decoded) u64(k string) int64 {
	v := reflect.ValueOf(d.args[k])
	if v.IsValid() && v.CanUint() {
		return int64(v.Uint())
	}
	if b, ok := d.args[k].(*big.Int); ok && b != nil {
		return b.Int64()
	}
	d.miss(k)
	return 0
}

func (d decoded) flag(k string) bool {
	b, ok := d.args[k].(bool)
	if !ok {
		d.miss(k)
	}
	return b
}
