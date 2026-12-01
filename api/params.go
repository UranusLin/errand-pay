package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"

	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

const (
	maxBodyBytes   = 64 << 10
	maxAmountChars = 40
	maxUint256Len  = 78
	maxKeyLen      = 128
)

var (
	maxUint128 = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 128), big.NewInt(1))
	maxUint256 = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 256), big.NewInt(1))
)

// paramError is a client input error; its message is safe to return.
type paramError struct{ msg string }

func (e *paramError) Error() string { return e.msg }

func perr(format string, a ...any) error { return &paramError{msg: fmt.Sprintf(format, a...)} }

func digitsOnly(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// parseAmount accepts a plain decimal string up to 2^128-1.
func parseAmount(field, s string) (*big.Int, error) {
	if len(s) > maxAmountChars || !digitsOnly(s) {
		return nil, perr("%s must be a non-negative decimal integer string of at most %d digits", field, maxAmountChars)
	}
	n, _ := new(big.Int).SetString(s, 10)
	if n.Cmp(maxUint128) > 0 {
		return nil, perr("%s exceeds 2^128-1", field)
	}
	return n, nil
}

// parseUint256 is parseAmount with the uint256 range (nonces).
func parseUint256(field, s string) (*big.Int, error) {
	if len(s) > maxUint256Len || !digitsOnly(s) {
		return nil, perr("%s must be a non-negative decimal integer string", field)
	}
	n, _ := new(big.Int).SetString(s, 10)
	if n.Cmp(maxUint256) > 0 {
		return nil, perr("%s exceeds 2^256-1", field)
	}
	return n, nil
}

func parseU64(field, s string) (uint64, error) {
	if len(s) > 20 || !digitsOnly(s) {
		return 0, perr("%s must be a non-negative decimal integer string", field)
	}
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0, perr("%s exceeds 2^64-1", field)
	}
	return n, nil
}

func isHex(s string) bool {
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

func parseAddress(field, s string) (common.Address, error) {
	if len(s) != 42 || s[:2] != "0x" || !isHex(s[2:]) {
		return common.Address{}, perr("%s must be a 0x-prefixed 20-byte hex address", field)
	}
	return common.HexToAddress(s), nil
}

func parseHash(field, s string) (common.Hash, error) {
	if len(s) != 66 || s[:2] != "0x" || !isHex(s[2:]) {
		return common.Hash{}, perr("%s must be a 0x-prefixed 32-byte hex string", field)
	}
	return common.HexToHash(s), nil
}

func parseHexBytes(field, s string) ([]byte, error) {
	b, err := hexutil.Decode(s)
	if err != nil || len(b) == 0 {
		return nil, perr("%s must be a non-empty 0x-prefixed hex string", field)
	}
	return b, nil
}

func parseSignature(field, s string) ([]byte, error) {
	b, err := parseHexBytes(field, s)
	if err != nil {
		return nil, err
	}
	if len(b) != 65 {
		return nil, perr("%s must be 65 bytes", field)
	}
	return b, nil
}

// validKey reports whether k is 1-128 visible ASCII characters.
func validKey(k string) bool {
	if k == "" || len(k) > maxKeyLen {
		return false
	}
	for i := range len(k) {
		if k[i] < 0x21 || k[i] > 0x7e {
			return false
		}
	}
	return true
}

// decodeStrict decodes exactly one JSON value into v, rejecting unknown fields
// and trailing data.
func decodeStrict(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return perr("invalid JSON: %s", jsonMsg(err))
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return perr("invalid JSON: unexpected data after the value")
	}
	return nil
}

// jsonMsg trims encoding/json errors to something safe and short.
func jsonMsg(err error) string {
	var ute *json.UnmarshalTypeError
	if errors.As(err, &ute) {
		return fmt.Sprintf("field %q has the wrong type", ute.Field)
	}
	msg := err.Error()
	if len(msg) > 120 {
		msg = msg[:120]
	}
	return msg
}

// readBody reads the (already size-capped) body. ok is false when a problem
// was written.
func readBody(w http.ResponseWriter, r *http.Request, allowEmpty bool) ([]byte, bool) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			problem(w, r, http.StatusRequestEntityTooLarge, "body-too-large", "Request Entity Too Large", "request body exceeds 64 KiB")
			return nil, false
		}
		badRequest(w, r, "could not read the request body")
		return nil, false
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		if allowEmpty {
			return []byte("{}"), true
		}
		badRequest(w, r, "request body is required")
		return nil, false
	}
	return raw, true
}

