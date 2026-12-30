package main

import (
	"bytes"
	"fmt"
	"image/png"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
)

const (
	treasuryIBAN = "MN610000000000001001" // made up: no bank has the number 0000
	otherIBAN    = "MN340000000000001002"
)

func newTreasury(t *testing.T, f *fake) (*world, string) {
	var way func(*blocksdk.Block) provider
	if f != nil {
		way = with(f)
	}
	w := newWorld(t, way)
	w.p.account = treasuryIBAN
	_, key := w.Key(permSettle)
	return w, key
}

type credit struct {
	ref, end, text string
	amount         int
}

func message(account string, credits ...credit) string {
	var b strings.Builder
	for _, c := range credits {
		fmt.Fprintf(&b, `<Ntry><Amt Ccy="MNT">%d.00</Amt><CdtDbtInd>CRDT</CdtDbtInd><Sts><Cd>BOOK</Cd></Sts><BookgDt><DtTm>2026-12-31T10:00:00+08:00</DtTm></BookgDt><AcctSvcrRef>%s</AcctSvcrRef><NtryDtls><TxDtls><Refs><EndToEndId>%s</EndToEndId></Refs><RmtInf><Ustrd>%s</Ustrd></RmtInf></TxDtls></NtryDtls></Ntry>`, c.amount, c.ref, c.end, c.text)
	}
	return `<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.054.001.08"><BkToCstmrDbtCdtNtfctn><Ntfctn><Acct><Id><IBAN>` + account + `</IBAN></Id></Acct>` + b.String() + `</Ntfctn></BkToCstmrDbtCdtNtfctn></Document>`
}

func (w *world) treasury(key, body string) {
	w.t.Helper()
	w.Do(202, "POST", "/v1/treasury/entries", key, body)
	w.run(w.p.matchDue)
}

func (w *world) problem(ref string) (p string) {
	w.t.Helper()
	if err := w.DB().QueryRow(w.t.Context(), `SELECT problem FROM treasury_entries WHERE reference = $1`, ref).Scan(&p); err != nil {
		w.t.Fatal(err)
	}
	return p
}

func TestATransferFromAnyBankPaysItsBill(t *testing.T) {
	w, key := newTreasury(t, nil)
	b := w.bill("A-1", "")
	body := message(treasuryIBAN, credit{"T-1", "NOTPROVIDED", "huraamj " + b.Number + " Bold", 5000})
	w.treasury(key, body)
	if got := w.state(b); got != paid {
		t.Fatal(got)
	}
	w.treasury(key, body) // the statement at the end of the day has it too
	if n := w.count(`SELECT count(*) FROM payments`); n != 1 {
		t.Errorf("%d payments", n)
	}
	w.Do(409, "POST", "/v1/treasury/entries", key, strings.Replace(body, "5000.00", "6000.00", 1))
	// The same person sends it twice: it is to be given back.
	w.treasury(key, message(treasuryIBAN, credit{"T-2", "", b.Number, 5000}))
	if n := w.count(`SELECT count(*) FROM payments WHERE state = 'surplus' AND channel = 'transfer'`); n != 1 {
		t.Errorf("%d surplus", n)
	}
	w.Do(403, "POST", "/v1/treasury/entries", w.key, body)
}

func TestWhatDoesNotFitIsLeftToAPerson(t *testing.T) {
	w, key := newTreasury(t, nil)
	b := w.bill("A-1", "")
	mistyped := b.Number[:13] + string('0'+(b.Number[13]-'0'+1)%10)
	w.treasury(key, message(treasuryIBAN, credit{"none", "", "huraamj", 5000}, credit{"typo", "", mistyped, 5000}, credit{"less", "", b.Number, 4999},
		credit{"unknown", "", billNumber(9999, 1), 5000}))
	w.treasury(key, message(otherIBAN, credit{"elsewhere", "", b.Number, 5000}))
	for ref, want := range map[string]string{"none": "no-number", "typo": "no-number", "less": "amount", "unknown": "no-bill", "elsewhere": "account"} {
		if got := w.problem(ref); got != want {
			t.Errorf("%s: %q, want %q", ref, got, want)
		}
	}
	if got := w.state(b); got != open {
		t.Error(got)
	}
	day := read[struct{ Unmatched []unmatched }](t, w.Do(200, "GET", "/v1/settlement?day=2026-12-31", key, ""))
	if len(day.Unmatched) != 5 {
		t.Errorf("%+v", day)
	}
}

