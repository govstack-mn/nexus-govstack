package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
)

const channelQPay = "qpay"

// qpay is QPay's merchant API, version 2: one QR code that the application of
// every bank in Mongolia reads. QPay publishes the addresses, but not every
// field of the bodies; those are as its other customers send them, and have to
// be tried with QPay's own test account before any real money.
type qpay struct {
	url, user, password, code string
	http                      *http.Client

	mu      sync.Mutex
	token   string
	expires time.Time
}

func newQPay(env func(string) string) (*qpay, error) {
	q := &qpay{url: strings.TrimRight(env("QPAY_URL"), "/"), user: env("QPAY_USER"), password: env("QPAY_PASSWORD"), code: env("QPAY_INVOICE_CODE"),
		// Its password goes to no other address.
		http: &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if !webAddress(q.url) || q.user == "" || q.password == "" || q.code == "" {
		return nil, errors.New("PAYMENTS_PROVIDER=qpay needs QPAY_URL, QPAY_USER, QPAY_PASSWORD and QPAY_INVOICE_CODE")
	}
	return q, nil
}

func (*qpay) name() string { return channelQPay }

// status is an answer of QPay's other than 2xx.
type status int

func (s status) Error() string { return fmt.Sprintf("QPay answered %d", int(s)) }

func (q *qpay) send(ctx context.Context, method, path string, body any, sign func(*http.Request), dst any) error {
	var content io.Reader
	if body != nil {
		content = bytes.NewReader(blockapi.Encode(body))
	}
	req, err := http.NewRequestWithContext(ctx, method, q.url+path, content)
	if err != nil {
		return errors.New("QPay's address is not valid")
	}
	sign(req)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := q.http.Do(req)
	if err != nil {
		return bare(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return status(res.StatusCode)
	}
	if dst == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(dst); err != nil {
		return fmt.Errorf("QPay's answer: %w", err)
	}
	return nil
}

func (q *qpay) signIn(ctx context.Context, anew bool) (string, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !anew && time.Now().Before(q.expires) {
		return q.token, nil
	}
	var out struct {
		Token   string      `json:"access_token"`
		Expires json.Number `json:"expires_in"`
	}
	if err := q.send(ctx, http.MethodPost, "/v2/auth/token", nil, func(r *http.Request) { r.SetBasicAuth(q.user, q.password) }, &out); err != nil {
		return "", err
	}
	if out.Token == "" {
		return "", errors.New("QPay gave no token")
	}
	// It has been seen both as seconds and as a time.
	n, _ := out.Expires.Int64()
	switch {
	case n > 1_000_000_000:
		q.expires = time.Unix(n, 0).Add(-time.Minute)
	case n > 0:
		q.expires = time.Now().Add(time.Duration(n)*time.Second - time.Minute)
	default:
		q.expires = time.Now().Add(5 * time.Minute)
	}
	q.token = out.Token
	return q.token, nil
}

func (q *qpay) call(ctx context.Context, method, path string, body, dst any) error {
	for _, anew := range []bool{false, true} {
		token, err := q.signIn(ctx, anew)
		if err != nil {
			return err
		}
		err = q.send(ctx, method, path, body, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }, dst)
		if !errors.Is(err, status(http.StatusUnauthorized)) {
			return err
		}
	}
	return status(http.StatusUnauthorized)
}

func (q *qpay) invoice(ctx context.Context, o invoiceOrder) (*invoice, error) {
	var out struct {
		ID    string `json:"invoice_id"`
		Image string `json:"qr_image"`
		URLs  []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			Link        string `json:"link"`
		} `json:"urls"`
	}
	if err := q.call(ctx, http.MethodPost, "/v2/invoice", map[string]any{
		"invoice_code": q.code, "sender_invoice_no": o.payment, "invoice_receiver_code": o.number, // never anything about the person
		"invoice_description": o.description, "amount": o.amount, "callback_url": o.callback}, &out); err != nil {
		return nil, err
	}
	picture, err := base64.StdEncoding.DecodeString(out.Image)
	if out.ID == "" || err != nil || len(picture) == 0 {
		return nil, errors.New("QPay's invoice has no id or no picture")
	}
	made := &invoice{Reference: out.ID, QR: picture}
	for _, u := range out.URLs {
		name := u.Description // in Mongolian
		if name == "" {
			name = u.Name
		}
		if to, err := url.Parse(u.Link); err != nil || name == "" || to.Scheme == "" || to.Scheme == "javascript" || to.Scheme == "data" {
			continue
		}
		made.Links = append(made.Links, link{name, u.Link})
	}
	return made, nil
}

func (q *qpay) paid(ctx context.Context, reference string, amount int64) (bool, error) {
	var out struct {
		Rows []struct {
			Status   string      `json:"payment_status"`
			Amount   json.Number `json:"payment_amount"`
			Currency string      `json:"payment_currency"`
		} `json:"rows"`
	}
	if err := q.call(ctx, http.MethodPost, "/v2/payment/check", map[string]any{"object_type": "INVOICE", "object_id": reference,
		"offset": map[string]int{"page_number": 1, "page_limit": 100}}, &out); err != nil {
		return false, err
	}
	came := 0.0
	for _, r := range out.Rows {
		if r.Status != "PAID" || r.Currency != "" && r.Currency != "MNT" {
			continue
		}
		n, err := r.Amount.Float64()
		if err != nil {
			return false, errors.New("QPay's amount is not a number")
		}
		came += n
	}
	return came >= float64(amount), nil
}

func (q *qpay) withdraw(ctx context.Context, reference string) error {
	err := q.call(ctx, http.MethodDelete, "/v2/invoice/"+url.PathEscape(reference), nil, nil)
	if errors.Is(err, status(http.StatusNotFound)) {
		return nil // it is closed already
	}
	return err
}
