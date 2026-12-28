package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blocktest"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/catalog"
)

// The manifest is what a platform's catalogue takes in.
func TestTheManifestIsValid(t *testing.T) {
	raw, err := os.ReadFile("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m catalog.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if err := catalog.ValidateManifest(m, "1.0.0"); err != nil {
		t.Fatal(err)
	}
	if m.ID != options().ID {
		t.Errorf("the manifest is of %s and the block is %s", m.ID, options().ID)
	}
}

// fake is a provider that does as the test says.
type fake struct {
	mu                sync.Mutex
	came, down        bool
	invoices, retired int
}

func (*fake) name() string { return channelQPay }

func (f *fake) invoice(_ context.Context, o invoiceOrder) (*invoice, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return nil, errors.New("down")
	}
	f.invoices++
	return &invoice{Reference: "Q-" + o.number, QR: []byte("png"), Links: []link{{"Банк", "bank://q"}}}, nil
}

func (f *fake) paid(context.Context, string, int64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return false, errors.New("down")
	}
	return f.came, nil
}

func (f *fake) withdraw(context.Context, string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.retired++
	return nil
}

func (f *fake) set(came, down bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.came, f.down = came, down
}

type world struct {
	blocktest.Block
	p   *block
	t   *testing.T
	key string
}

func newWorld(t *testing.T, way func(*blocksdk.Block) provider) *world {
	w := &world{t: t}
	zone, err := time.LoadLocation("Asia/Ulaanbaatar")
	if err != nil {
		t.Fatal(err)
	}
	w.Block = blocktest.New(t, options(), func(b *blocksdk.Block) {
		w.p = setup(b, config{address: "https://pay.example.mn", zone: zone, provider: way})
	})
	_, w.key = w.Key(permBill, "webhooks")
	return w
}

func with(f *fake) func(*blocksdk.Block) provider {
	return func(*blocksdk.Block) provider { return f }
}

func read[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("%v: %s", err, rec.Body)
	}
	return v
}

func (w *world) bill(reference, more string) bill {
	w.t.Helper()
	return read[bill](w.t, w.Do(201, "POST", "/v1/bills", w.key, fmt.Sprintf(`{"reference":%q,"amount":5000,"currency":"MNT","description":"Зөвшөөрлийн хураамж"%s}`, reference, more)))
}

func (w *world) state(b bill) string {
	w.t.Helper()
	return read[bill](w.t, w.Do(200, "GET", "/v1/bills/"+b.ID, w.key, "")).State
}