// One payment is told of by a bank or a provider and by the treasury, in any order.
func TestTheSameMoneyIsCountedOnce(t *testing.T) {
	f := &fake{}
	w, key := newTreasury(t, f)
	_, bank := w.Key(permCollect)
	said := func(status int, b bill, ref string) {
		t.Helper()
		w.Do(status, "POST", "/billTransferRequests", bank, fmt.Sprintf(`{"requestId":"r","billId":%q,"paymentReferenceID":%q}`, b.Number, ref))
	}
	first := w.bill("bank first", "")
	said(202, first, "E-1")
	w.treasury(key, message(treasuryIBAN, credit{"T-1", "E-1", "", 5000}))

	second := w.bill("treasury first", "")
	w.treasury(key, message(treasuryIBAN, credit{"T-2", "E-2", second.Number, 5000}))
	said(202, second, "E-2")
	said(400, second, "E-3") // another payment of the same bill

	third := w.bill("provider", "")
	w.page(third, 200)
	f.set(true, false) // it knows, and was not asked yet
	w.treasury(key, message(treasuryIBAN, credit{"T-3", "", third.Number, 5000}))

	if n := w.count(`SELECT count(*) FROM payments WHERE state = 'paid'`); n != 3 {
		t.Errorf("%d paid", n)
	}
	if n := w.count(`SELECT count(*) FROM payments WHERE state = 'surplus'`); n != 0 {
		t.Errorf("%d surplus", n)
	}
	if n := w.count(`SELECT count(*) FROM payments WHERE channel = 'transfer'`); n != 1 {
		t.Errorf("%d transfers", n)
	}
	if n := w.count(`SELECT count(*) FROM treasury_entries WHERE payment_id IS NOT NULL`); n != 3 {
		t.Errorf("%d matched", n)
	}
	// The money is there before the provider knows of it.
	f.set(false, false)
	slow := w.bill("slow provider", "")
	w.page(slow, 200)
	w.treasury(key, message(treasuryIBAN, credit{"T-5", "Q-" + slow.Number, "", 5000}))
	f.set(true, false)
	w.ask()
	if w.state(slow) != paid || w.count(`SELECT count(*) FROM payments WHERE bill_id = $1`, slow.ID) != 1 {
		t.Error("the provider's payment is counted beside the treasury's")
	}

	// While the provider does not answer, nobody decides whose money it is.
	f.set(false, true)
	fourth := w.bill("down", "")
	f.set(false, false)
	w.page(fourth, 200)
	f.set(false, true)
	w.treasury(key, message(treasuryIBAN, credit{"T-4", "", fourth.Number, 5000}))
	if got := w.state(fourth); got != open {
		t.Fatal(got)
	}
	f.set(false, false)
	w.exec(`UPDATE treasury_entries SET next_at = now() WHERE next_at IS NOT NULL`)
	w.run(w.p.matchDue)
	if got := w.state(fourth); got != paid {
		t.Error(got)
	}
}

func TestADayAtTheTreasury(t *testing.T) {
	w, key := newTreasury(t, nil)
	_, bank := w.Key(permCollect)
	for i := range 3 {
		b := w.bill(fmt.Sprint("A-", i), "")
		w.Do(202, "POST", "/billTransferRequests", bank, fmt.Sprintf(`{"requestId":"r","billId":%q,"paymentReferenceID":"E-%d"}`, b.Number, i))
	}
	w.exec(`UPDATE payments SET received_at = '2026-12-31T02:00:00Z'`)
	w.treasury(key, message(treasuryIBAN, credit{"T-0", "E-0", "", 5000}, credit{"T-1", "E-1", "", 5000}))
	day := read[struct {
		Received, Settled counted
		Unsettled         []unsettled
	}](t, w.Do(200, "GET", "/v1/settlement?day=2026-12-31", key, ""))
	if day.Received != (counted{3, 15000}) || day.Settled != (counted{2, 10000}) || len(day.Unsettled) != 1 || day.Unsettled[0].ChannelRef != "E-2" {
		t.Errorf("%+v", day)
	}
	list := read[struct{ Payments []receipt }](t, w.Do(200, "GET", "/v1/payments?day=2026-12-31", w.key, ""))
	settled := 0
	for _, p := range list.Payments {
		if p.SettledAt != nil {
			settled++
		}
	}
	if settled != 2 {
		t.Errorf("the biller sees %d settled", settled)
	}
}

