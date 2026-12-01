package eip712_test

import (
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/UranusLin/errand-pay/core/eip712"
)

type vectors struct {
	ChainID uint64 `json:"chainId"`
	Vault   string `json:"vault"`
	Channel string `json:"channel"`
	Token   string `json:"token"`
	OwnerOp struct {
		Data     string `json:"data"`
		Nonce    string `json:"nonce"`
		Deadline uint64 `json:"deadline,string"`
		Digest   string `json:"digest"`
	} `json:"ownerOp"`
	Intent struct {
		TaskID          string   `json:"taskId"`
		SessionKey      string   `json:"sessionKey"`
		Budget          string   `json:"budget"`
		HotAllowance    string   `json:"hotAllowance"`
		Expiry          uint64   `json:"expiry,string"`
		Merchants       []string `json:"merchants"`
		MaxPerPurchase  string   `json:"maxPerPurchase"`
		ConstraintsHash string   `json:"constraintsHash"`
		StructHash      string   `json:"structHash"`
	} `json:"intent"`
	Cart struct {
		TaskID     string `json:"taskId"`
		IntentHash string `json:"intentHash"`
		OrderID    string `json:"orderId"`
		Merchant   string `json:"merchant"`
		Amount     string `json:"amount"`
		ItemsHash  string `json:"itemsHash"`
		FulfillBy  uint64 `json:"fulfillBy,string"`
		Expiry     uint64 `json:"expiry,string"`
		Digest     string `json:"digest"`
	} `json:"cart"`
	SessionOp struct {
		TaskID     string `json:"taskId"`
		ActionHash string `json:"actionHash"`
		Nonce      string `json:"nonce"`
		Deadline   uint64 `json:"deadline,string"`
		Digest     string `json:"digest"`
	} `json:"sessionOp"`
	Actions struct {
		Payee         string `json:"payee"`
		Deposit       string `json:"deposit"`
		Salt          string `json:"salt"`
		ChannelID     string `json:"channelId"`
		TopUpAmount   string `json:"topUpAmount"`
		FundHotAmount string `json:"fundHotAmount"`
		CartDigest    string `json:"cartDigest"`
		OpenChannel   string `json:"openChannel"`
		TopUpChannel  string `json:"topUpChannel"`
		FundHot       string `json:"fundHot"`
		PayCart       string `json:"payCart"`
	} `json:"actions"`
	Voucher struct {
		ChannelID  string `json:"channelId"`
		Cumulative string `json:"cumulative"`
		Digest     string `json:"digest"`
	} `json:"voucher"`
	TransferAuth struct {
		From            string `json:"from"`
		To              string `json:"to"`
		Value           string `json:"value"`
		ValidAfter      uint64 `json:"validAfter,string"`
		ValidBefore     uint64 `json:"validBefore,string"`
		Nonce           string `json:"nonce"`
		DomainSeparator string `json:"domainSeparator"`
		TransferDigest  string `json:"transferDigest"`
		ReceiveDigest   string `json:"receiveDigest"`
	} `json:"transferAuth"`
	Sig struct {
		Digest    string `json:"digest"`
		PK        string `json:"pk"`
		Signer    string `json:"signer"`
		Signature string `json:"signature"`
	} `json:"sig"`
}

