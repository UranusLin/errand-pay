# Duffel flights API (test mode): research for the Aevum Air merchant

Status 2026-12-02: first compiled from Duffel's public docs only, then checked
against the live test-mode API with a real `duffel_test_` token the same day (see
section 10 "Live verification results"). Every fact carries its source URL. Items
that were UNVERIFIED are now labelled VERIFIED (with evidence) or CORRECTED
(old claim, then observed behaviour). Test-mode data is fictional; nothing real
was booked or charged.

Note on method: pages were read through a summarising fetcher; a few pages 404ed
(`/docs/api/overview/rate-limits`, `/docs/guides/holding-orders`,
`/docs/api/overview/idempotency`) and the create-order reference page was
truncated, so the create-order request shape for `instant` comes from the
getting-started guide.

## 1. Versioning

- Every request must carry `Duffel-Version`. Current value: `v2` (v1 sunset 23-01-2025).
  Old versions stay available six months after a new release; breaking changes only ship in a new version.
  Source: https://duffel.com/docs/api/overview/versioning
- Other required headers: `Authorization: Bearer <token>`, `Accept: application/json`,
  `Content-Type: application/json` on POST. `Accept-Encoding: gzip` recommended (responses are large).
  Source: https://duffel.com/docs/api/overview/making-requests
- Base URL: `https://api.duffel.com`. Request bodies use the envelope `{"data": {...}}`
  (response bodies likewise). The envelope itself is shown in the guides below.

## 2. Search: `POST /air/offer_requests?return_offers=true`

Source: https://duffel.com/docs/api/v2/offer-requests/create-offer-request

