package aevumair

import (
	"fmt"
	"time"

	"github.com/UranusLin/errand-pay/merchants/duffel"
)

// fakeDays is how many days ahead the built-in catalogue covers.
const fakeDays = 366

type fakeFlight struct {
	origin, dest, carrier, number, depart, arrive, price string
	stops                                                int
	holdable                                             bool
}

// Fictional schedules (carrier ZZ is Duffel's test airline code). JFK->EWR is
// holdable, like Duffel's documented test-mode hold route; TPE->NRT is not.
var fakeFlights = []fakeFlight{
	{"TPE", "NRT", "ZZ", "ZZ802", "08:30:00", "12:45:00", "268.00", 0, false},
	{"TPE", "NRT", "ZZ", "ZZ804", "13:10:00", "17:20:00", "312.50", 0, false},
	{"TPE", "NRT", "ZZ", "ZZ1802", "06:05:00", "13:55:00", "199.99", 1, false},
	{"JFK", "EWR", "ZZ", "ZZ101", "09:00:00", "09:45:00", "45.00", 0, true},
	{"JFK", "EWR", "ZZ", "ZZ103", "15:30:00", "16:20:00", "60.10", 0, true},
	{"JFK", "EWR", "ZZ", "ZZ105", "21:15:00", "22:00:00", "38.75", 0, true},
}

// NewFakeCatalogue returns a duffel.Fake (AIR_FAKE_DUFFEL=1) with economy,
// one-adult offers for TPE->NRT and JFK->EWR on every day from today (UTC) for
// a year. Offers expire a year after start. Nothing here talks to Duffel.
func NewFakeCatalogue(start time.Time) *duffel.Fake {
	start = start.UTC()
	var offers []duffel.Offer
	for d := 0; d < fakeDays; d++ {
		day := start.AddDate(0, 0, d).Format("2006-01-02")
		for i, f := range fakeFlights {
			offers = append(offers, duffel.Offer{
				ID:          fmt.Sprintf("off_fake_%s%s_%s_%d", f.origin, f.dest, day, i),
				TotalAmount: f.price, Currency: "USD", ExpiresAt: start.AddDate(1, 0, 0),
				Owner: "Duffel Airways", OwnerIATA: "ZZ", Cabin: "economy", PassengerIDs: []string{"pas_fake_1"}, Holdable: f.holdable,
				Slices: []duffel.Slice{{
					Origin: f.origin, Destination: f.dest, LocalDepartAt: day + "T" + f.depart, LocalArriveAt: day + "T" + f.arrive,
					Carrier: f.carrier, FlightNumber: f.number, Stops: f.stops,
				}},
			})
		}
	}
	return duffel.NewFake(offers)
}
