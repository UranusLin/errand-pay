package commerce

import (
	"math/big"
	"math/rand"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func baseConstraints() Constraints {
	return Constraints{
		Kind: "flight", Origin: "TPE", Destination: "NRT", Date: "2026-12-20",
		Cabin: "economy", Adults: 1, MaxStops: 0, Note: "window seat if possible",
	}
}

func baseItem() FlightItem {
	return FlightItem{
		OfferID: "off_123", Origin: "TPE", Destination: "NRT", Date: "2026-12-20", Cabin: "economy",
		Adults: 1, Stops: 0, DepartAt: "2026-12-20T08:30:00+08:00", ArriveAt: "2026-12-20T12:45:00+09:00",
		Carrier: "JL", FlightNumber: "JL802", PriceUSD: "268.00", Rate: "0.01",
	}
}

// Goldens: `cast keccak '<json>'` over the exact JSON strings below.
const (
	constraintsJSON = `{"kind":"flight","origin":"TPE","destination":"NRT","date":"2026-12-20","cabin":"economy","adults":1,"maxStops":0,"note":"window seat if possible"}`
	constraintsHash = "0x7782a8e977dd1e1bba1a7b42c8c75c5a45796facc79b358d064670951987917e"
	itemJSON        = `{"offerId":"off_123","origin":"TPE","destination":"NRT","date":"2026-12-20","cabin":"economy","adults":1,"stops":0,"departAt":"2026-12-20T08:30:00+08:00","arriveAt":"2026-12-20T12:45:00+09:00","carrier":"JL","flightNumber":"JL802","priceUsd":"268.00","rate":"0.01"}`
	itemHash        = "0xb3a05ca7d1f2eafa20cba644c6f6071b3fb5e61eb3aaeaa8cead8947902c04e5"
)

func TestConstraintsHash_stableAndFieldSensitive(t *testing.T) {
	c := baseConstraints()
	got, err := c.CanonicalJSON()
	require.NoError(t, err)
	require.Equal(t, constraintsJSON, string(got))
	require.Equal(t, constraintsHash, c.Hash().Hex())

	mut := map[string]func(*Constraints){
		"kind":        func(c *Constraints) { c.Kind = "hotel" },
		"origin":      func(c *Constraints) { c.Origin = "TSA" },
		"destination": func(c *Constraints) { c.Destination = "KIX" },
		"date":        func(c *Constraints) { c.Date = "2026-12-21" },
		"cabin":       func(c *Constraints) { c.Cabin = "business" },
		"adults":      func(c *Constraints) { c.Adults = 2 },
		"maxStops":    func(c *Constraints) { c.MaxStops = 1 },
		"note":        func(c *Constraints) { c.Note = "x" },
	}
	for name, f := range mut {
		m := baseConstraints()
		f(&m)
		require.NotEqual(t, c.Hash(), m.Hash(), name)
	}
}

func TestConstraintsHash_inputKeyOrderIrrelevant(t *testing.T) {
	// Decoding JSON with shuffled keys yields the same struct, hence the same hash.
	in := `{"note":"window seat if possible","maxStops":0,"adults":1,"cabin":"economy","date":"2026-12-20","destination":"NRT","origin":"TPE","kind":"flight"}`
	c, err := ParseConstraints([]byte(in))
	require.NoError(t, err)
	require.Equal(t, baseConstraints().Hash(), c.Hash())
}

func TestCanonicalJSON_noHTMLEscapeNoNewline(t *testing.T) {
	c := baseConstraints()
	c.Note = `a<b>&"c" é 日本`
	b, err := c.CanonicalJSON()
	require.NoError(t, err)
	require.Contains(t, string(b), `"note":"a<b>&\"c\" é 日本"`)
	require.False(t, strings.HasSuffix(string(b), "\n"))
}

func TestFlightItemHash_golden(t *testing.T) {
	i := baseItem()
	b, err := i.CanonicalJSON()
	require.NoError(t, err)
	require.Equal(t, itemJSON, string(b))
	require.Equal(t, itemHash, i.Hash().Hex())
	require.True(t, ItemsHashMatches(i, common.HexToHash(itemHash)))
	i.Carrier = "NH"
	require.False(t, ItemsHashMatches(i, common.HexToHash(itemHash)))
}

func TestConstraintsValidate_table(t *testing.T) {
	require.NoError(t, baseConstraints().Validate())
	cases := map[string]func(*Constraints){
		"kind":          func(c *Constraints) { c.Kind = "hotel" },
		"origin lower":  func(c *Constraints) { c.Origin = "tpe" },
		"origin short":  func(c *Constraints) { c.Origin = "TP" },
		"origin digits": func(c *Constraints) { c.Origin = "T1E" },
		"dest long":     func(c *Constraints) { c.Destination = "NRTX" },
		"same":          func(c *Constraints) { c.Destination = "TPE" },
		"date format":   func(c *Constraints) { c.Date = "2026/12/20" },
		"date fake":     func(c *Constraints) { c.Date = "2026-02-30" },
		"date nopad":    func(c *Constraints) { c.Date = "2026-2-3" },
		"cabin":         func(c *Constraints) { c.Cabin = "Economy" },
		"adults 0":      func(c *Constraints) { c.Adults = 0 },
		"adults 5":      func(c *Constraints) { c.Adults = 5 },
		"stops -1":      func(c *Constraints) { c.MaxStops = -1 },
		"stops 3":       func(c *Constraints) { c.MaxStops = 3 },
		"note long":     func(c *Constraints) { c.Note = strings.Repeat("a", 281) },
		"note ctrl":     func(c *Constraints) { c.Note = "a\nb" },
		"note nul":      func(c *Constraints) { c.Note = "a\x00" },
		"note U+2028":   func(c *Constraints) { c.Note = "a\u2028b" },
		"note U+2029":   func(c *Constraints) { c.Note = "a\u2029b" },
		"note ZWSP":     func(c *Constraints) { c.Note = "a\u200bb" },
		"note bidi":     func(c *Constraints) { c.Note = "a\u202eb" },
		"note DEL":      func(c *Constraints) { c.Note = "a\x7fb" },
		"note bad utf8": func(c *Constraints) { c.Note = "a\xffb" },
		"note lead sp":  func(c *Constraints) { c.Note = " a" },
		"note trail sp": func(c *Constraints) { c.Note = "a\u00a0" },
	}
	for name, f := range cases {
		c := baseConstraints()
		f(&c)
		require.Error(t, c.Validate(), name)
	}
	ok := baseConstraints()
	ok.Note = strings.Repeat("日", 280)
	require.NoError(t, ok.Validate())
	for _, cab := range []string{"economy", "premium_economy", "business", "first"} {
		c := baseConstraints()
		c.Cabin = cab
		require.NoError(t, c.Validate(), cab)
	}
	c := baseConstraints()
	c.Adults, c.MaxStops = 4, 2
	require.NoError(t, c.Validate())
}

func TestNormalizeConstraints(t *testing.T) {
	c := NormalizeConstraints(Constraints{
		Kind: " flight ", Origin: " tpe", Destination: "nrt ", Date: " 2026-12-20 ",
		Cabin: " Economy ", Adults: 1, Note: " hi ",
	})
	require.NoError(t, c.Validate())
	require.Equal(t, "TPE", c.Origin)
	require.Equal(t, "economy", c.Cabin)
}

func TestFlightItemValidate_table(t *testing.T) {
	require.NoError(t, baseItem().Validate())
	cases := map[string]func(*FlightItem){
		"offer":              func(i *FlightItem) { i.OfferID = "" },
		"origin":             func(i *FlightItem) { i.Origin = "tpe" },
		"same":               func(i *FlightItem) { i.Destination = "TPE" },
		"date":               func(i *FlightItem) { i.Date = "2026-13-01" },
		"cabin":              func(i *FlightItem) { i.Cabin = "coach" },
		"adults":             func(i *FlightItem) { i.Adults = 0 },
		"stops":              func(i *FlightItem) { i.Stops = 6 },
		"stops neg":          func(i *FlightItem) { i.Stops = -1 },
		"depart":             func(i *FlightItem) { i.DepartAt = "2026-12-20 08:30" },
		"arrive":             func(i *FlightItem) { i.ArriveAt = "" },
		"price 1dp":          func(i *FlightItem) { i.PriceUSD = "268.0" },
		"price 3dp":          func(i *FlightItem) { i.PriceUSD = "268.001" },
		"price neg":          func(i *FlightItem) { i.PriceUSD = "-1.00" },
		"price int":          func(i *FlightItem) { i.PriceUSD = "268" },
		"price exp":          func(i *FlightItem) { i.PriceUSD = "1e2" },
		"rate zero":          func(i *FlightItem) { i.Rate = "0" },
		"rate 7dp":           func(i *FlightItem) { i.Rate = "0.0000001" },
		"rate empty":         func(i *FlightItem) { i.Rate = "" },
		"rate trailing zero": func(i *FlightItem) { i.Rate = "0.010" },
		"rate 1.0":           func(i *FlightItem) { i.Rate = "1.0" },
		"rate leading zero":  func(i *FlightItem) { i.Rate = "01" },
		"price leading zero": func(i *FlightItem) { i.PriceUSD = "007.00" },
		"offer chars":        func(i *FlightItem) { i.OfferID = "off 1" },
		"offer U+2028":       func(i *FlightItem) { i.OfferID = "off\u2028" },
		"offer long":         func(i *FlightItem) { i.OfferID = strings.Repeat("a", 129) },
		"offer unicode":      func(i *FlightItem) { i.OfferID = "off_é" },
		"carrier empty":      func(i *FlightItem) { i.Carrier = "" },
		"carrier lower":      func(i *FlightItem) { i.Carrier = "jl" },
		"carrier long":       func(i *FlightItem) { i.Carrier = "JLXX" },
		"flightno empty":     func(i *FlightItem) { i.FlightNumber = "" },
		"flightno space":     func(i *FlightItem) { i.FlightNumber = "JL 802" },
		"flightno long":      func(i *FlightItem) { i.FlightNumber = "JL1234567" },
		"depart fraction":    func(i *FlightItem) { i.DepartAt = "2026-12-20T08:30:00.5+08:00" },
		"depart no offset":   func(i *FlightItem) { i.DepartAt = "2026-12-20T08:30:00" },
		"depart lower z":     func(i *FlightItem) { i.ArriveAt = "2026-12-20T08:30:00z" },
	}
	for name, f := range cases {
		i := baseItem()
		f(&i)
		require.Error(t, i.Validate(), name)
	}
	i := baseItem()
	i.PriceUSD, i.Rate = "0.00", "1"
	require.NoError(t, i.Validate())
	i.PriceUSD, i.Rate = "0.50", "0.01"
	require.NoError(t, i.Validate())
	i.DepartAt, i.ArriveAt = "2026-12-20T00:30:00Z", "2026-12-20T05:00:00-05:00"
	require.NoError(t, i.Validate())
}

func TestSatisfies_table(t *testing.T) {
	c := baseConstraints()
	require.NoError(t, baseItem().Satisfies(c))

	cases := []struct {
		name  string
		mut   func(*FlightItem)
		field string
	}{
		{"origin", func(i *FlightItem) { i.Origin = "TSA" }, "origin"},
		{"destination", func(i *FlightItem) { i.Destination = "KIX" }, "destination"},
		{"date", func(i *FlightItem) { i.Date = "2026-12-21" }, "date"},
		{"departAt other day", func(i *FlightItem) { i.DepartAt = "2026-12-21T08:30:00+08:00" }, "departAt"},
		{"departAt bad", func(i *FlightItem) { i.DepartAt = "junk" }, "departAt"},
		{"cabin", func(i *FlightItem) { i.Cabin = "business" }, "cabin"},
		{"adults", func(i *FlightItem) { i.Adults = 2 }, "adults"},
		{"stops", func(i *FlightItem) { i.Stops = 1 }, "stops"},
	}
	for _, tc := range cases {
		i := baseItem()
		tc.mut(&i)
		err := i.Satisfies(c)
		var me *MismatchError
		require.ErrorAs(t, err, &me, tc.name)
		require.Equal(t, tc.field, me.Field, tc.name)
	}

	// Local date as written in the timestamp's own offset: 00:30+08:00 is still Dec 20
	// locally even though it is Dec 19 in UTC.
	i := baseItem()
	i.DepartAt = "2026-12-20T00:30:00+08:00"
	require.NoError(t, i.Satisfies(c))

	// Other direction: 23:30-05:00 is Dec 21 in UTC but still Dec 20 in its own offset.
	i = baseItem()
	i.DepartAt = "2026-12-20T23:30:00-05:00"
	require.NoError(t, i.Satisfies(c))

	// stops within max is fine
	c.MaxStops = 2
	i = baseItem()
	i.Stops = 2
	require.NoError(t, i.Satisfies(c))
	i.Stops = 3
	require.Error(t, i.Satisfies(c))

	var me *MismatchError
	i = baseItem()
	i.Origin = "TSA"
	require.ErrorAs(t, i.Satisfies(baseConstraints()), &me)
	require.Equal(t, "TPE", me.Want)
	require.Equal(t, "TSA", me.Got)
	require.Contains(t, me.Error(), "origin")
}

func TestToBaseUnits_table(t *testing.T) {
	ok := []struct{ usd, rate, want string }{
		{"268.00", "0.01", "2680000"},
		{"0.01", "0.01", "100"},
		{"0.00", "0.01", "0"},
		{"1", "1", "1000000"},
		{"1.5", "2", "3000000"},
		{"0.01", "0.000001", "0"}, // 0.00000001 * 1e6 = 0.01 -> 0
		{"0.50", "0.000001", "1"}, // 0.5 exactly -> half up
		{"0.49", "0.000001", "0"}, // 0.49 -> 0
		{"1.51", "0.000001", "2"}, // 1.51 -> 2
		{"1.50", "0.000001", "2"}, // 1.5 -> 2
		{"1.49", "0.000001", "1"}, // 1.49 -> 1
		{"0.05", "0.00001", "1"},  // 0.5 -> 1
		{"0.04", "0.00001", "0"},  // 0.4 -> 0
	}
	for _, tc := range ok {
		got, err := ToBaseUnits(tc.usd, tc.rate)
		require.NoError(t, err, tc.usd+"x"+tc.rate)
		require.Equal(t, tc.want, got.String(), tc.usd+"x"+tc.rate)
	}

	bad := []struct {
		usd, rate string
		err       error
	}{
		{"0.005", "0.01", ErrBadAmount},
		{"-1.00", "0.01", ErrBadAmount},
		{"+1.00", "0.01", ErrBadAmount},
		{"1e2", "0.01", ErrBadAmount},
		{" 1.00", "0.01", ErrBadAmount},
		{"1.00 ", "0.01", ErrBadAmount},
		{"", "0.01", ErrBadAmount},
		{".", "0.01", ErrBadAmount},
		{"1.", "0.01", ErrBadAmount},
		{".5", "0.01", ErrBadAmount},
		{"1,0", "0.01", ErrBadAmount},
		{"abc", "0.01", ErrBadAmount},
		{"1.00", "0", ErrBadRate},
		{"1.00", "0.0", ErrBadRate},
		{"1.00", "-0.01", ErrBadRate},
		{"1.00", "0.0000001", ErrBadRate},
		{"1.00", "", ErrBadRate},
		{"1.00", "1e-2", ErrBadRate},
		{"1.00", " 0.01", ErrBadRate},
		{"1.00", "+0.01", ErrBadRate},
	}
	for _, tc := range bad {
		_, err := ToBaseUnits(tc.usd, tc.rate)
		require.ErrorIs(t, err, tc.err, tc.usd+"|"+tc.rate)
	}
}

func TestToBaseUnits_overflow(t *testing.T) {
	max128 := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 128), big.NewInt(1))
	// max128 / 1e6 = 340282366920938463463374607431768.211455, so at rate 1 the largest
	// 2-dp amount that fits is ...768.21 and ...768.22 overflows.
	got, err := ToBaseUnits("340282366920938463463374607431768.21", "1")
	require.NoError(t, err)
	require.True(t, got.Cmp(max128) <= 0)
	_, err = ToBaseUnits("340282366920938463463374607431768.22", "1")
	require.ErrorIs(t, err, ErrOverflow)
	_, err = ToBaseUnits("99999999999999999999999999999999999999999999.00", "1")
	require.ErrorIs(t, err, ErrOverflow)
}