// decodeBody reads and strictly decodes the body into v.
func decodeBody(w http.ResponseWriter, r *http.Request, v any, allowEmpty bool) bool {
	raw, ok := readBody(w, r, allowEmpty)
	if !ok {
		return false
	}
	if err := decodeStrict(raw, v); err != nil {
		badRequest(w, r, err.Error())
		return false
	}
	return true
}

type u64Flex string

// UnmarshalJSON accepts a decimal string or a plain JSON integer.
func (u *u64Flex) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return err
		}
		*u = u64Flex(str)
		return nil
	}
	*u = u64Flex(s)
	return nil
}

// ---- owner ops ----

type opBuilder func(raw json.RawMessage) ([]byte, error)

// ownerOps maps each allow-listed op name to a builder of its calldata from
// named JSON params.
var ownerOps = map[string]opBuilder{
	"setRules": func(raw json.RawMessage) ([]byte, error) {
		var p struct {
			DailyLimit, AutoApproveThreshold string
			Paused                           *bool
		}
		if err := decodeStrict(raw, &p); err != nil {
			return nil, err
		}
		dl, err := parseAmount("dailyLimit", p.DailyLimit)
		if err != nil {
			return nil, err
		}
		aa, err := parseAmount("autoApproveThreshold", p.AutoApproveThreshold)
		if err != nil {
			return nil, err
		}
		if p.Paused == nil {
			return nil, perr("paused is required")
		}
		return vaultops.SetRules(dl, aa, *p.Paused)
	},
	"setPayee": func(raw json.RawMessage) ([]byte, error) {
		var p struct {
			Payee   string
			Allowed *bool
		}
		if err := decodeStrict(raw, &p); err != nil {
			return nil, err
		}
		a, err := parseAddress("payee", p.Payee)
		if err != nil {
			return nil, err
		}
		if p.Allowed == nil {
			return nil, perr("allowed is required")
		}
		return vaultops.SetPayee(a, *p.Allowed)
	},
	"setPaused": func(raw json.RawMessage) ([]byte, error) {
		var p struct{ Paused *bool }
		if err := decodeStrict(raw, &p); err != nil {
			return nil, err
		}
		if p.Paused == nil {
			return nil, perr("paused is required")
		}
		return vaultops.SetPaused(*p.Paused)
	},
	"withdraw": func(raw json.RawMessage) ([]byte, error) {
		var p struct{ To, Amount string }
		if err := decodeStrict(raw, &p); err != nil {
			return nil, err
		}
		to, err := parseAddress("to", p.To)
		if err != nil {
			return nil, err
		}
		amt, err := parseAmount("amount", p.Amount)
		if err != nil {
			return nil, err
		}
		return vaultops.Withdraw(to, amt)
	},
	"createTask":          buildCreateTask,
	"revokeTask":          hashOp("taskId", vaultops.RevokeTask),
	"closeTask":           hashOp("taskId", vaultops.CloseTask),
	"requestCloseChannel": hashOp("channelId", vaultops.RequestCloseChannel),
	"approve":             idOp(vaultops.Approve),
	"reject":              idOp(vaultops.Reject),
	"confirmOrder":        hashOp("orderKey", vaultops.ConfirmOrder),
	"disputeOrder":        hashOp("orderKey", vaultops.DisputeOrder),
}

func hashOp(field string, build func(common.Hash) ([]byte, error)) opBuilder {
	return func(raw json.RawMessage) ([]byte, error) {
		var p map[string]string
		if err := decodeStrict(raw, &p); err != nil {
			return nil, err
		}
		if len(p) != 1 {
			return nil, perr("params must contain exactly %q", field)
		}
		v, ok := p[field]
		if !ok {
			return nil, perr("params must contain exactly %q", field)
		}
		h, err := parseHash(field, v)
		if err != nil {
			return nil, err
		}
		return build(h)
	}
}

func idOp(build func(*big.Int) ([]byte, error)) opBuilder {
	return func(raw json.RawMessage) ([]byte, error) {
		var p struct{ ID string }
		if err := decodeStrict(raw, &p); err != nil {
			return nil, err
		}
		id, err := parseAmount("id", p.ID)
		if err != nil {
			return nil, err
		}
		return build(id)
	}
}

