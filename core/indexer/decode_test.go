package indexer

import (
	"encoding/json"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"

	"github.com/UranusLin/errand-pay/core/chain/bindings"
)

func TestDecode_payloadFormat(t *testing.T) {
	d, err := newDecoder()
	if err != nil {
		t.Fatal(err)
	}
	ev := d.abis[kindVault].Events["RulesUpdated"]
	data, err := ev.Inputs.Pack(bindings.VaultTypesRules{
		DailyLimit: big.NewInt(1_000_000_000), AutoApproveThreshold: big.NewInt(5), Paused: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := d.decode(kindVault, types.Log{Topics: []common.Hash{ev.ID}, Data: data})
	if got.name != "RulesUpdated" {
		t.Fatalf("name = %s", got.name)
	}
	var payload map[string]map[string]any
	if err := json.Unmarshal(got.payload, &payload); err != nil {
		t.Fatal(err)
	}
	r := payload["rules"]
	if r["dailyLimit"] != "1000000000" || r["autoApproveThreshold"] != "5" || r["paused"] != true {
		t.Fatalf("payload = %s", got.payload)
	}

	pe := d.abis[kindVault].Events["PayeeSet"]
	payee := common.HexToAddress("0xabcdef0123456789abcdef0123456789abcdef01")
	data, _ = pe.Inputs.NonIndexed().Pack(true)
	got = d.decode(kindVault, types.Log{Topics: []common.Hash{pe.ID, common.BytesToHash(payee.Bytes())}, Data: data})
	var flat map[string]any
	if err := json.Unmarshal(got.payload, &flat); err != nil {
		t.Fatal(err)
	}
	if flat["payee"] != payee.Hex() || flat["allowed"] != true {
		t.Fatalf("payload = %s", got.payload)
	}
}

func TestDecode_unknownTopic(t *testing.T) {
	d, err := newDecoder()
	if err != nil {
		t.Fatal(err)
	}
	got := d.decode(kindEscrow, types.Log{Topics: []common.Hash{{0xde, 0xad}}, Data: []byte{1, 2}})
	if got.name != unknownEvent {
		t.Fatalf("name = %s", got.name)
	}
	var p struct {
		Topics []string `json:"topics"`
		Data   string   `json:"data"`
	}
	if err := json.Unmarshal(got.payload, &p); err != nil || len(p.Topics) != 1 || p.Data != "0x0102" {
		t.Fatalf("payload = %s (%v)", got.payload, err)
	}
	if got := d.decode(kindVault, types.Log{}); got.name != unknownEvent {
		t.Fatalf("topic-less log decoded as %s", got.name)
	}
}
