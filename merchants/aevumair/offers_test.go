package aevumair

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/UranusLin/errand-pay/core/commerce"
	"github.com/UranusLin/errand-pay/merchants/duffel"
)

func TestMarkdownPrice_table(t *testing.T) {
	for _, c := range []struct{ total, markdown, want string }{
		{"268.00", "0", "268.00"},
		{"268", "0", "268.00"},
		{"268.5", "0", "268.50"},
		{"100.00", "0.15", "85.00"},
		{"268.00", "0.15", "227.80"},
		{"0.01", "0.5", "0.01"},  // 0.005 rounds half up
		{"0.03", "0.5", "0.02"},  // 0.015 -> 0.02
		{"10.01", "0.5", "5.01"}, // 5.005 -> 5.01
		{"10.03", "0.15", "8.53"},
		{"123.456", "0", "123.46"}, // more than 2 dp from upstream: half up
		{"123.454", "0", "123.45"},
		{"99999999.99", "0.000001", "99999899.99"},
		{"1.00", "0.999999", "0.00"},
	} {
		got, err := markdownPrice(c.total, c.markdown)
		if err != nil {
			t.Errorf("markdownPrice(%s, %s): %v", c.total, c.markdown, err)
			continue
		}
		if got != c.want {
			t.Errorf("markdownPrice(%s, %s) = %s, want %s", c.total, c.markdown, got, c.want)
		}
	}
	for _, bad := range []struct{ total, markdown string }{
		{"-1.00", "0"}, {"1e3", "0"}, {"", "0"}, {"abc", "0"}, {"1.00", "1"}, {"1.00", "-0.1"}, {"1.00", "x"}, {" 1.00", "0"},
	} {
		if _, err := markdownPrice(bad.total, bad.markdown); err == nil {
			t.Errorf("markdownPrice(%q, %q) accepted", bad.total, bad.markdown)
		}
	}
}

func testOffer(id string) duffel.Offer {
	return duffel.Offer{
		ID: id, TotalAmount: "268.00", Currency: "USD", ExpiresAt: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC),
		Owner: "Duffel Airways", OwnerIATA: "ZZ", Cabin: "economy", PassengerIDs: []string{"pas_1"},
		Slices: []duffel.Slice{{
			Origin: "TPE", Destination: "NRT", LocalDepartAt: "2026-12-20T08:30:00", LocalArriveAt: "2026-12-20T12:45:00",
			Carrier: "ZZ", FlightNumber: "ZZ802", Stops: 0,
		}},
	}
}