func TestOnlyTheTreasurySaysWhoseAccount(t *testing.T) {
	w, key := newTreasury(t, nil)
	b := w.bill("A-1", "")
	code := b.Number[:4]
	w.Do(403, "PUT", "/v1/billers/"+code+"/account", w.key, `{"account":"`+otherIBAN+`"}`)
	w.Do(400, "PUT", "/v1/billers/"+code+"/account", key, `{"account":"MN590000000000001001"}`)
	w.Do(404, "PUT", "/v1/billers/9999/account", key, `{"account":"`+otherIBAN+`"}`)
	if got := read[biller](t, w.Do(200, "PUT", "/v1/billers/"+code+"/account", key, `{"account":"`+otherIBAN+`"}`)); got.Account != otherIBAN || got.Code != code {
		t.Errorf("%+v", got)
	}
	if l := read[struct{ Billers []biller }](t, w.Do(200, "GET", "/v1/billers", key, "")); len(l.Billers) != 1 || l.Billers[0].Account != otherIBAN {
		t.Errorf("%+v", l)
	}
	w.treasury(key, message(otherIBAN, credit{"T-1", "", b.Number, 5000}))
	if got := w.state(b); got != paid {
		t.Error(got)
	}
}

func TestAStatementIsReadWholeOrNotAtAll(t *testing.T) {
	good := message(treasuryIBAN, credit{"T-1", "E-1", "x", 5000})
	all, _, err := readCamt(strings.NewReader(good), time.UTC)
	if err != nil || len(all) != 1 || all[0].amount != 5000 || all[0].endToEnd != "E-1" || !all[0].bookedAt.Equal(time.Date(2026, 12, 31, 2, 0, 0, 0, time.UTC)) {
		t.Fatalf("%+v %v", all, err)
	}
	for name, change := range map[string][2]string{"out": {"CRDT", "DBIT"}, "pending": {"BOOK", "PDNG"}, "taken back": {"<CdtDbtInd>", "<RvslInd>true</RvslInd><CdtDbtInd>"}} {
		if all, skipped, err := readCamt(strings.NewReader(strings.Replace(good, change[0], change[1], 1)), time.UTC); err != nil || len(all) != 0 || skipped != 1 {
			t.Errorf("%s: %+v %d %v", name, all, skipped, err)
		}
	}
	for name, change := range map[string][2]string{"mongos": {"5000.00", "5000.50"}, "dollars": {`Ccy="MNT"`, `Ccy="USD"`}, "account": {treasuryIBAN, "MN000000000000001001"}, "no reference": {"T-1", ""},
		"no date": {"2026-12-31T10:00:00+08:00", ""}, "another message": {"BkToCstmrDbtCdtNtfctn", "FIToFICstmrCdtTrf"}, "nothing": {good, ""}} {
		if _, _, err := readCamt(strings.NewReader(strings.ReplaceAll(good, change[0], change[1])), time.UTC); err == nil {
			t.Errorf("%s is taken", name)
		}
	}
	// What an acquirer sends as one sum, in an old version of the statement.
	part := `<TxDtls><Refs><EndToEndId>%s</EndToEndId></Refs><Amt Ccy="MNT">%d</Amt></TxDtls>`
	batch := func(total int) string {
		return fmt.Sprintf(`<Document><BkToCstmrStmt><Stmt><Acct><Id><IBAN>%s</IBAN></Id></Acct><Ntry><Amt Ccy="MNT">%d</Amt><CdtDbtInd>CRDT</CdtDbtInd><Sts>BOOK</Sts><BookgDt><Dt>2026-12-31</Dt></BookgDt><AcctSvcrRef>B</AcctSvcrRef><NtryDtls>`, treasuryIBAN, total) +
			fmt.Sprintf(part, "C-1", 2000) + fmt.Sprintf(part, "C-2", 3000) + `</NtryDtls></Ntry></Stmt></BkToCstmrStmt></Document>`
	}
	if all, _, err := readCamt(strings.NewReader(batch(5000)), time.UTC); err != nil || len(all) != 2 || all[1].reference != "B/C-2" || all[1].amount != 3000 {
		t.Errorf("%+v %v", all, err)
	}
	if _, _, err := readCamt(strings.NewReader(batch(4900)), time.UTC); err == nil {
		t.Error("the parts do not add up")
	}
}