Query: `return_offers` (default true), `supplier_timeout` (2-60 s, default 20 s), `view` (`offers` default).
Body fields: `slices[]` (`origin`, `destination`, `departure_date`), `passengers[]` (`type: "adult"` or `age`),
`cabin_class` (`first|business|premium_economy|economy`), `max_connections` (default 1, 0 = direct only).
Passengers under 18 need an `age` (https://duffel.com/docs/guides/getting-started-with-flights).

Request (trimmed):

```json
{"data": {"slices": [{"origin": "TPE", "destination": "NRT", "departure_date": "2026-12-20"}],
          "passengers": [{"type": "adult"}], "cabin_class": "economy"}}
```

Response (trimmed; per-offer fields per the doc page, exact nesting of segment fields VERIFIED live 2026-12-02; real
responses carry many more fields, see section 10):

```json
{"data": {"id": "orq_...", "live_mode": false,
  "passengers": [{"id": "pas_...", "type": "adult"}],
  "offers": [{"id": "off_...", "total_amount": "123.40", "total_currency": "USD",
    "expires_at": "2026-12-02T10:00:00Z",
    "owner": {"iata_code": "ZZ", "name": "Duffel Airways"},
    "payment_requirements": {"requires_instant_payment": false,
       "price_guarantee_expires_at": null, "payment_required_by": "2026-12-05T10:00:00Z"},
    "passengers": [{"id": "pas_...", "type": "adult"}],
    "slices": [{"origin": {"iata_code": "TPE"}, "destination": {"iata_code": "NRT"},
       "segments": [{"departing_at": "2026-12-20T08:00:00", "arriving_at": "2026-12-20T12:10:00",
          "marketing_carrier": {"iata_code": "ZZ", "name": "Duffel Airways"},
          "marketing_carrier_flight_number": "1234"}]}]}]}}
```

Passenger ids to use in the order come from the offer request (`data.passengers[].id`) and are repeated on each offer.
Source: https://duffel.com/docs/guides/getting-started-with-flights

## 3. `GET /air/offers/{id}`

No body; returns the offer with the current `total_amount` / `total_currency` and `expires_at`.
Use it to get a fresh price before ordering.
Sources: https://duffel.com/docs/guides/getting-started-with-flights,
https://duffel.com/docs/guides/getting-an-accurate-price-before-booking

## 4. `POST /air/orders`

### 4.1 instant, paid from Duffel balance

Source: https://duffel.com/docs/guides/getting-started-with-flights (payment amount/currency "should match"
the offer's `total_amount` / `total_currency`).

```json
{"data": {"type": "instant", "selected_offers": ["off_..."],
  "payments": [{"type": "balance", "amount": "123.40", "currency": "USD"}],
  "metadata": {"idempotency_key": "errand-..."},
  "passengers": [{"id": "pas_...", "title": "mr", "gender": "m", "given_name": "Ada",
     "family_name": "Lovelace", "born_on": "1990-01-01", "email": "a@example.com",
     "phone_number": "+886912345678"}]}}
```

Required per passenger: `id` (from the offer request), `title`, `gender`, `given_name`, `family_name`,
`born_on`, `email`, `phone_number` (E.164). Source: same guide, and
https://duffel.com/docs/guides/holding-orders-and-paying-later (hold example uses the same set).

Response (trimmed): `id` (`ord_...`), `booking_reference` (airline PNR, string), `total_amount`, `total_currency`,
`type` (`instant|hold`), `payment_status`, `metadata`, `available_actions`, `passengers`, `slices`.
Booking reference field: `booking_reference` (also a `booking_references[]` list with `carrier` + `booking_reference`).
Source: https://duffel.com/docs/api/v2/orders/create-order (order schema).
Order creation can take up to ~120 s on Duffel's side (third-party Elixir client README,
https://hex.pm/packages/duffel/0.1.0/files). CORRECTED 2026-12-02: against Duffel Airways (ZZ) in test mode,
`POST /air/orders` took 0.63-1.48 s (5 orders). Orders for real-airline offers (EVA, Starlux) failed with
502 `airline_internal` after 7.7-7.9 s. Per-call timeouts therefore are: search 20 s, get offer 10 s, create order 45 s, list/cancel 15 s (`Options`).

### 4.2 hold

Set `type` to `hold` and omit `payments`.
Source: https://duffel.com/docs/guides/holding-orders-and-paying-later

```json
{"data": {"type": "hold", "selected_offers": ["off_..."], "passengers": [ /* as above */ ]}}
```

Response carries `payment_status`:

```json
"payment_status": {"awaiting_payment": true, "payment_required_by": "2026-12-05T10:00:00Z",
                   "price_guarantee_expires_at": null}
```

Eligibility: only offers with `payment_requirements.requires_instant_payment == false` can be held.
`price_guarantee_expires_at`: if non-null the airline holds `total_amount` until then; if null the seat is
reserved until `payment_required_by` but the price may change. `payment_required_by`: unpaid space is released
after it. Pay later with `POST /air/payments` `{"data":{"order_id","payment":{"type":"balance","amount","currency"}}}`;
`price_changed` / `schedule_changed` can be returned at payment. Source: same guide.

Test mode: a JFK -> EWR search "will return a DuffelAirways flight that can be used to create a hold order",
all with `requires_instant_payment=false`. Source: https://duffel.com/docs/api/overview/test-your-integration .
CORRECTED 2026-12-02: TPE -> NRT ALSO has a holdable Duffel Airways offer (and 37 of 41 offers there have
`requires_instant_payment=false`); a hold order on it succeeded (section 10, item 6).

### 4.3 Idempotency

No idempotency mechanism is documented in anything we could read (the idempotency overview page 404s and
the making-requests page does not mention it). A third-party Elixir client sends an `Idempotency-Key` header on
every POST (https://hex.pm/packages/duffel/0.1.0/files). VERIFIED 2026-12-02: the header is NOT honoured
(no replay of the first response; the second identical POST got the same 422 as without the header), BUT Duffel
has a hard server-side guard: only ONE order can be created per offer request (`offer_request_already_booked`,
section 10 item 7), so a blind resend of the same order cannot double-book. What we did:

- `OrderRequest.IdempotencyKey` is stored ONLY in the order `metadata.idempotency_key` (metadata is a documented
  free-form key/value object that Duffel does not interpret,
  https://duffel.com/docs/api/v2/orders/create-order; do not store sensitive data in it). No `Idempotency-Key`
  header is sent: Duffel documents none, and Go's transport treats a POST carrying that header as safely replayable,
  so a stale keep-alive reset could silently double-send the order. Go replays a POST only when it carries an
  `Idempotency-Key` header AND its body is replayable (`GetBody` set or no body). A mutation test showed that header +
  `GetBody` set double-sends, while header + `GetBody` cleared, or no header, does not. We send no header (the safeguard)
  and also clear `GetBody` (belt and braces).
- Consequence: nothing guarantees server-side de-duplication. The client NEVER auto-retries `POST /air/orders` after a
  5xx, timeout or connection error; it returns `*AmbiguousOrderError` (`IsAmbiguous`), and the caller must reconcile
  with `FindOrderByIdempotencyKey` before deciding anything. It only retries on 429, where Duffel rejected the request
  before processing. An unusable 2xx (no id / no booking_reference / undecodable) is also ambiguous.
- `FindOrderByIdempotencyKey` pages `GET /air/orders?limit=50[&after=<meta.after>]` (at most 5 pages = 250 orders,
  stopping at the first match) and matches `metadata.idempotency_key` client-side. Result is
  `FindResult{Order, Found, Conclusive}`: `Found=false, Conclusive=false` means UNKNOWN (page cap reached with more pages,
  no `meta` in the response, or a repeated cursor) and the caller must not create another order for that key; only
  `Found=false, Conclusive=true` (listing exhausted, `meta.after` null) means the order does not exist. Pagination
  (`limit` 1-200 default 50, `after`, `meta.after`) is documented at https://duffel.com/docs/api/overview/pagination;
  that page does NOT state default ordering or whether `before` pages backwards. VERIFIED live: newest first,
  list items include `metadata`, `meta` is `{before, limit, after}` with `after` an explicit `null` on the last page,
  cancelled orders stay in the list; no metadata filter exists (section 10 item 8).
  The conclusive-not-found answer relies on the cursor chain being a complete listing; ordering does not matter for
  that, only for how soon a match is found.
- Mitigating protection in the API itself: errors `duplicate_booking`, `order_creation_already_attempted` and
  `offer_request_already_booked` exist (https://duffel.com/docs/api/overview/errors), so a blind resend of the same
  offer/passengers is likely to fail rather than double-book. VERIFIED in practice: `offer_request_already_booked`
  (422 validation_error) is what a second order on the same offer request returns.

### 4.4 Fixture provenance and response details

- `testdata/offer_request.json` mirrors the offer-request response (https://duffel.com/docs/api/v2/offer-requests/create-offer-request)
  with offers shaped per https://duffel.com/docs/api/v2/offers/get-offer-by-id; `testdata/offer.json` mirrors the offer object.
- Cabin class is NOT on the offer's top-level `passengers[]` (those carry id, type, names, age, fare_type); it is at
  `slices[].segments[].passengers[].cabin_class`. `Offer.Cabin` is the lowest class found across all segment passengers
  (economy < premium_economy < business < first), because a mixed-cabin offer is only as good as its weakest leg.
- Timestamps: segment `departing_at`/`arriving_at` have NO offset (`2020-06-13T16:38:02`, airport-local);
  `expires_at` is ISO 8601 with ms and `Z`; `payment_required_by`/`price_guarantee_expires_at` use `Z` without ms
  (same offer page). We expose segment times as `Slice.LocalDepartAt/LocalArriveAt` strings exactly as received and only
  fill `DepartAt/ArriveAt` if an offset is present. Unparseable times are errors.
- `testdata/order_instant.json`, `order_hold.json`, `orders_list.json` mirror the order object
  (https://duffel.com/docs/api/v2/orders/create-order: `booking_reference`, `type`, `payment_status`, `metadata`).
  `cancellation_*.json` mirror https://duffel.com/docs/guides/cancelling-an-order. `error_*.json` mirror
  https://duffel.com/docs/api/overview/errors.
- Instant orders now REQUIRE `TotalAmount` and `Currency` (no implicit GetOffer); hold orders send no payment.
- Redirects are never followed; responses over 16 MiB are an explicit error.

## 5. Cancellation (two steps)

Source: https://duffel.com/docs/guides/cancelling-an-order

1. Quote: `POST /air/order_cancellations` `{"data": {"order_id": "ord_..."}}` returns an unconfirmed cancellation:
   `id` (`ore_...`), `refund_amount`, `refund_currency`, `refund_to` (`original_form_of_payment|airline_credits`),
   `expires_at`, optional `airline_credits[]`.
2. Confirm: `POST /air/order_cancellations/{id}/actions/confirm` (no body needed) returns `confirmed_at`.
   Only the latest quote can be confirmed (`order_cancellation_stale` otherwise); an expired quote must be re-requested.
The order must list `"cancel"` in `available_actions`. The guide does not mention hold orders; cancelling an unpaid hold
order this way is VERIFIED to work (2026-12-02): quote `refund_to: "awaiting_payment"`, `refund_amount: "0.00"`, confirm returns 200.
CORRECTED: instant-order quotes returned `refund_to: "balance"` (not `original_form_of_payment`). `CancelOrder` implements both steps and treats `already_cancelled` as success.

## 6. Errors

Source: https://duffel.com/docs/api/overview/errors

```json
{"meta": {"status": 422, "request_id": "FZ..."},
 "errors": [{"type": "invalid_state_error", "code": "insufficient_balance", "title": "...",
             "message": "...", "documentation_url": "..."}]}
```

Types: `authentication_error`, `airline_error`, `invalid_state_error`, `rate_limit_error`, `validation_error`,
`invalid_request_error`, `api_error`. Create-order codes: airline errors `offer_no_longer_available`, `price_changed`,
`payment_declined`, `duplicate_booking`, `duplicate_passenger_names`, `invalid_email_address`, `invalid_phone_number`,
`invalid_passenger_title`, `invalid_passenger_name`, `order_passengers_incompatible_with_offer`, `invalid_order` (502),
`modified_externally`, ...; invalid state: `offer_expired`, `insufficient_balance`,
`payment_amount_does_not_match_order_amount`, `payment_currency_does_not_match_order_currency`,
`order_not_created` (do not retry). Cancel: `already_cancelled`, `order_not_cancellable`.
`rate_limit_exceeded` (429): retry after `ratelimit-reset`. Search: `airline_internal` (502/504), `airline_unknown` (502).

Our predicates (derived from this list):
- `IsOfferExpired`: codes `offer_expired`, `offer_no_longer_available` only; `IsOfferGone` adds HTTP 404 `not_found` on `GET /air/offers/{id}`
  (an unknown offer id returns 404 `invalid_request_error`/`not_found`, which `IsOfferExpired` does NOT match; the
  code for a truly expired offer could not be observed (30 min expiry), so it stays UNVERIFIED and per the documented list).
- `IsPaymentUnavailable` (instant balance payment impossible, caller may retry as hold): `insufficient_balance`,
  `payment_declined`. Not included: `payment_amount_does_not_match_*` and `price_changed` (re-quote, not a payment-method problem).
- `IsRetryable`: HTTP 429, any 5xx, and transport errors (timeouts); never `order_not_created`, an ambiguous order outcome, or an oversized response. On `CreateOrder` every 5xx (including 502 `airline_internal`) is an ambiguous outcome.
- `IsAlreadyBooked` (`offer_request_already_booked`), `IsAirlineError` (`airline_internal`, `airline_unknown`), `IsCurrencyMismatch` (`no_match` at `/payments/0/currency`), `IsPriceChanged` (observed: `payment_amount_does_not_match_order_amount`; documented only: `price_changed`).

## 7. Rate limits

Only documented fact: 429 `rate_limit_exceeded`, "retry after the time specified in the `ratelimit-reset` header"
(https://duffel.com/docs/api/overview/errors). VERIFIED 2026-12-02: normal responses carry lower-case `ratelimit-limit`, `ratelimit-remaining`, `ratelimit-reset`
(30/min on `POST /air/offer_requests`, 120/min on other endpoints; reset is an HTTP-date on the next minute boundary, e.g.
`Tue, 01 Dec 2026 20:49:00 GMT`). No `Retry-After` was seen (a 429 was never triggered). The client honours `Retry-After` first, else `ratelimit-reset` (read as seconds-until-reset, or
an RFC1123 date if it parses as one). The client sleeps and retries once only if the wait is <= `Options.MaxRetryWait` (5 s); a longer wait (up to ~60 s on the next minute boundary) is returned as the 429 with `APIError.RetryAfter` set.

## 8. Test mode

- Test tokens start `duffel_test_` (VERIFIED 2026-12-02: the provided token has this prefix and `live_mode` is false everywhere).
  `live_mode` is on the offer request / order objects.
- "Duffel Airways" (`DuffelAirways`, IATA ZZ) is the sandbox airline; recommended for hold orders (holding is not
  available for all airlines): https://duffel.com/docs/guides/holding-orders-and-paying-later
- Test balance: the docs only mention `insufficient_balance` for Managed Content customers paying from the Duffel wallet
  (https://duffel.com/docs/api/overview/test-your-integration). VERIFIED 2026-12-02: 5 instant balance orders (31-110 USD) succeeded with no top-up, and cancellations credit `refund_to: "balance"`; the
  balance amount is not readable via the API and `insufficient_balance` could not be provoked, so the size of the test balance stays UNVERIFIED.
- Flight search results "can change without notice"; Duffel publishes fixed routes per scenario.
- Cards: changelog says paying by card was temporarily replaced by Duffel balance
  (https://changelog.duffel.com/announcements/weve-temporarily-removed-the-ability-to-pay-by-card-replacing-it-with-paying-using-a-duffel-balance),
  consistent with our balance-only design.

## 9. Design consequences

- Offers carry passenger ids; `Offer.PassengerIDs` exposes them. Order request must reuse those ids.
- Instant orders need the exact `total_amount`/`currency`; `OrderRequest.TotalAmount` and `Currency` are REQUIRED for
  instant orders (the quoted price; the client returns an error without sending a request if either is empty, and never
  fetches the offer implicitly). Hold orders send no payment. A moved price makes Duffel answer `price_changed`.
- Holds depend on `requires_instant_payment=false`. CORRECTED 2026-12-02: this is true for the Duffel Airways offer on
  TPE -> NRT too, so the instant -> hold fallback exists on the demo route (only Singapore Airlines offers there require instant payment).

## 10. Live verification results (2026-12-02, test token, ~55 API calls, 5 orders, all cancelled)

Method: curl against `https://api.duffel.com` with `Duffel-Version: v2`, plus the real `duffel.New(...)` client run through
`SearchOffers -> GetOffer -> CreateOrder -> FindOrderByIdempotencyKey -> CancelOrder` (all worked as-is; see item 11).
Dates: searches for 2026-12-23 run on 2026-12-01 20:48 UTC. Raw responses were kept outside the repo.

### 1. Headers

- VERIFIED `Duffel-Version: v2` works. Missing header -> 400 `invalid_request_error`/`missing_version_header`; `v1` gives the same error now.
- Rate limit headers (lower case, on every response): `ratelimit-limit`, `ratelimit-remaining`, `ratelimit-reset`.
  `POST /air/offer_requests`: `30` / `29` ; all other endpoints seen: `120` / `119`. `ratelimit-reset` is an HTTP-date
  (`Tue, 01 Dec 2026 20:49:00 GMT`, next minute boundary), NOT seconds. No `Retry-After` observed (no 429 triggered).
- Request id: header `x-request-id` (same value as `x-client-correlation-id`); error bodies also carry `meta.request_id`.
- Responses are gzip (`content-encoding: gzip`); Go's transport decompresses transparently. Other headers: `location` on 201.

### 2. Offer requests (`POST /air/offer_requests?return_offers=true`, one adult, economy, 2026-12-23)

| route | status | offers | latency | size (decoded) | currencies | holdable (`requires_instant_payment=false`) | airlines |
|---|---|---|---|---|---|---|---|
| TPE->NRT | 201 | 41 | 1.3-2.4 s | 240 KB (10 KB gzip) | all USD | 37 of 41 (only 4 Singapore Airlines offers are instant-only) | ZZ Duffel Airways 1 (105.13 USD), EVA Air 9, Starlux 9, Hahn Air 8, JAL 7, ANA 3, SQ 4 |
| JFK->EWR | 201 | 1 | 1.8 s | 7 KB | USD | 1 of 1 | Duffel Airways only (31.21 USD) |
| LHR->JFK | 201 | 215 | 3.1 s | 1.55 MB (62 KB gzip) | all USD | 215 of 215 | 16 airlines incl. ZZ (228.00 USD), BA, LH, VS |

- Currency is USD everywhere for this account; no account-level currency setting was found or needed.
- Prices differ per search (ZZ TPE->NRT: 105.13, 102.97, 103.63, 107.56, 109.93 USD), so a quote must be re-fetched per search.
- Offer `expires_at` is 30 min after creation (`2026-12-01T21:18:36.221870Z`, microseconds + `Z`).
- `payment_requirements` on the ZZ offer: `{"requires_instant_payment": false, "payment_required_by": "2026-12-04T20:48:36Z", "price_guarantee_expires_at": "2026-12-03T20:48:36Z"}`
  (both 2-3 days after search, no ms). Real-airline offers: `payment_required_by` is a microsecond timestamp about 24 h out (or null when instant-only), `price_guarantee_expires_at` null.
- Cabin class path CONFIRMED: `offers[].slices[].segments[].passengers[].cabin_class` (`"economy"`); also `cabin_class_marketing_name`. Top-level offer-request `cabin_class` also present.
- `departing_at` / `arriving_at`: `"2026-12-23T17:01:00"` (local, no offset, no ms) CONFIRMED. ZZ TPE->NRT is flight `6262`, 17:01 -> 21:30.
- Passenger ids: `data.passengers[].id` (`pas_...`) and again at `offers[].passengers[].id` (same values) and `segments[].passengers[].passenger_id`.
- Segments: 37 offers one segment, 4 two segments (TPE->NRT); per slice `segments[]`, each with `stops: []` (technical stops, empty).
- `owner`: `{iata_code: "ZZ", name: "Duffel Airways", id: "arl_..."}`.
- IMPORTANT: the sandbox returns real-airline offers (EVA, JAL, ...) next to the fictional ZZ one. They cannot be booked, see item 4.

### 3. `GET /air/offers/{id}`

- 200, 1.3 s. Same fields as the list item (adds `tax_breakdown`, `intended_payment_methods`, `available_services: []`; slice/segment key order differs). `total_amount` identical (105.13), `expires_at` identical, only `updated_at` moved. Price stable.
- Unknown id (`off_invalid`, and a well-formed `off_000...`): 404 `{"errors":[{"type":"invalid_request_error","code":"not_found","title":"Not found","message":"The resource you are trying to access does not exist.","documentation_url":...}],"meta":{"request_id":...,"status":404}}`.
- Expired offer: could NOT be observed (30 min lifetime). Documented codes remain `offer_expired` / `offer_no_longer_available` (airline_error). CORRECTED: `IsOfferExpired` does not match the 404 `not_found` an unknown OR possibly long-expired offer id returns on GET.

### 4. Instant order with balance (the critical one)

`POST /air/orders` `{"type":"instant","selected_offers":["off_..."],"payments":[{"type":"balance","amount":"105.13","currency":"USD"}],"metadata":{"idempotency_key":"errand-live-check-1"},"passengers":[{id,title:"mr",gender:"m",given_name:"Alex",family_name:"Demo",born_on:"1990-01-01",email,phone_number:"+14155550123"}]}`

- VERIFIED: 201 in 0.63 s. `data.id` `ord_0000BD1EdiO4iA02QP7M0k`, `booking_reference` `MCZAOG` (also `booking_references[]`), `type` `instant`, `total_amount` `105.13`, `total_currency` `USD`,
  `payment_status` `{"awaiting_payment": false, "paid_at": "2026-12-01T20:49:07Z", "payment_required_by": null, "price_guarantee_expires_at": null}`, `metadata` echoed, `available_actions` `["cancel","change","update"]`, `documents[]` has an electronic ticket.
- No top-up needed; `insufficient_balance` was never returned. Latency of 5 successful ZZ orders: 0.63, 0.63, 1.37, 1.42, 1.48 s. The 10 s timeout is enough for ZZ.
- Real-airline offers do NOT work: instant order on EVA (BR) and Starlux (JX) offers -> 502 `airline_error`/`airline_internal` ("Internal Airline Error", `source: "travelport"`) after 7.7-7.9 s, no order created (verified via list). Only Duffel Airways (ZZ) offers are bookable.
- Test balance top-up via API: no endpoint found in the public API (balance is managed in the dashboard); not attempted.

### 5. Wrong amount

- amount `1.00` vs total `31.21`: 422 `validation_error`/`payment_amount_does_not_match_order_amount` (title "Invalid payment amount", `source.pointer` `/payments`). Matches `IsPriceChanged`.
- currency `EUR` vs `USD`: 422 `validation_error`/`no_match` (title "Value doesn't match our records", message "Field 'currency' didn't match USD", pointer `/payments/0/currency`). CORRECTED: NOT `payment_currency_does_not_match_order_currency`.
- A failed order attempt does not consume the offer request (the same offer was ordered successfully afterwards). The real `price_changed` code was not triggerable.

### 6. Hold orders

- VERIFIED on TPE->NRT (ZZ offer): 201 in 0.63 s, `type: "hold"`, `booking_reference` `OC2GOS` present immediately, `payment_status` `{"awaiting_payment": true, "payment_required_by": "2026-12-04T20:49:26Z", "price_guarantee_expires_at": "2026-12-03T20:49:26Z", "paid_at": null}`, `documents: []`, no `payments` sent.
- Hold on an instant-only offer (Singapore Airlines): 422 `validation_error`/`not_valid_with_selected_offer`, title "Invalid type for selected offer", message "Field 'type' is not valid for the selected offer", pointer `/type`. CORRECTED: the Fake's `hold_not_available` should become `not_valid_with_selected_offer`.

### 7. Duplicate creation

- Same instant request resent (same offer, passenger, metadata key): 422 `validation_error`/`offer_request_already_booked` ("Can't book multiple offers from the same offer request ... please perform a new search"), no second order.
- This is per OFFER REQUEST: a different offer from the same offer request is rejected the same way after one order exists. One search = at most one order. (A failed attempt does not burn the request.)
- `Idempotency-Key` header on a fresh offer, sent twice: first 201 (order created), second 422 `offer_request_already_booked`. The header is NOT honoured as an idempotency replay (no response replay, no `idempotent-replayed` style header). Blind resend after an ambiguous failure therefore cannot double-book, but its error does not tell you the first attempt succeeded; reconcile via the order list.

### 8. Reconciliation (`GET /air/orders`)

- Default order: newest first (`created_at` descending). `sort=created_at` reverses to oldest first.
- List items carry `metadata` (`{"idempotency_key": "..."}`), `booking_reference`, `payment_status`, `type`, full slices.
- `meta`: `{"before": null, "limit": 50, "after": null}` on a single page; `limit=2` page 1: `after` is an opaque base64 cursor (~400 chars), `before` null; page 2 (last page): `before` cursor, `after` explicit `null`. `?after=<cursor>` returns the next orders; `?before=<cursor>` returns the previous page. A non-cursor `after=None` string gives 422.
- Filters: `booking_reference=XXXXXX` and `awaiting_payment=true` work. There is NO metadata filter: `?metadata[idempotency_key]=...` and `?idempotency_key=...` are silently ignored (all orders returned).
- Cancelled orders remain in the list (with `metadata`), so reconciliation also finds cancelled orders.

### 9. Cancellation

- Instant order: `POST /air/order_cancellations {"data":{"order_id":...}}` -> 201 `{refund_to: "balance", refund_currency: "USD", refund_amount: "105.13", confirmed_at: null, airline_credits: [], order_id, id: "ore_...", expires_at: +1 h}`; `POST /air/order_cancellations/{id}/actions/confirm` -> 200 with `confirmed_at` set. Afterwards the order shows `cancelled_at`, `cancellation` object, `available_actions: ["update"]`. Full refund in sandbox even though `conditions.refund_before_departure.allowed` is false.
- Hold order: cancellable the same way; quote `refund_to: "awaiting_payment"`, `refund_amount: "0.00"`; confirm 200.
- Cancelling an already cancelled order: 422 `invalid_state_error`/`already_cancelled` ("Order already cancelled").
- All 5 orders created during verification were cancelled; none left.

### 10. Error envelope

- CONFIRMED: `{"errors":[{"type","code","title","message","documentation_url","source"?}],"meta":{"request_id","status"}}`. `source` is optional and has TWO shapes: an object `{"field","pointer"}` for validation errors, a plain string (`"travelport"`) for airline errors. Client `parseAPIError` ignores it, which is correct; do not decode it as a struct.
- Observed codes: invalid offer id 404 `invalid_request_error`/`not_found`; missing passenger field 422 `validation_error`/`validation_required` (pointer `/passengers/0/given_name`); bad phone 422 `validation_error`/`invalid_phone_number`; wrong token (`duffel_test_invalid`) 401 `authentication_error`/`access_token_not_found`; missing version 400 `invalid_request_error`/`missing_version_header`; hold on instant-only offer 422 `validation_error`/`not_valid_with_selected_offer`; real airline 502 `airline_error`/`airline_internal`; already cancelled 422 `invalid_state_error`/`already_cancelled`.

### Client mismatches (task item 11)

See `.superpowers/sdd/2026-12-02-plan-3-main-demo/duffel-live-report.md` for the file:line list. Summary: the real `duffel.New` client ran
search, get, instant order, find-by-key, cancel (twice, idempotent) with no change needed; it parses the live fixtures
(local segment times, microsecond `expires_at`, null `meta.after`). Predicates: `IsPriceChanged` matches the observed amount error but not the
currency error (`no_match`); `IsPaymentUnavailable` and `IsOfferExpired` codes were never observed live; `IsOfferExpired` does not match 404 `not_found`.

## 12. Implications for the merchant service

- Can TPE->NRT be booked instantly with test balance? Yes, but ONLY the Duffel Airways (ZZ, flight 6262, ~100-110 USD) offer. Select by `owner.iata_code == "ZZ"`, not cheapest: every real-airline offer (EVA, Starlux, ...) returned 502 `airline_internal` on order, and `Offer` currently keeps only the airline name.
- Hold fallback on TPE->NRT? Yes, the ZZ offer is holdable (`payment_required_by` +3 days, `price_guarantee_expires_at` +2 days). Only Singapore Airlines offers there are instant-only.
- Currency? USD for every offer on all three routes; the "skip non-USD offers" rule is harmless (nothing skipped).
- Blind retry safe? Yes against double-booking: Duffel permits one order per offer request (`offer_request_already_booked`), `Idempotency-Key` is not needed or honoured. But that 422 hides whether the first attempt succeeded, so after an ambiguous failure reconcile first. Every new order attempt needs a fresh search (new offer request) once an order has been created from the previous one.
- Is the 10 s timeout adequate? Searches 1.3-3.1 s (LHR 215 offers); ZZ orders and cancellations 0.4-1.5 s. Real-airline order failures take ~8 s, so keep 10 s for search/get but give `CreateOrder` more headroom (e.g. 30 s) if real-airline offers can ever be selected.
- Is `metadata` usable for reconciliation? Yes: list items carry `metadata`, newest first, `meta.after` is an explicit `null` on the last page, cancelled orders stay listed. There is no server-side metadata filter, so the client-side scan (cap 5 pages of 50) is the right design; a leaked order is found within the newest page when reconciliation runs promptly.