func TestOfferToItem_singleSegment(t *testing.T) {
	item, err := offerToItem(testOffer("off_1"), "0.01", "0")
	if err != nil {
		t.Fatal(err)
	}
	want := commerce.FlightItem{
		OfferID: "off_1", Origin: "TPE", Destination: "NRT", Date: "2026-12-20", Cabin: "economy", Adults: 1, Stops: 0,
		DepartAt: "2026-12-20T08:30:00Z", ArriveAt: "2026-12-20T12:45:00Z", Carrier: "ZZ", FlightNumber: "ZZ802",
		PriceUSD: "268.00", Rate: "0.01",
	}
	if item != want {
		t.Fatalf("item = %+v\nwant   %+v", item, want)
	}
	if err := item.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestOfferToItem_multiSegmentAndShapes(t *testing.T) {
	o := testOffer("off_2")
	// The Duffel client already collapses segments: first origin/carrier/departure,
	// last destination/arrival, Stops = segments - 1.
	o.Slices[0].Stops = 1
	o.Slices[0].LocalDepartAt = "2026-12-20T23:10" // no seconds
	o.Slices[0].LocalArriveAt = "2026-12-21T06:05:00"
	o.TotalAmount = "200.00"
	item, err := offerToItem(o, "0.01", "0.15")
	if err != nil {
		t.Fatal(err)
	}
	if item.Stops != 1 || item.DepartAt != "2026-12-20T23:10:00Z" || item.ArriveAt != "2026-12-21T06:05:00Z" || item.Date != "2026-12-20" || item.PriceUSD != "170.00" {
		t.Fatalf("item = %+v", item)
	}

	// An explicit offset (DepartAt set) is used as is, in its own offset.
	o = testOffer("off_3")
	loc := time.FixedZone("", 8*3600)
	o.Slices[0].DepartAt = time.Date(2026, 12, 20, 8, 30, 0, 0, loc)
	o.Slices[0].ArriveAt = time.Date(2026, 12, 20, 12, 45, 0, 0, time.FixedZone("", 9*3600))
	o.Slices[0].LocalDepartAt = "2026-12-20T08:30:00+08:00"
	o.Slices[0].LocalArriveAt = "2026-12-20T12:45:00+09:00"
	item, err = offerToItem(o, "0.01", "0")
	if err != nil {
		t.Fatal(err)
	}
	if item.DepartAt != "2026-12-20T08:30:00+08:00" || item.ArriveAt != "2026-12-20T12:45:00+09:00" || item.Date != "2026-12-20" {
		t.Fatalf("offset item = %+v", item)
	}
}

func TestOfferToItem_unusableOffers(t *testing.T) {
	mut := map[string]func(o *duffel.Offer){
		"non-USD":            func(o *duffel.Offer) { o.Currency = "EUR" },
		"two slices":         func(o *duffel.Offer) { o.Slices = append(o.Slices, o.Slices[0]) },
		"no slices":          func(o *duffel.Offer) { o.Slices = nil },
		"no passengers":      func(o *duffel.Offer) { o.PassengerIDs = nil },
		"bad carrier":        func(o *duffel.Offer) { o.Slices[0].Carrier = "z!" },
		"long flight number": func(o *duffel.Offer) { o.Slices[0].FlightNumber = "ZZ12345678" },
		"fractional secs":    func(o *duffel.Offer) { o.Slices[0].LocalDepartAt = "2026-12-20T08:30:00.5" },
		"garbage time":       func(o *duffel.Offer) { o.Slices[0].LocalDepartAt = "soon" },
		"bad offer id":       func(o *duffel.Offer) { o.ID = "off 1" },
		"bad amount":         func(o *duffel.Offer) { o.TotalAmount = "12,00" },
		"no cabin":           func(o *duffel.Offer) { o.Cabin = "" },
	}
	for name, m := range mut {
		o := testOffer("off_x")
		m(&o)
		if _, err := offerToItem(o, "0.01", "0"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestMapOffers_cheapestFirstMaxTenAndSkipped(t *testing.T) {
	var offers []duffel.Offer
	for i := 0; i < 14; i++ {
		o := testOffer("off_" + string(rune('a'+i)))
		o.TotalAmount = []string{"300.00", "120.50", "99.99", "450.00", "120.49", "1000.00", "88.00", "77.00", "66.00", "55.00", "44.00", "33.00", "22.00", "11.00"}[i]
		offers = append(offers, o)
	}
	bad := testOffer("off_eur")
	bad.Currency = "EUR"
	offers = append(offers, bad)
	broken := testOffer("off_broken")
	broken.Slices[0].Carrier = "??"
	offers = append(offers, broken)
	realAir := testOffer("off_eva")
	realAir.OwnerIATA = "BR" // real airline: fails with airline_internal in test mode
	offers = append(offers, realAir)
	other := testOffer("off_twoadults")
	other.PassengerIDs = []string{"a", "b"}
	offers = append(offers, other)

	c := commerce.Constraints{Kind: "flight", Origin: "TPE", Destination: "NRT", Date: "2026-12-20", Cabin: "economy", Adults: 1, MaxStops: 0}
	views, skipped := mapOffers(offers, c, "0.01", "0", func(o string) bool { return o == "ZZ" })
	if skipped != (Skipped{NotBookable: 1, Invalid: 1, NonUSD: 1}) {
		t.Fatalf("skipped = %+v", skipped)
	}
	if len(views) != 10 {
		t.Fatalf("len = %d, want 10", len(views))
	}
	if views[0].PriceUSD != "11.00" || views[1].PriceUSD != "22.00" || views[8].PriceUSD != "99.99" || views[9].PriceUSD != "120.49" {
		t.Fatalf("order: %s %s .. %s", views[0].PriceUSD, views[1].PriceUSD, views[9].PriceUSD)
	}
	for _, v := range views {
		if v.Amount == "" || !strings.Contains(v.Display, "tUSD8") || v.Item.PriceUSD != v.PriceUSD {
			t.Fatalf("view incomplete: %+v", v)
		}
	}
	if views[0].Amount != "110000" { // 11.00 USD * 0.01 * 1e6
		t.Fatalf("amount = %s", views[0].Amount)
	}
}

func TestMapOffers_filtersStopsAndCabin(t *testing.T) {
	a := testOffer("off_direct")
	b := testOffer("off_onestop")
	b.Slices[0].Stops = 1
	c := testOffer("off_business")
	c.Cabin = "business"
	cons := commerce.Constraints{Kind: "flight", Origin: "TPE", Destination: "NRT", Date: "2026-12-20", Cabin: "economy", Adults: 1, MaxStops: 0}
	views, skipped := mapOffers([]duffel.Offer{a, b, c}, cons, "0.01", "0", func(o string) bool { return o == "ZZ" })
	if skipped != (Skipped{}) || len(views) != 1 || views[0].OfferID != "off_direct" {
		t.Fatalf("views=%v skipped=%+v", views, skipped)
	}
}

func TestQuoteAmountZeroRejected(t *testing.T) {
	o := testOffer("off_cheap")
	o.TotalAmount = "1.00"
	_, err := offerToItem(o, "0.01", "0.999999")
	if err == nil || !errors.Is(err, errZeroPrice) {
		t.Fatalf("want errZeroPrice, got %v", err)
	}
}