func TestToBaseUnits_exactMaxBoundary(t *testing.T) {
	// usd=340282366920938463463374607431768211455 (integer) at rate 0.000001 -> *1e6*1e-6 = same integer = max.
	got, err := ToBaseUnits("340282366920938463463374607431768211455.00", "0.000001")
	require.NoError(t, err)
	require.Equal(t, "340282366920938463463374607431768211455", got.String())
	_, err = ToBaseUnits("340282366920938463463374607431768211456.00", "0.000001")
	require.ErrorIs(t, err, ErrOverflow)
}

func TestToBaseUnits_property(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	rates := []string{"0.01", "0.1", "1", "0.000001", "0.123457", "3.141593", "100", "0.5"}
	for n := 0; n < 5000; n++ {
		cents := rng.Int63n(1_000_000_000_000)
		usd := centsString(cents)
		rate := rates[rng.Intn(len(rates))]
		got, err := ToBaseUnits(usd, rate)
		require.NoError(t, err)

		// independent: cents * rateMicro * 1e6 / (100 * 1e6) -> (cents * rateMicro) / 100, half up.
		rm := rateMicro(rate)
		num := new(big.Int).Mul(big.NewInt(cents), rm)
		q, r := new(big.Int).QuoRem(num, big.NewInt(100), new(big.Int))
		if new(big.Int).Mul(r, big.NewInt(2)).Cmp(big.NewInt(100)) >= 0 {
			q.Add(q, big.NewInt(1))
		}
		require.Equal(t, q.String(), got.String(), usd+"x"+rate)
	}
}