func (w *world) exec(sql string, args ...any) {
	w.t.Helper()
	if _, err := w.DB().Exec(context.Background(), sql, args...); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) count(sql string, args ...any) (n int) {
	w.t.Helper()
	if err := w.DB().QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func (w *world) run(job func(context.Context) error) {
	w.t.Helper()
	if err := job(context.Background()); err != nil {
		w.t.Fatal(err)
	}
}

// ask lets the job ask about everything now.
func (w *world) ask() {
	w.t.Helper()
	w.exec(`UPDATE payments SET next_at = now() WHERE state = 'waiting'`)
	w.run(w.p.askDue)
}

func (w *world) page(b bill, status int) pageState {
	w.t.Helper()
	w.exec(`UPDATE payments SET asked_at = NULL`)
	rec := w.Do(status, "POST", "/pay/"+b.ID+"/status", "", "{}")
	if status != 200 {
		return pageState{}
	}
	return read[pageState](w.t, rec)
}

func TestTheDocumentDescribesTheRoutes(t *testing.T) {
	if err := newWorld(t, nil).CheckOpenAPI(); err != nil {
		t.Error(err)
	}
}

func TestABillIsMadeOnceAndIsItsBillersOwn(t *testing.T) {
	t.Setenv("ENVIRONMENT", "production") // where addresses are https
	w := newWorld(t, nil)
	_, other := w.Key(permBill)
	_, bank := w.Key(permCollect)
	const order = `{"reference":"A-1","amount":5000,"currency":"MNT","description":"Хураамж"}`
	b := read[bill](t, w.Do(201, "POST", "/v1/bills", w.key, order))
	if again := read[bill](t, w.Do(200, "POST", "/v1/bills", w.key, order)); again.ID != b.ID || b.PayURL != "https://pay.example.mn/pay/"+b.ID || b.State != open {
		t.Errorf("%+v and %+v", b, again)
	}
	w.Do(409, "POST", "/v1/bills", w.key, strings.Replace(order, "5000", "6000", 1))
	w.Do(201, "POST", "/v1/bills", other, order)
	w.Do(404, "GET", "/v1/bills/"+b.ID, other, "")
	w.Do(404, "POST", "/v1/bills/"+b.ID+"/cancel", other, "")
	w.Do(403, "GET", "/v1/bills/"+b.ID, bank, "")
	w.Do(401, "GET", "/v1/bills/"+b.ID, "", "")
	for _, wrong := range []string{`"amount":0`, `"amount":-5`, `"amount":10.5`, `"amount":5000,"validMinutes":-1`, `"amount":5000,"returnUrl":"javascript:alert(1)"`, `"amount":5000,"notifyUrl":"http://10.0.0.1"`} {
		w.Do(400, "POST", "/v1/bills", w.key, `{"reference":"A-2","currency":"MNT","description":"Хураамж",`+wrong+`}`)
	}
	w.Do(400, "POST", "/v1/bills", w.key, `{"reference":"A-2","amount":5,"currency":"USD","description":"Хураамж"}`)
}

func TestABillsNumberShowsAMistake(t *testing.T) {
	right := func(number string) bool {
		sum := 0
		for i := range number {
			n := int(number[len(number)-1-i] - '0')
			if i%2 == 1 {
				if n *= 2; n > 9 {
					n -= 9
				}
			}
			sum += n
		}
		return sum%10 == 0
	}
	for serial := range int64(200) {
		number := billNumber(1001, serial)
		if len(number) != 14 || !right(number) {
			t.Fatal(number)
		}
		for i := range number {
			if wrong := number[:i] + string('0'+(number[i]-'0'+1)%10) + number[i+1:]; right(wrong) {
				t.Fatalf("%s passes for %s", wrong, number)
			}
		}
	}
}

func TestAPersonPaysAndTheBillerIsTold(t *testing.T) {
	t.Setenv("INTEGRATION_ALLOW_PRIVATE_TARGETS", "1")
	var mu sync.Mutex
	told, answer := []string{}, 500
	biller := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		told = append(told, string(body))
		w.WriteHeader(answer)
	}))
	defer biller.Close()
	f := &fake{}
	w := newWorld(t, with(f))
	w.Do(201, "POST", "/webhooks", w.key, `{"url":"https://example.mn/hook","events":["bill.paid"]}`)
	t.Setenv("ENVIRONMENT", "test") // plain http to the biller
	b := w.bill("A-1", `,"notifyUrl":"`+biller.URL+`"`)

	if s := w.page(b, 200); s.State != open || s.Way == nil || string(s.Way.QR) != "png" || len(s.Way.Links) != 1 {
		t.Fatalf("%+v", s)
	}
	w.page(b, 200)
	if f.invoices != 1 {
		t.Errorf("%d invoices for one bill", f.invoices)
	}
	// Whoever says that it was paid is not believed.
	payment := ""
	if err := w.DB().QueryRow(context.Background(), `SELECT id::text FROM payments`).Scan(&payment); err != nil {
		t.Fatal(err)
	}
	w.Do(200, "GET", "/changed/"+payment+"?qpay_payment_id=1", "", "")
	w.run(w.p.askDue)
	if got := w.state(b); got != open {
		t.Fatal(got)
	}
	f.set(true, false)
	w.Do(200, "GET", "/changed/"+payment, "", "")
	w.run(w.p.askDue)
	if got := w.state(b); got != paid {
		t.Fatal(got)
	}
	if s := w.page(b, 200); s.State != paid || s.Way != nil {
		t.Errorf("%+v", s)
	}
	w.Do(409, "POST", "/v1/bills/"+b.ID+"/cancel", w.key, "")
	w.ask()
	if n := w.count(`SELECT count(*) FROM payments`); n != 1 {
		t.Errorf("%d payments", n)
	}
	if n := w.count(`SELECT count(*) FROM block_deliveries`); n != 1 {
		t.Errorf("%d events", n)
	}

	// The biller does not answer at first, and is told again.
	w.run(w.p.notifyDue)
	w.run(w.p.notifyDue)
	mu.Lock()
	answer = 204
	mu.Unlock()
	w.exec(`UPDATE bills SET notify_at = now()`)
	w.run(w.p.notifyDue)
	w.run(w.p.notifyDue)
	mu.Lock()
	defer mu.Unlock()
	if len(told) != 2 || told[1] != `{"id":"`+b.ID+`"}` || w.count(`SELECT count(*) FROM bills WHERE notify_at IS NOT NULL`) != 0 {
		t.Errorf("told %v", told)
	}
}