func loadVectors(t *testing.T) vectors {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func bi(t *testing.T, s string) *big.Int {
	t.Helper()
	n, ok := new(big.Int).SetString(s, 10)
	if !ok {
		t.Fatalf("bad decimal %q", s)
	}
	return n
}

func h(s string) common.Hash { return common.HexToHash(s) }

func a(s string) common.Address { return common.HexToAddress(s) }

func must(t *testing.T, got common.Hash, err error) common.Hash {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return got
}

func eq(t *testing.T, got, want common.Hash) {
	t.Helper()
	if got != want {
		t.Fatalf("digest mismatch\n got  %s\n want %s", got, want)
	}
}

func TestVectors(t *testing.T) {
	v := loadVectors(t)
	vault := eip712.VaultDomain(v.ChainID, a(v.Vault))

	t.Run("ownerOp", func(t *testing.T) {
		data := hexutil.MustDecode(v.OwnerOp.Data)
		got, err := eip712.OwnerOpDigest(vault, data, bi(t, v.OwnerOp.Nonce), v.OwnerOp.Deadline)
		eq(t, must(t, got, err), h(v.OwnerOp.Digest))
	})

	intent := eip712.Intent{
		TaskID:          h(v.Intent.TaskID),
		SessionKey:      a(v.Intent.SessionKey),
		Budget:          bi(t, v.Intent.Budget),
		HotAllowance:    bi(t, v.Intent.HotAllowance),
		Expiry:          v.Intent.Expiry,
		MaxPerPurchase:  bi(t, v.Intent.MaxPerPurchase),
		ConstraintsHash: h(v.Intent.ConstraintsHash),
	}
	for _, m := range v.Intent.Merchants {
		intent.Merchants = append(intent.Merchants, a(m))
	}
	t.Run("intent", func(t *testing.T) {
		got, err := eip712.IntentStructHash(intent)
		eq(t, must(t, got, err), h(v.Intent.StructHash))
	})

	cart := eip712.Cart{
		TaskID:     h(v.Cart.TaskID),
		IntentHash: h(v.Cart.IntentHash),
		OrderID:    h(v.Cart.OrderID),
		Merchant:   a(v.Cart.Merchant),
		Amount:     bi(t, v.Cart.Amount),
		ItemsHash:  h(v.Cart.ItemsHash),
		FulfillBy:  v.Cart.FulfillBy,
		Expiry:     v.Cart.Expiry,
	}
	t.Run("cart", func(t *testing.T) {
		got, err := eip712.CartDigest(vault, cart)
		eq(t, must(t, got, err), h(v.Cart.Digest))
	})

	t.Run("sessionOp", func(t *testing.T) {
		got, err := eip712.SessionOpDigest(vault, h(v.SessionOp.TaskID), h(v.SessionOp.ActionHash),
			bi(t, v.SessionOp.Nonce), v.SessionOp.Deadline)
		eq(t, must(t, got, err), h(v.SessionOp.Digest))
	})

	t.Run("actions", func(t *testing.T) {
		ac := v.Actions
		got, err := eip712.ActionOpenChannel(a(ac.Payee), bi(t, ac.Deposit), h(ac.Salt))
		eq(t, must(t, got, err), h(ac.OpenChannel))
		got, err = eip712.ActionTopUpChannel(h(ac.ChannelID), bi(t, ac.TopUpAmount))
		eq(t, must(t, got, err), h(ac.TopUpChannel))
		got, err = eip712.ActionFundHot(bi(t, ac.FundHotAmount))
		eq(t, must(t, got, err), h(ac.FundHot))
		eq(t, eip712.ActionPayCart(h(ac.CartDigest)), h(ac.PayCart))
		// the cart digest the action commits to is the one computed from the cart itself
		eq(t, h(ac.CartDigest), h(v.Cart.Digest))
	})

	t.Run("voucher", func(t *testing.T) {
		d := eip712.ChannelDomain(v.ChainID, a(v.Channel))
		got, err := eip712.VoucherDigest(d, h(v.Voucher.ChannelID), bi(t, v.Voucher.Cumulative))
		eq(t, must(t, got, err), h(v.Voucher.Digest))
	})

	t.Run("transferAuth", func(t *testing.T) {
		ta := v.TransferAuth
		d := eip712.TokenDomain(v.ChainID, a(v.Token))
		eq(t, d.Separator(), h(ta.DomainSeparator))
		got, err := eip712.TransferAuthDigest(d, a(ta.From), a(ta.To), bi(t, ta.Value),
			ta.ValidAfter, ta.ValidBefore, h(ta.Nonce))
		eq(t, must(t, got, err), h(ta.TransferDigest))
		got, err = eip712.ReceiveAuthDigest(d, a(ta.From), a(ta.To), bi(t, ta.Value),
			ta.ValidAfter, ta.ValidBefore, h(ta.Nonce))
		eq(t, must(t, got, err), h(ta.ReceiveDigest))
	})

	t.Run("sig", func(t *testing.T) {
		pk, err := crypto.ToECDSA(bi(t, v.Sig.PK).FillBytes(make([]byte, 32)))
		if err != nil {
			t.Fatal(err)
		}
		digest := h(v.Sig.Digest)
		want := hexutil.MustDecode(v.Sig.Signature)
		got, err := eip712.Sign(digest, pk)
		if err != nil {
			t.Fatal(err)
		}
		if hexutil.Encode(got) != hexutil.Encode(want) {
			t.Fatalf("signature mismatch\n got  %x\n want %x", got, want)
		}
		rec, err := eip712.Recover(digest, want)
		if err != nil {
			t.Fatal(err)
		}
		if rec != a(v.Sig.Signer) {
			t.Fatalf("recovered %s, want %s", rec, v.Sig.Signer)
		}
	})
}

// TestOwnerOpDigest_knownAnswer hard-codes the vector asserted in AgentVault.Rules.t.sol.
func TestOwnerOpDigest_knownAnswer(t *testing.T) {
	vault := eip712.VaultDomain(44005, common.HexToAddress("0x000000000000000000000000000000000000fA17"))
	data := hexutil.MustDecode("0x16c38b3c0000000000000000000000000000000000000000000000000000000000000001") // setPaused(true)
	got, err := eip712.OwnerOpDigest(vault, data, big.NewInt(1), 2000000000)
	eq(t, must(t, got, err), h("0x210d62467f87eb218baad6a4c70d96cc938395588f4da28d7cf8a17af2ef746b"))
}

func TestDomains(t *testing.T) {
	addr := common.HexToAddress("0x1")
	for _, tc := range []struct {
		d       eip712.Domain
		name    string
		version string
	}{
		{eip712.VaultDomain(1, addr), "AgentVault", "1"},
		{eip712.ChannelDomain(1, addr), "EVM Payment Channel", "1"},
		{eip712.TokenDomain(1, addr), "tUSD8", "2"},
	} {
		if tc.d.Name != tc.name || tc.d.Version != tc.version || tc.d.ChainID != 1 || tc.d.VerifyingContract != addr {
			t.Fatalf("unexpected domain %+v", tc.d)
		}
	}
}

func TestSign_roundTrip(t *testing.T) {
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50; i++ {
		digest := crypto.Keccak256Hash([]byte{byte(i)})
		sig, err := eip712.Sign(digest, key)
		if err != nil {
			t.Fatal(err)
		}
		if len(sig) != 65 || (sig[64] != 27 && sig[64] != 28) {
			t.Fatalf("bad signature shape: len=%d v=%d", len(sig), sig[64])
		}
		if new(big.Int).SetBytes(sig[32:64]).Cmp(halfN) > 0 {
			t.Fatal("high-s signature produced")
		}
		rec, err := eip712.Recover(digest, sig)
		if err != nil {
			t.Fatal(err)
		}
		if rec != crypto.PubkeyToAddress(key.PublicKey) {
			t.Fatalf("recovered %s", rec)
		}
	}
}

var halfN = new(big.Int).Rsh(crypto.S256().Params().N, 1)

func TestRecover_rejects(t *testing.T) {
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	digest := crypto.Keccak256Hash([]byte("x"))
	sig, err := eip712.Sign(digest, key)
	if err != nil {
		t.Fatal(err)
	}
	withV := func(v byte) []byte {
		c := append([]byte(nil), sig...)
		c[64] = v
		return c
	}
	highS := func() []byte {
		c := append([]byte(nil), sig...)
		s := new(big.Int).Sub(crypto.S256().Params().N, new(big.Int).SetBytes(sig[32:64]))
		copy(c[32:64], common.LeftPadBytes(s.Bytes(), 32))
		c[64] = 27 + 28 - sig[64]
		return c
	}()
	for name, bad := range map[string][]byte{
		"64 bytes": sig[:64],
		"66 bytes": append(append([]byte(nil), sig...), 0),
		"nil":      nil,
		"v=0":      withV(0),
		"v=1":      withV(1),
		"v=29":     withV(29),
		"v=26":     withV(26),
		"high-s":   highS,
		"r=0":      append(make([]byte, 32), sig[32:]...),
	} {
		if _, err := eip712.Recover(digest, bad); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestAmountValidation(t *testing.T) {
	v := loadVectors(t)
	vault := eip712.VaultDomain(v.ChainID, a(v.Vault))
	chn := eip712.ChannelDomain(v.ChainID, a(v.Channel))
	tok := eip712.TokenDomain(v.ChainID, a(v.Token))

	u128Max := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 128), big.NewInt(1))
	u256Max := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 256), big.NewInt(1))
	over128 := new(big.Int).Add(u128Max, big.NewInt(1))
	over256 := new(big.Int).Add(u256Max, big.NewInt(1))
	neg := big.NewInt(-1)

	ok := big.NewInt(1)
	intentWith := func(budget, hot, maxPP *big.Int) func() error {
		return func() error {
			_, err := eip712.IntentStructHash(eip712.Intent{Budget: budget, HotAllowance: hot, MaxPerPurchase: maxPP})
			return err
		}
	}
	cartWith := func(amt *big.Int) func() error {
		return func() error { _, err := eip712.CartDigest(vault, eip712.Cart{Amount: amt}); return err }
	}
	nonceWith := func(n *big.Int) func() error {
		return func() error { _, err := eip712.OwnerOpDigest(vault, nil, n, 1); return err }
	}
	sessWith := func(n *big.Int) func() error {
		return func() error { _, err := eip712.SessionOpDigest(vault, common.Hash{}, common.Hash{}, n, 1); return err }
	}
	vouchWith := func(c *big.Int) func() error {
		return func() error { _, err := eip712.VoucherDigest(chn, common.Hash{}, c); return err }
	}
	xferWith := func(val *big.Int) func() error {
		return func() error {
			_, err := eip712.TransferAuthDigest(tok, common.Address{}, common.Address{}, val, 0, 1, common.Hash{})
			return err
		}
	}
	recvWith := func(val *big.Int) func() error {
		return func() error {
			_, err := eip712.ReceiveAuthDigest(tok, common.Address{}, common.Address{}, val, 0, 1, common.Hash{})
			return err
		}
	}
	openWith := func(d *big.Int) func() error {
		return func() error { _, err := eip712.ActionOpenChannel(common.Address{}, d, common.Hash{}); return err }
	}
	topWith := func(d *big.Int) func() error {
		return func() error { _, err := eip712.ActionTopUpChannel(common.Hash{}, d); return err }
	}
	hotWith := func(d *big.Int) func() error {
		return func() error { _, err := eip712.ActionFundHot(d); return err }
	}

	type tc struct {
		name string
		call func() error
		want error
	}
	var cases []tc
	add := func(name string, mk func(*big.Int) func() error, top, over *big.Int) {
		cases = append(cases,
			tc{name + "/nil", mk(nil), eip712.ErrNilAmount},
			tc{name + "/negative", mk(neg), eip712.ErrNegativeAmount},
			tc{name + "/overflow", mk(over), eip712.ErrAmountOverflow},
			tc{name + "/max ok", mk(top), nil},
			tc{name + "/zero ok", mk(big.NewInt(0)), nil},
		)
	}
	add("cart.amount", cartWith, u128Max, over128)
	add("voucher.cumulative", vouchWith, u128Max, over128)
	add("openChannel.deposit", openWith, u128Max, over128)
	add("topUpChannel.amount", topWith, u128Max, over128)
	add("fundHot.amount", hotWith, u128Max, over128)
	add("ownerOp.nonce", nonceWith, u256Max, over256)
	add("sessionOp.nonce", sessWith, u256Max, over256)
	add("transferAuth.value", xferWith, u256Max, over256)
	add("receiveAuth.value", recvWith, u256Max, over256)
	add("intent.budget", func(x *big.Int) func() error { return intentWith(x, ok, ok) }, u128Max, over128)
	add("intent.hotAllowance", func(x *big.Int) func() error { return intentWith(ok, x, ok) }, u128Max, over128)
	add("intent.maxPerPurchase", func(x *big.Int) func() error { return intentWith(ok, ok, x) }, u128Max, over128)

	for _, c := range cases {
		err := c.call()
		if c.want == nil {
			if err != nil {
				t.Errorf("%s: unexpected error %v", c.name, err)
			}
			continue
		}
		if !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
	}

	// the field name is wrapped into the message
	if err := cartWith(nil)(); err == nil || !strings.Contains(err.Error(), "cart.amount") {
		t.Errorf("error should name the field, got %v", err)
	}
}