func centsString(c int64) string {
	b := big.NewInt(c)
	s := b.String()
	for len(s) < 3 {
		s = "0" + s
	}
	return s[:len(s)-2] + "." + s[len(s)-2:]
}

// rateMicro returns rate * 1e6 as an integer (rate has <= 6 dp).
func rateMicro(rate string) *big.Int {
	whole, frac, _ := strings.Cut(rate, ".")
	frac += strings.Repeat("0", 6-len(frac))
	v, _ := new(big.Int).SetString(whole+frac, 10)
	return v
}

func TestFormatDual(t *testing.T) {
	cases := []struct {
		usd, base, rate, want string
	}{
		{"268.00", "2680000", "0.01", "$268.00 → 2.68 tUSD8 (demo rate 1:100)"},
		{"1268.00", "12680000", "0.01", "$1,268.00 → 12.68 tUSD8 (demo rate 1:100)"},
		{"1234567.89", "12345678900", "0.01", "$1,234,567.89 → 12345.6789 tUSD8 (demo rate 1:100)"},
		{"0.01", "100", "0.01", "$0.01 → 0.0001 tUSD8 (demo rate 1:100)"},
		{"0.00", "0", "0.01", "$0.00 → 0.00 tUSD8 (demo rate 1:100)"},
		{"1.23", "12345678", "0.01", "$1.23 → 12.345678 tUSD8 (demo rate 1:100)"},
		{"5.00", "5000000", "1", "$5.00 → 5.00 tUSD8 (demo rate 1:1)"},
		{"5.00", "50000", "0.01", "$5.00 → 0.05 tUSD8 (demo rate 1:100)"},
		{"5.00", "1666650", "0.333333", "$5.00 → 1.66665 tUSD8 (demo rate 0.333333)"},
		{"5.00", "10000000", "2", "$5.00 → 10.00 tUSD8 (demo rate 2)"},
		{"999.00", "1000000", "0.001001", "$999.00 → 1.00 tUSD8 (demo rate 0.001001)"},
	}
	for _, tc := range cases {
		b, _ := new(big.Int).SetString(tc.base, 10)
		require.Equal(t, tc.want, FormatDual(tc.usd, b, tc.rate), tc.want)
	}
}

func TestOrderID_matchesSolidityEncoding(t *testing.T) {
	// Golden computed independently with Foundry cast:
	//   cast keccak "quote-1"
	//     -> 0x39e2638ff150f4fca2cf191e5f27a7af42f730a378fe07dc53819825c48c6a07
	//   cast abi-encode "f(address,bytes32)" 0x1111111111111111111111111111111111111111 \
	//        0x39e2638ff150f4fca2cf191e5f27a7af42f730a378fe07dc53819825c48c6a07
	//     -> 0x000000000000000000000000111111111111111111111111111111111111111139e2638f...6a07
	//   cast keccak <that encoding>
	//     -> 0x5fe152af0c406d17c428818bbd6457a8ce19906fffdeb1b12611d74e46da737f
	m := common.HexToAddress("0x1111111111111111111111111111111111111111")
	require.Equal(t, "0x5fe152af0c406d17c428818bbd6457a8ce19906fffdeb1b12611d74e46da737f", OrderID(m, "quote-1").Hex())
	require.NotEqual(t, OrderID(m, "quote-1"), OrderID(m, "quote-2"))
	require.NotEqual(t, OrderID(m, "quote-1"), OrderID(common.HexToAddress("0x2222222222222222222222222222222222222222"), "quote-1"))
}