func TestMoneyThatComesLate(t *testing.T) {
	f := &fake{}
	w := newWorld(t, with(f))

	// An expired bill is closed at the provider. When it was paid all the same, it is paid.
	slow := w.bill("slow", `,"validMinutes":60`)
	w.page(slow, 200)
	w.exec(`UPDATE bills SET expires_at = now()`)
	if s := w.page(slow, 200); s.Way != nil {
		t.Error("nobody begins to pay it any more")
	}
	w.run(w.p.expireDue)
	w.ask()
	if got := w.state(slow); got != expired || f.retired != 1 {
		t.Fatalf("%s, withdrawn %d times", got, f.retired)
	}
	w.ask()
	if f.retired != 1 {
		t.Error("it is withdrawn once")
	}
	f.set(true, false)
	w.ask()
	if got := w.state(slow); got != paid {
		t.Fatal(got)
	}

	// After it was cancelled nothing is owed.
	f.set(false, false)
	gone := w.bill("gone", "")
	w.page(gone, 200)
	w.Do(200, "POST", "/v1/bills/"+gone.ID+"/cancel", w.key, "")
	w.Do(200, "POST", "/v1/bills/"+gone.ID+"/cancel", w.key, "")
	f.set(true, false)
	w.ask()
	if got := w.state(gone); got != cancelled || w.count(`SELECT count(*) FROM payments WHERE state = 'surplus'`) != 1 {
		t.Fatalf("%s, and the money is a surplus", got)
	}

	// Somebody who has just paid is not cancelled.
	f.set(false, false)
	quick := w.bill("quick", "")
	w.page(quick, 200)
	f.set(true, false)
	w.Do(409, "POST", "/v1/bills/"+quick.ID+"/cancel", w.key, "")
	if got := w.state(quick); got != paid {
		t.Fatal(got)
	}

	// In the end the provider is not asked any more.
	f.set(false, false)
	old := w.bill("old", "")
	w.page(old, 200)
	w.Do(200, "POST", "/v1/bills/"+old.ID+"/cancel", w.key, "")
	w.exec(`UPDATE bills SET closed_at = now() - interval '4 days' WHERE id = $1`, old.ID)
	w.ask()
	if w.count(`SELECT count(*) FROM payments WHERE bill_id = $1 AND state = 'dropped'`, old.ID) != 1 {
		t.Error("it is still asked about")
	}
}

func TestAProviderThatIsDown(t *testing.T) {
	f := &fake{down: true}
	w := newWorld(t, with(f))
	b := w.bill("A-1", "")
	w.page(b, 502)
	f.set(false, false)
	if s := w.page(b, 200); s.Way == nil {
		t.Fatal("it is tried again")
	}
	f.set(false, true)
	if s := w.page(b, 200); s.Way == nil {
		t.Error("the QR code stays")
	}
	// One that was left half made does not stand in the way.
	c := w.bill("A-2", "")
	w.exec(`INSERT INTO payments (bill_id, channel, state) VALUES ($1, 'qpay', 'making')`, c.ID)
	f.set(false, false)
	if s := w.page(c, 200); s.Way != nil {
		t.Error("somebody else is making it")
	}
	w.exec(`UPDATE payments SET created_at = now() - interval '2 minutes' WHERE state = 'making'`)
	if s := w.page(c, 200); s.Way == nil {
		t.Error("it is made anew")
	}
}

