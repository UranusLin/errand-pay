# Duffel flights API (test mode): research for the Aevum Air merchant

Status 2026-12-02: compiled from Duffel's public docs only. No `DUFFEL_TEST_TOKEN`
was available, so nothing here has been confirmed against the live sandbox. Every
fact carries its source URL. Items marked UNVERIFIED are not stated in the docs
we could read and must be confirmed with the curl commands at the end.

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

Response (trimmed; per-offer fields per the doc page, exact nesting of segment fields is from
Duffel's published schema and UNVERIFIED live):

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
https://hex.pm/packages/duffel/0.1.0/files; UNVERIFIED). Our mandated 10 s per-request timeout may therefore
fire while the order is still being created: see "Consequences" below.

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
Note this is a different route from our TPE -> NRT; whether hold offers exist on TPE -> NRT is UNVERIFIED
(see section 10 and the "Concerns").

### 4.3 Idempotency

No idempotency mechanism is documented in anything we could read (the idempotency overview page 404s and
the making-requests page does not mention it). A third-party Elixir client sends an `Idempotency-Key` header on
every POST (https://hex.pm/packages/duffel/0.1.0/files), but we found no Duffel statement that the server honours it.
UNVERIFIED. What we did:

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
  that page does NOT state default ordering or whether `before` pages backwards. The List orders page
  (https://duffel.com/docs/api/v2/orders/get-orders) could not be read: supported filters (booking_reference?
  awaiting_payment?), ordering, and whether list responses include `metadata` are UNVERIFIED (see live step 8b).
  The conclusive-not-found answer relies on the cursor chain being a complete listing; ordering does not matter for
  that, only for how soon a match is found.
- Mitigating protection in the API itself: errors `duplicate_booking`, `order_creation_already_attempted` and
  `offer_request_already_booked` exist (https://duffel.com/docs/api/overview/errors), so a blind resend of the same
  offer/passengers is likely to fail rather than double-book. UNVERIFIED in practice.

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
order this way is UNVERIFIED. `CancelOrder` implements both steps and treats `already_cancelled` as success.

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
- `IsOfferExpired`: codes `offer_expired`, `offer_no_longer_available`; also HTTP 404 `not_found` on `GET /air/offers/{id}`
  (UNVERIFIED which one the sandbox returns for an expired offer).
- `IsPaymentUnavailable` (instant balance payment impossible, caller may retry as hold): `insufficient_balance`,
  `payment_declined`. Not included: `payment_amount_does_not_match_*` and `price_changed` (re-quote, not a payment-method problem).
- `IsRetryable`: HTTP 429, any 5xx, and transport errors (timeouts); never `order_not_created`.

## 7. Rate limits

Only documented fact: 429 `rate_limit_exceeded`, "retry after the time specified in the `ratelimit-reset` header"
(https://duffel.com/docs/api/overview/errors). Header names on normal responses and the numeric limit are UNVERIFIED
(the rate-limit page 404ed). The client honours `Retry-After` first, else `ratelimit-reset` (read as seconds-until-reset, or
an RFC1123 date if it parses as one), capped at 5 s.

## 8. Test mode

- Test tokens start `duffel_test_` (given in our task brief; the doc pages we could read do not state the prefix: UNVERIFIED in docs).
  `live_mode` is on the offer request / order objects.
- "Duffel Airways" (`DuffelAirways`, IATA ZZ) is the sandbox airline; recommended for hold orders (holding is not
  available for all airlines): https://duffel.com/docs/guides/holding-orders-and-paying-later
- Test balance: the docs only mention `insufficient_balance` for Managed Content customers paying from the Duffel wallet
  (https://duffel.com/docs/api/overview/test-your-integration). Whether test accounts have an unlimited balance: UNVERIFIED.
- Flight search results "can change without notice"; Duffel publishes fixed routes per scenario.
- Cards: changelog says paying by card was temporarily replaced by Duffel balance
  (https://changelog.duffel.com/announcements/weve-temporarily-removed-the-ability-to-pay-by-card-replacing-it-with-paying-using-a-duffel-balance),
  consistent with our balance-only design.

## 9. Design consequences

- Offers carry passenger ids; `Offer.PassengerIDs` exposes them. Order request must reuse those ids.
- Instant orders need the exact `total_amount`/`currency`; `OrderRequest.TotalAmount` and `Currency` are REQUIRED for
  instant orders (the quoted price; the client returns an error without sending a request if either is empty, and never
  fetches the offer implicitly). Hold orders send no payment. A moved price makes Duffel answer `price_changed`.
- Holds depend on `requires_instant_payment=false`, which in test mode is documented for JFK -> EWR Duffel Airways
  offers. The demo route TPE -> NRT may only produce instant-payment offers: fallback "instant fails -> hold"
  could then have nothing to fall back to.

## 10. TO VERIFY LIVE (needs DUFFEL_TEST_TOKEN)

```sh
export DUFFEL_TEST_TOKEN=...   # from env; never paste into a file
H=(-H "Authorization: Bearer $DUFFEL_TEST_TOKEN" -H "Duffel-Version: v2" -H "Accept: application/json" -H "Content-Type: application/json")

# 1. Search TPE->NRT; confirm offers exist, note owner, expires_at, payment_requirements, passenger ids, and ratelimit-* response headers (-i)
curl -si "${H[@]}" -X POST 'https://api.duffel.com/air/offer_requests?return_offers=true' \
  -d '{"data":{"slices":[{"origin":"TPE","destination":"NRT","departure_date":"2027-01-20"}],"passengers":[{"type":"adult"}],"cabin_class":"economy"}}'
# 2. Same for JFK->EWR (documented hold scenario); compare requires_instant_payment on both routes.
# 3. Fetch a fresh offer: confirm fields and what an expired offer id returns (status/code).
curl -si "${H[@]}" https://api.duffel.com/air/offers/$OFFER_ID
# 4. Instant order with balance: must succeed in test mode (confirm booking_reference present, no real balance needed).
curl -si "${H[@]}" -X POST https://api.duffel.com/air/orders -d '{"data":{"type":"instant","selected_offers":["'$OFFER_ID'"],"payments":[{"type":"balance","amount":"'$AMOUNT'","currency":"'$CUR'"}],"metadata":{"idempotency_key":"verify-1"},"passengers":[{"id":"'$PAX_ID'","title":"mr","gender":"m","given_name":"Test","family_name":"Traveller","born_on":"1990-01-01","email":"test@example.com","phone_number":"+886912345678"}]}}'
# 5. Hold order on an offer with requires_instant_payment=false: confirm payment_status.payment_required_by and booking_reference.
#    Also try hold on an offer with requires_instant_payment=true: record the error code (expect a 422).
# 6. Idempotency: repeat call 4 twice with the same metadata.idempotency_key (and, only as an experiment, with an Idempotency-Key header). Record whether the second returns
#    the same order, a duplicate_booking-type error, or a second order. Decides whether a 5xx retry on POST /air/orders is ever safe.
# 7. Cancel: quote then confirm, on (a) the instant order, (b) the hold order. Record whether (b) is cancellable.
curl -si "${H[@]}" -X POST https://api.duffel.com/air/order_cancellations -d '{"data":{"order_id":"'$ORDER_ID'"}}'
curl -si "${H[@]}" -X POST https://api.duffel.com/air/order_cancellations/$CANCEL_ID/actions/confirm
# 8. Latency of the order create call (time it): does it exceed 10 s?  curl -w '%{time_total}\n'
# 8b. List orders: GET /air/orders?limit=2, then follow ?after=<meta.after> until it is null. Confirm: (i) ordering
#     (newest first?), (ii) the `after` cursor chain walks the whole listing and ends with meta.after == null,
#     (iii) list responses include `metadata` (so metadata.idempotency_key of orders from steps 4-5 is visible),
#     (iv) whether a metadata/booking_reference filter exists (try ?booking_reference=XXXX).
#     These decide whether FindOrderByIdempotencyKey's "conclusive" answers can be trusted.
curl -si "${H[@]}" 'https://api.duffel.com/air/orders?limit=2'
# 9. Confirm instant balance failure code if possible (insufficient_balance vs other) and ratelimit header names/limits.
```
