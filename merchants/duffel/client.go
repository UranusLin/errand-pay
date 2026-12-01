package duffel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultBaseURL = "https://api.duffel.com"
	apiVersion     = "v2"
	testPrefix     = "duffel_test_"
	defaultTimeout = 10 * time.Second
	maxRetryWait   = 5 * time.Second
	maxBody        = 8 << 20
)

// httpClient implements Client. Retry policy: a request is attempted at most
// twice. 429 is retried for every call (Duffel rejected it before processing).
// 5xx is retried only for calls that are safe to repeat; POST /air/orders is
// not, because Duffel documents no server-side idempotency, so a 5xx or
// timeout there leaves the outcome unknown and is returned to the caller.
type httpClient struct {
	token   string
	base    string
	hc      *http.Client
	timeout time.Duration
	sleep   func(context.Context, time.Duration) error
}

// New returns a client. The token must be a Duffel test token; live tokens are
// refused so the service cannot run against live mode. baseURL empty means
// https://api.duffel.com. hc may be nil.
func New(token, baseURL string, hc *http.Client) (Client, error) {
	if !strings.HasPrefix(token, testPrefix) {
		return nil, errors.New("duffel: token must be a test-mode token (prefix " + testPrefix + ")")
	}
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	if hc == nil {
		hc = &http.Client{}
	}
	return &httpClient{token: token, base: strings.TrimRight(baseURL, "/"), hc: hc, timeout: defaultTimeout, sleep: sleepCtx}, nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

type callOpts struct {
	headers  map[string]string
	retry5xx bool
}

func (c *httpClient) do(ctx context.Context, method, path string, in, out any, o callOpts) error {
	var payload []byte
	if in != nil {
		b, err := json.Marshal(map[string]any{"data": in})
		if err != nil {
			return err
		}
		payload = b
	}
	op := method + " " + strings.SplitN(path, "?", 2)[0]
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		status, hdr, body, err := c.once(ctx, method, path, payload, o)
		if err != nil {
			if cerr := ctx.Err(); cerr != nil {
				return cerr
			}
			return &TransportError{Op: op, Err: err}
		}
		if status >= 200 && status < 300 {
			if out == nil {
				return nil
			}
			if err := json.Unmarshal(body, out); err != nil {
				return fmt.Errorf("duffel: %s: decode response: %w", op, err)
			}
			return nil
		}
		lastErr = parseAPIError(status, body)
		if attempt == 0 && (status == 429 || (status >= 500 && o.retry5xx)) {
			if err := c.sleep(ctx, retryDelay(hdr)); err != nil {
				return err
			}
			continue
		}
		return lastErr
	}
	return lastErr
}