func TestManyAtOnceMakeOneInvoiceAndOnePayment(t *testing.T) {
	f := &fake{}
	w := newWorld(t, with(f))
	_, bank := w.Key(permCollect)
	b := w.bill("A-1", "")
	together := func(do func(int)) {
		var g sync.WaitGroup
		for i := range 12 {
			g.Go(func() { do(i) })
		}
		g.Wait()
	}
	send := func(path, key, body string) int {
		req := httptest.NewRequest("POST", path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		rec := httptest.NewRecorder()
		w.Router.ServeHTTP(rec, req)
		return rec.Code
	}
	together(func(int) { send("/pay/"+b.ID+"/status", "", "{}") })
	if f.invoices != 1 {
		t.Errorf("%d invoices", f.invoices)
	}
	f.set(true, false)
	w.exec(`UPDATE payments SET asked_at = NULL`)
	var mu sync.Mutex
	taken := 0
	together(func(i int) {
		if i%2 == 0 {
			send("/pay/"+b.ID+"/status", "", "{}")
		} else if send("/billTransferRequests", bank, fmt.Sprintf(`{"requestId":"r","billInquiryRequestId":"q","billId":%q,"paymentReferenceID":"P-%d"}`, b.Number, i)) == 202 {
			mu.Lock()
			taken++
			mu.Unlock()
		}
	})
	w.ask()
	if n := w.count(`SELECT count(*) FROM payments WHERE state = 'paid'`); n != 1 || taken > 1 {
		t.Errorf("paid %d times, %d banks were told yes", n, taken)
	}
	// What the provider took besides a bank is kept as a surplus.
	if n := w.count(`SELECT count(*) FROM payments WHERE state = 'surplus'`); n != taken {
		t.Errorf("%d surplus, %d banks", n, taken)
	}
}

func TestABankAsksAndPays(t *testing.T) {
	f := &fake{}
	w := newWorld(t, with(f))
	_, bank := w.Key(permCollect)
	_, other := w.Key(permCollect)
	b := w.bill("A-1", `,"validMinutes":60`)
	w.page(b, 200) // somebody has a QR code open too

	w.Do(403, "GET", "/bills/"+b.Number, w.key, "")
	w.Do(400, "GET", "/bills/10010000000000", bank, "")
	asked := read[said](t, w.Do(202, "GET", "/bills/"+b.Number+"?fields=inquiry", bank, ""))
	if d := asked.BillDetails; asked.Code != "00" || d.Amount != 5000 || d.Status != open || d.BillerID != "1001" || d.DueDate == nil {
		t.Errorf("%+v", asked)
	}
	pay := func(status int, key, number, payment string) said {
		t.Helper()
		return read[said](t, w.Do(status, "POST", "/billTransferRequests", key, fmt.Sprintf(`{"requestId":"R1","billInquiryRequestId":"Q1","billId":%q,"paymentReferenceID":%q}`, number, payment)))
	}
	if s := pay(202, bank, b.Number, "P-1"); s.Code != "00" || s.RequestID != "R1" || w.state(b) != paid {
		t.Fatalf("%+v", s)
	}
	pay(202, bank, b.Number, "P-1")
	if s := pay(400, bank, b.Number, "P-2"); s.Reject != "Dup" {
		t.Errorf("%+v", s)
	}
	if s := pay(400, other, b.Number, "P-1"); s.Reject != "Dup" {
		t.Errorf("another bank's own number is another payment: %+v", s)
	}
	second := w.bill("A-2", "")
	if s := pay(400, bank, second.Number, "P-1"); s.Reject != "Dup" || w.state(second) != open {
		t.Errorf("one payment does not pay two bills: %+v", s)
	}
	w.Do(200, "POST", "/v1/bills/"+second.ID+"/cancel", w.key, "")
	if s := pay(400, bank, second.Number, "P-3"); s.Reject != "Und" {
		t.Errorf("%+v", s)
	}
	pay(400, bank, "123", "P-4")
	pay(400, bank, b.Number, "")
	w.ask()
	if f.retired != 1 || w.count(`SELECT count(*) FROM payments WHERE received_at IS NOT NULL`) != 1 {
		t.Errorf("the QR code is closed: %d", f.retired)
	}
}

func TestADayIsHeldAgainstTheBooks(t *testing.T) {
	w := newWorld(t, nil)
	_, bank := w.Key(permCollect)
	_, chief := w.Key(permReport)
	_, other := w.Key(permBill)
	for i, at := range []string{"2026-12-30T16:30:00Z", "2026-12-31T15:59:59Z", "2026-12-31T16:00:00Z"} { // 00:30 and 23:59 on the 31st, and midnight
		b := w.bill(fmt.Sprint("A-", i), "")
		w.Do(202, "POST", "/billTransferRequests", bank, fmt.Sprintf(`{"requestId":"r","billId":%q,"paymentReferenceID":"P-%d"}`, b.Number, i))
		w.exec(`UPDATE payments SET received_at = $1 WHERE bill_id = $2`, at, b.ID)
	}
	type list struct {
		Payments []receipt
		Totals   []total
	}
	if l := read[list](t, w.Do(200, "GET", "/v1/payments?day=2026-12-31", w.key, "")); len(l.Payments) != 2 || l.Payments[0].Reference != "A-0" || l.Payments[0].ChannelRef != "P-0" {
		t.Errorf("%+v", l)
	} else if l := read[list](t, w.Do(200, "GET", "/v1/payments?day=2026-12-31&after="+l.Payments[0].ID, w.key, "")); len(l.Payments) != 1 || l.Payments[0].Reference != "A-1" {
		t.Errorf("%+v", l)
	}
	if l := read[list](t, w.Do(200, "GET", "/v1/payments?day=2026-12-31", other, "")); len(l.Payments) != 0 {
		t.Error("another biller sees them")
	}
	if l := read[list](t, w.Do(200, "GET", "/v1/report?day=2026-12-31", chief, "")); len(l.Totals) != 1 || l.Totals[0].Count != 2 || l.Totals[0].Amount != 10000 || l.Totals[0].Channel != channelBank {
		t.Errorf("%+v", l)
	}
	w.Do(403, "GET", "/v1/report?day=2026-12-31", w.key, "")
	w.Do(400, "GET", "/v1/report?day=31.12.2026", chief, "")
}

func TestThePageAndItsSimulatedBank(t *testing.T) {
	w := newWorld(t, func(b *blocksdk.Block) provider { return simulated{b.DB()} })
	b := w.bill("A-1", `,"returnUrl":"https://hurdan.example.mn/portal#/application/1"`)
	html := w.Do(200, "GET", "/pay/"+b.ID, "", "").Body.String()
	for _, part := range []string{"5\u00a0000\u00a0₮", "Зөвшөөрлийн хураамж", b.Number, "Туршилтын төлбөр", "https://hurdan.example.mn/portal#/application/1"} {
		if !strings.Contains(html, part) {
			t.Errorf("the page has no %s", part)
		}
	}
	if en := w.Do(200, "GET", "/pay/"+b.ID+"?lang=en", "", "").Body.String(); !strings.Contains(en, "No real money moves") {
		t.Error("it is not in English")
	}
	w.Do(404, "GET", "/pay/00000000-0000-4000-8000-000000000000", "", "")
	w.Do(200, "GET", "/pay/files/page.js", "", "")
	w.Do(404, "GET", "/pay/files/pay.html", "", "")

	w.Do(409, "POST", "/pay/"+b.ID+"/simulate", "", "{}")
	w.page(b, 200)
	if s := read[pageState](t, w.Do(200, "POST", "/pay/"+b.ID+"/simulate", "", "{}")); s.State != paid || w.state(b) != paid {
		t.Errorf("%+v", s)
	}
	form := httptest.NewRequest("POST", "/pay/"+b.ID+"/status", strings.NewReader("a=b"))
	form.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	if w.Router.ServeHTTP(rec, form); rec.Code != 400 {
		t.Errorf("a form of another site: %d", rec.Code)
	}
}

func TestNobodySaysThatRealMoneyCame(t *testing.T) {
	for _, way := range []func(*blocksdk.Block) provider{with(&fake{}), nil} {
		w := newWorld(t, way)
		b := w.bill("A-1", "")
		w.page(b, 200)
		w.Do(404, "POST", "/pay/"+b.ID+"/simulate", "", "{}")
		if strings.Contains(w.Do(200, "GET", "/pay/"+b.ID, "", "").Body.String(), `id="press"`) || w.state(b) != open {
			t.Error("the simulated bank is there")
		}
	}
}

func TestTheProviderHasToBeNamed(t *testing.T) {
	set := func(more ...string) error {
		env := map[string]string{"PAYMENTS_ADDRESS": "https://pay.example.mn"}
		for i := 0; i < len(more); i += 2 {
			env[more[i]] = more[i+1]
		}
		_, err := configFromEnv(func(name string) string { return env[name] })
		return err
	}
	if set() == nil || set("PAYMENTS_PROVIDER", "test") == nil || set("PAYMENTS_PROVIDER", "qpay") == nil || set("PAYMENTS_PROVIDER", "none", "PAYMENTS_ADDRESS", "") == nil {
		t.Error("it starts without")
	}
	if err := errors.Join(set("PAYMENTS_PROVIDER", "none"), set("PAYMENTS_PROVIDER", "simulated"),
		set("PAYMENTS_PROVIDER", "qpay", "QPAY_URL", "https://merchant.example.mn", "QPAY_USER", "u", "QPAY_PASSWORD", "p", "QPAY_INVOICE_CODE", "C")); err != nil {
		t.Error(err)
	}
}

func TestQPay(t *testing.T) {
	t.Setenv("ENVIRONMENT", "test")
	tokens, rows, gone := 0, `[]`, 200
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/auth/token" {
			if user, password, _ := r.BasicAuth(); user != "u" || password != "p" {
				w.WriteHeader(401)
				return
			}
			tokens++
			_, _ = fmt.Fprintf(w, `{"access_token":"T%d","expires_in":3600}`, tokens)
			return
		}
		if r.Header.Get("Authorization") != "Bearer T2" { // the first ends early
			w.WriteHeader(401)
			return
		}
		body, _ := io.ReadAll(r.Body)
		switch r.Method + " " + r.URL.Path {
		case "POST /v2/invoice":
			if s := string(body); !strings.Contains(s, `"amount":5000`) || !strings.Contains(s, `"invoice_code":"C"`) || !strings.Contains(s, `"sender_invoice_no":"id"`) {
				t.Errorf("sent %s", s)
			}
			_, _ = fmt.Fprintf(w, `{"invoice_id":"I-1","qr_text":"x","qr_image":%q,"urls":[{"name":"Bank","description":"Банк","link":"bank://q?a=1"},{"name":"Bad","link":"javascript:alert(1)"}]}`, base64.StdEncoding.EncodeToString([]byte("png")))
		case "POST /v2/payment/check":
			_, _ = fmt.Fprintf(w, `{"count":1,"rows":%s}`, rows)
		case "DELETE /v2/invoice/I-1":
			w.WriteHeader(gone)
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	q, err := newQPay(func(name string) string {
		return map[string]string{"QPAY_URL": server.URL, "QPAY_USER": "u", "QPAY_PASSWORD": "p", "QPAY_INVOICE_CODE": "C"}[name]
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	i, err := q.invoice(ctx, invoiceOrder{payment: "id", number: "1", description: "Хураамж", amount: 5000})
	if err != nil || i.Reference != "I-1" || string(i.QR) != "png" || len(i.Links) != 1 || i.Links[0].Name != "Банк" || tokens != 2 {
		t.Fatalf("%+v %v, %d tokens", i, err, tokens)
	}
	for answer, want := range map[string]bool{
		`[]`: false,
		`[{"payment_status":"NEW","payment_amount":"5000"}]`:                                                    false,
		`[{"payment_status":"PAID","payment_amount":"4999.00","payment_currency":"MNT"}]`:                       false,
		`[{"payment_status":"PAID","payment_amount":5000,"payment_currency":"USD"}]`:                            false,
		`[{"payment_status":"PAID","payment_amount":"5000.00","payment_currency":"MNT"}]`:                       true,
		`[{"payment_status":"PAID","payment_amount":2000},{"payment_status":"PAID","payment_amount":3000}]`:     true,
		`[{"payment_status":"PAID","payment_amount":2000},{"payment_status":"REFUNDED","payment_amount":3000}]`: false,
	} {
		rows = answer
		if got, err := q.paid(ctx, "I-1", 5000); got != want || err != nil {
			t.Errorf("%s: %v %v", answer, got, err)
		}
	}
	if err := q.withdraw(ctx, "I-1"); err != nil {
		t.Error(err)
	}
	if gone = 500; q.withdraw(ctx, "I-1") == nil {
		t.Error("it did not work")
	}
}