func TestTheQRCodeSaysTheBill(t *testing.T) {
	// The check value of CRC-16/CCITT-FALSE.
	if got := crc16("123456789"); got != 0x29B1 {
		t.Errorf("%04X", got)
	}
	b := &bill{Number: "10010000000018", Amount: 5000, account: treasuryIBAN, code: 1001, biller: "Улсын бүртгэлийн ерөнхий газар"}
	text := qrText("mn.dgov.tpay", b)
	fields := map[string]string{}
	for r := []rune(text); len(r) > 0; {
		var n int
		if _, err := fmt.Sscanf(string(r[2:4]), "%02d", &n); err != nil || len(r) < 4+n {
			t.Fatalf("%s: %v", text, err)
		}
		fields[string(r[:2])], r = string(r[4:4+n]), r[4+n:]
	}
	if fields["54"] != "5000" || fields["53"] != "496" || fields["58"] != "MN" || !strings.Contains(fields["26"], "0120"+treasuryIBAN+"0214"+b.Number) || fields["62"] != "0114"+b.Number {
		t.Errorf("%v", fields)
	}
	if fields["63"] != fmt.Sprintf("%04X", crc16(text[:len(text)-4])) {
		t.Error("the check is wrong")
	}
	picture, err := qrPicture(text)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(bytes.NewReader(picture)); err != nil {
		t.Error(err)
	}
	for account, want := range map[string]bool{treasuryIBAN: true, otherIBAN: true, "MN590000000000001001": false, "MN61000000000000100": false, "GB610000000000001001": false, "mn610000000000001001": false} {
		if rightIBAN(account) != want {
			t.Errorf("%s: %v", account, !want)
		}
	}
}

func TestATrialGoesAllTheWay(t *testing.T) {
	w := newWorld(t, nil)
	w.Do(404, "POST", "/pay/trial", "", "{}")
	w.p.way, w.p.trial, w.p.cards, w.p.account, w.p.scheme = simulated{w.DB()}, true, true, treasuryIBAN, "mn.dgov.tpay"
	w.p.card = trialCard{simulated{w.DB()}, w.p.address}
	open := func() string {
		t.Helper()
		url := read[map[string]string](t, w.Do(201, "POST", "/pay/trial", "", "{}"))["payUrl"]
		return strings.TrimPrefix(url, "https://pay.example.mn")
	}
	path := open()
	html := w.Do(200, "GET", path, "", "").Body.String()
	for _, part := range []string{"data:image/png;base64,", `id="by-card"`, "MN61\u00a00000\u00a00000\u00a00000\u00a01001", trialBiller} {
		if !strings.Contains(html, part) {
			t.Errorf("the page has no %s", part)
		}
	}
	w.Do(409, "POST", path+"/simulate", "", `{"way":"card"}`)
	if got := read[map[string]string](t, w.Do(200, "POST", path+"/card", "", "{}"))["url"]; got != "https://pay.example.mn"+path+"/card" {
		t.Error(got)
	}
	w.Do(200, "GET", path+"/card", "", "")
	if s := read[pageState](t, w.Do(200, "POST", path+"/simulate", "", `{"way":"card"}`)); s.State != paid {
		t.Errorf("%+v", s)
	}
	w.Do(303, "GET", path+"/card", "", "")
	w.Do(409, "POST", path+"/card", "", "{}")
	second := open()
	w.page(bill{ID: strings.TrimPrefix(second, "/pay/")}, 200)
	w.Do(200, "POST", second+"/simulate", "", "{}")
	w.run(w.p.matchDue)
	if n := w.count(`SELECT count(*) FROM treasury_entries WHERE payment_id IS NOT NULL`); n != 2 {
		t.Errorf("%d are at the treasury", n)
	}
	if n := w.count(`SELECT count(*) FROM block_clients WHERE name = $1`, trialBiller); n != 1 {
		t.Errorf("%d trial billers", n)
	}
	form := httptest.NewRequest("POST", "/pay/trial", strings.NewReader("a=b"))
	rec := httptest.NewRecorder()
	if w.Router.ServeHTTP(rec, form); rec.Code != 400 {
		t.Errorf("a form of another site: %d", rec.Code)
	}
}