// once performs a single HTTP exchange and returns the status, headers and body.
func (c *httpClient) once(ctx context.Context, method, path string, payload []byte, o callOpts) (int, http.Header, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var rd io.Reader
	if payload != nil {
		rd = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return 0, nil, nil, errors.New("build request failed")
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Duffel-Version", apiVersion)
	req.Header.Set("Accept", "application/json")
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range o.headers {
		req.Header.Set(k, v)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		// url.Error carries only method and URL, never headers; unwrap anyway.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return 0, nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return 0, nil, nil, err
	}
	return resp.StatusCode, resp.Header, b, nil
}

func retryDelay(h http.Header) time.Duration {
	d := time.Second
	for _, k := range []string{"Retry-After", "Ratelimit-Reset"} {
		v := strings.TrimSpace(h.Get(k))
		if v == "" {
			continue
		}
		if n, err := strconv.ParseFloat(v, 64); err == nil && n >= 0 {
			d = time.Duration(n * float64(time.Second))
			break
		}
		if t, err := http.ParseTime(v); err == nil {
			d = time.Until(t)
			break
		}
	}
	if d < 0 {
		d = 0
	}
	if d > maxRetryWait {
		d = maxRetryWait
	}
	return d
}

func parseAPIError(status int, body []byte) *APIError {
	var env struct {
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
		Errors []struct {
			Type, Code, Title, Message string
		} `json:"errors"`
	}
	ae := &APIError{Status: status}
	if json.Unmarshal(body, &env) == nil {
		ae.RequestID = env.Meta.RequestID
		if len(env.Errors) > 0 {
			e := env.Errors[0]
			ae.Type, ae.Code, ae.Title, ae.Message = e.Type, e.Code, e.Title, e.Message
		}
	}
	return ae
}

// ---- wire types ----

type wireOffer struct {
	ID            string `json:"id"`
	TotalAmount   string `json:"total_amount"`
	TotalCurrency string `json:"total_currency"`
	ExpiresAt     string `json:"expires_at"`
	Owner         struct {
		Name string `json:"name"`
	} `json:"owner"`
	PaymentRequirements struct {
		RequiresInstantPayment *bool `json:"requires_instant_payment"`
	} `json:"payment_requirements"`
	Passengers []struct {
		ID         string `json:"id"`
		CabinClass string `json:"cabin_class"`
	} `json:"passengers"`
	Slices []struct {
		Origin struct {
			IATA string `json:"iata_code"`
		} `json:"origin"`
		Destination struct {
			IATA string `json:"iata_code"`
		} `json:"destination"`
		Segments []struct {
			DepartingAt string `json:"departing_at"`
			ArrivingAt  string `json:"arriving_at"`
			Marketing   struct {
				IATA string `json:"iata_code"`
			} `json:"marketing_carrier"`
			FlightNo string `json:"marketing_carrier_flight_number"`
		} `json:"segments"`
	} `json:"slices"`
}

func parseTime(s string) time.Time {
	for _, l := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if t, err := time.Parse(l, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func (w wireOffer) toOffer(cabin string) Offer {
	o := Offer{
		ID: w.ID, TotalAmount: w.TotalAmount, Currency: w.TotalCurrency, ExpiresAt: parseTime(w.ExpiresAt), Owner: w.Owner.Name, Cabin: cabin,
		// A missing field is treated as "instant payment required": the safe default.
		RequiresInstantPayment: w.PaymentRequirements.RequiresInstantPayment == nil || *w.PaymentRequirements.RequiresInstantPayment,
	}
	for _, p := range w.Passengers {
		o.PassengerIDs = append(o.PassengerIDs, p.ID)
		if o.Cabin == "" {
			o.Cabin = p.CabinClass
		}
	}
	for _, s := range w.Slices {
		sl := Slice{Origin: s.Origin.IATA, Destination: s.Destination.IATA}
		if n := len(s.Segments); n > 0 {
			first, last := s.Segments[0], s.Segments[n-1]
			sl.DepartAt, sl.ArriveAt = parseTime(first.DepartingAt), parseTime(last.ArrivingAt)
			sl.Carrier = first.Marketing.IATA
			sl.FlightNumber = first.Marketing.IATA + first.FlightNo
			sl.Stops = n - 1
		}
		o.Slices = append(o.Slices, sl)
	}
	return o
}

// ---- Client methods ----

func (c *httpClient) SearchOffers(ctx context.Context, q OfferQuery) ([]Offer, error) {
	n := q.Adults
	if n < 1 {
		n = 1
	}
	pax := make([]map[string]string, n)
	for i := range pax {
		pax[i] = map[string]string{"type": "adult"}
	}
	in := map[string]any{
		"slices":     []map[string]string{{"origin": q.Origin, "destination": q.Destination, "departure_date": q.Date}},
		"passengers": pax,
	}
	if q.Cabin != "" {
		in["cabin_class"] = q.Cabin
	}
	var out struct {
		Data struct {
			Offers []wireOffer `json:"offers"`
		} `json:"data"`
	}
	if err := c.do(ctx, "POST", "/air/offer_requests?return_offers=true", in, &out, callOpts{retry5xx: true}); err != nil {
		return nil, err
	}
	offers := make([]Offer, 0, len(out.Data.Offers))
	for _, w := range out.Data.Offers {
		offers = append(offers, w.toOffer(q.Cabin))
	}
	return offers, nil
}

func (c *httpClient) GetOffer(ctx context.Context, offerID string) (Offer, error) {
	var out struct {
		Data wireOffer `json:"data"`
	}
	if err := c.do(ctx, "GET", "/air/offers/"+url.PathEscape(offerID), nil, &out, callOpts{retry5xx: true}); err != nil {
		return Offer{}, err
	}
	return out.Data.toOffer(""), nil
}

func (c *httpClient) CreateOrder(ctx context.Context, r OrderRequest) (Order, error) {
	pax := make([]map[string]string, 0, len(r.Passengers))
	for _, p := range r.Passengers {
		pax = append(pax, map[string]string{
			"id": p.ID, "title": p.Title, "gender": p.Gender, "given_name": p.GivenName, "family_name": p.FamilyName,
			"born_on": p.BornOn, "email": p.Email, "phone_number": p.PhoneNumber,
		})
	}
	in := map[string]any{"selected_offers": []string{r.OfferID}, "passengers": pax}
	if r.Hold {
		in["type"] = "hold"
	} else {
		amount, cur := r.TotalAmount, r.Currency
		if amount == "" || cur == "" {
			o, err := c.GetOffer(ctx, r.OfferID)
			if err != nil {
				return Order{}, err
			}
			amount, cur = o.TotalAmount, o.Currency
		}
		in["type"] = "instant"
		in["payments"] = []map[string]string{{"type": "balance", "amount": amount, "currency": cur}}
	}
	opts := callOpts{} // retry5xx false: see httpClient doc
	if r.IdempotencyKey != "" {
		in["metadata"] = map[string]string{"idempotency_key": r.IdempotencyKey}
		opts.headers = map[string]string{"Idempotency-Key": r.IdempotencyKey}
	}
	var out struct {
		Data struct {
			ID               string `json:"id"`
			Type             string `json:"type"`
			BookingReference string `json:"booking_reference"`
			TotalAmount      string `json:"total_amount"`
			TotalCurrency    string `json:"total_currency"`
			PaymentStatus    struct {
				PaymentRequiredBy *string `json:"payment_required_by"`
			} `json:"payment_status"`
		} `json:"data"`
	}
	if err := c.do(ctx, "POST", "/air/orders", in, &out, opts); err != nil {
		return Order{}, err
	}
	d := out.Data
	o := Order{ID: d.ID, BookingReference: d.BookingReference, TotalAmount: d.TotalAmount, Currency: d.TotalCurrency, Hold: d.Type == "hold" || (d.Type == "" && r.Hold)}
	if o.Hold && d.PaymentStatus.PaymentRequiredBy != nil {
		if t := parseTime(*d.PaymentStatus.PaymentRequiredBy); !t.IsZero() {
			o.PaymentRequiredBy = &t
		}
	}
	return o, nil
}

func (c *httpClient) CancelOrder(ctx context.Context, orderID string) error {
	var quote struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	err := c.do(ctx, "POST", "/air/order_cancellations", map[string]string{"order_id": orderID}, &quote, callOpts{retry5xx: true})
	if err != nil {
		if hasCode(err, "already_cancelled") {
			return nil
		}
		return err
	}
	if quote.Data.ID == "" {
		return errors.New("duffel: cancellation quote has no id")
	}
	err = c.do(ctx, "POST", "/air/order_cancellations/"+url.PathEscape(quote.Data.ID)+"/actions/confirm", nil, nil, callOpts{retry5xx: true})
	if hasCode(err, "already_cancelled") {
		return nil
	}
	return err
}