func buildCreateTask(raw json.RawMessage) ([]byte, error) {
	var p struct {
		TaskID, SessionKey, Budget, HotAllowance string
		Expiry                                   u64Flex
		Merchants                                []string
		MaxPerPurchase, ConstraintsHash          string
	}
	if err := decodeStrict(raw, &p); err != nil {
		return nil, err
	}
	var in eip712.Intent
	var err error
	if in.TaskID, err = parseHash("taskId", p.TaskID); err != nil {
		return nil, err
	}
	if in.SessionKey, err = parseAddress("sessionKey", p.SessionKey); err != nil {
		return nil, err
	}
	if in.Budget, err = parseAmount("budget", p.Budget); err != nil {
		return nil, err
	}
	if in.HotAllowance, err = parseAmount("hotAllowance", p.HotAllowance); err != nil {
		return nil, err
	}
	if in.Expiry, err = parseU64("expiry", string(p.Expiry)); err != nil {
		return nil, err
	}
	if p.Merchants == nil {
		return nil, perr("merchants is required (use [] for none)")
	}
	if len(p.Merchants) > vaultops.MaxMerchants {
		return nil, perr("merchants has more than %d entries", vaultops.MaxMerchants)
	}
	for i, m := range p.Merchants {
		a, err := parseAddress(fmt.Sprintf("merchants[%d]", i), m)
		if err != nil {
			return nil, err
		}
		in.Merchants = append(in.Merchants, a)
	}
	if in.MaxPerPurchase, err = parseAmount("maxPerPurchase", p.MaxPerPurchase); err != nil {
		return nil, err
	}
	if in.ConstraintsHash, err = parseHash("constraintsHash", p.ConstraintsHash); err != nil {
		return nil, err
	}
	return vaultops.CreateTask(in)
}

// ---- session actions ----

func parseAction(raw json.RawMessage) (vaultops.Action, error) {
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, perr("action must be an object with a type")
	}
	switch head.Type {
	case "openChannel":
		var p struct{ Type, Payee, Deposit, Salt string }
		if err := decodeStrict(raw, &p); err != nil {
			return nil, err
		}
		payee, err := parseAddress("payee", p.Payee)
		if err != nil {
			return nil, err
		}
		dep, err := parseAmount("deposit", p.Deposit)
		if err != nil {
			return nil, err
		}
		salt, err := parseHash("salt", p.Salt)
		if err != nil {
			return nil, err
		}
		return vaultops.OpenChannel{Payee: payee, Deposit: dep, Salt: salt}, nil
	case "topUpChannel":
		var p struct{ Type, ChannelID, Amount string }
		if err := decodeStrict(raw, &p); err != nil {
			return nil, err
		}
		id, err := parseHash("channelId", p.ChannelID)
		if err != nil {
			return nil, err
		}
		amt, err := parseAmount("amount", p.Amount)
		if err != nil {
			return nil, err
		}
		return vaultops.TopUpChannel{ChannelID: id, Amount: amt}, nil
	case "fundHot":
		var p struct{ Type, Amount string }
		if err := decodeStrict(raw, &p); err != nil {
			return nil, err
		}
		amt, err := parseAmount("amount", p.Amount)
		if err != nil {
			return nil, err
		}
		return vaultops.FundHot{Amount: amt}, nil
	case "payCart":
		return parsePayCart(raw)
	default:
		return nil, perr("action.type must be one of openChannel, topUpChannel, fundHot, payCart")
	}
}

func parsePayCart(raw json.RawMessage) (vaultops.Action, error) {
	var p struct {
		Type string
		Cart struct {
			TaskID, IntentHash, OrderID, Merchant, Amount, ItemsHash string
			FulfillBy, Expiry                                        u64Flex
		}
		MerchantSig string
	}
	if err := decodeStrict(raw, &p); err != nil {
		return nil, err
	}
	var c eip712.Cart
	var err error
	if c.TaskID, err = parseHash("cart.taskId", p.Cart.TaskID); err != nil {
		return nil, err
	}
	if c.IntentHash, err = parseHash("cart.intentHash", p.Cart.IntentHash); err != nil {
		return nil, err
	}
	if c.OrderID, err = parseHash("cart.orderId", p.Cart.OrderID); err != nil {
		return nil, err
	}
	if c.Merchant, err = parseAddress("cart.merchant", p.Cart.Merchant); err != nil {
		return nil, err
	}
	if c.Amount, err = parseAmount("cart.amount", p.Cart.Amount); err != nil {
		return nil, err
	}
	if c.ItemsHash, err = parseHash("cart.itemsHash", p.Cart.ItemsHash); err != nil {
		return nil, err
	}
	if c.FulfillBy, err = parseU64("cart.fulfillBy", string(p.Cart.FulfillBy)); err != nil {
		return nil, err
	}
	if c.Expiry, err = parseU64("cart.expiry", string(p.Cart.Expiry)); err != nil {
		return nil, err
	}
	sig, err := parseSignature("merchantSig", p.MerchantSig)
	if err != nil {
		return nil, err
	}
	return vaultops.PayCart{Cart: c, MerchantSig: sig}, nil
}
