package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image/png"
	"slices"
	"strings"
	"testing"
)

// The fields of a code, by hand from the tables of the order A-1.
func TestTheCodeIsTheBankOfMongolias(t *testing.T) {
	// The check value of CRC-16/CCITT-FALSE.
	if got := crc16("123456789"); got != 0x29B1 {
		t.Errorf("%04X", got)
	}
	once := code{account: treasuryIBAN, category: "9399", name: "ULSIIN BURTGEL", city: "ULAANBAATAR", register: "1234567", number: "10010000000018", amount: 5000, once: true}
	want := "000201" + "010212" +
		"2654" + "0014A0000008430001" + "0108MOFUMNUB" + "0220" + treasuryIBAN +
		"52049399" + "5303496" + "54045000" + "5802MN" + "5914ULSIIN BURTGEL" + "6011ULAANBAATAR" +
		"6247" + "011410010000000018" + "03071234567" + "081410010000000018" + "800203" + "6304"
	want += fmt.Sprintf("%04X", crc16(want))
	text := once.text()
	if text != want {
		t.Errorf("\n%s\n%s", text, want)
	}
	if fields, faults := readQR(text); len(faults) != 0 || len(fields) != 12 {
		t.Errorf("%v %v", fields, faults)
	}
	printed := once
	printed.once, printed.amount = false, 0
	if text := printed.text(); !strings.HasPrefix(text, "000201010211") || strings.Contains(text, "54045000") {
		t.Error(text)
	}
	picture, err := qrPicture(text)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(bytes.NewReader(picture)); err != nil {
		t.Error(err)
	}

	for name, c := range map[string]struct {
		change [2]string
		fault  string
	}{
		"another scheme": {[2]string{"A0000008430001", "A0000008430002"}, "26"}, "another bank": {[2]string{"MOFUMNUB", "GLMTMNUB"}, "26"},
		"account": {[2]string{treasuryIBAN, "MN060090000000001001"}, "26"}, "category": {[2]string{"52049399", "52040001"}, "52"},
		"currency": {[2]string{"5303496", "5303840"}, "53"}, "place": {[2]string{"ULAANBAATAR", "ULAN BATORS"}, "60"},
		"small letters": {[2]string{"ULSIIN BURTGEL", "ulsiin burtgel"}, "59"}, "no kind": {[2]string{"800203", ""}, "80"}, "misread": {[2]string{"54045000", "54049000"}, "63"},
	} {
		if _, faults := readQR(strings.Replace(text, c.change[0], c.change[1], 1)); !slices.Contains(faults, c.fault) {
			t.Errorf("%s: %v", name, faults)
		}
	}
	for _, broken := range []string{"", "0", "00", "0099", "00-101", text[:len(text)-1], "hello"} {
		if _, faults := readQR(broken); len(faults) == 0 {
			t.Errorf("%q is right", broken)
		}
	}
}

func TestTheListsAreWhole(t *testing.T) {
	if len(categories) != 276 || len(categoryNames) != 276 || len(cities) != 22 || categoryNames["9222"] != "Төрийн үйлчилгээний байгууллагуудын торгууль" {
		t.Errorf("%d categories, %d cities", len(categories), len(cities))
	}
	for name, want := range map[string]string{"Улсын бүртгэлийн ерөнхий газар": "ULSYN BURTGELIIN ERUNKHII", "Татварын ерөнхий газар": "TATVARYN ERUNKHII GAZAR", "№ 5": "5"} {
		if got := latin(name); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
	for account, want := range map[string]bool{treasuryIBAN: true, otherIBAN: true, trialIBAN: true, "MN060090000000001001": false, "MN05009000000000100": false, "GB050090000000001001": false, "mn050090000000001001": false} {
		if rightIBAN(account) != want {
			t.Errorf("%s: %v", account, !want)
		}
	}
	// Nothing but the treasury's when it is real, and nothing of the treasury's when it is not.
	if real, trial := (config{}), (config{trial: true}); !real.ours(treasuryIBAN) || real.ours(trialIBAN) || trial.ours(treasuryIBAN) || !trial.ours(trialIBAN) {
		t.Error("an account is let through")
	}
}

const applying = `{"register":"1234567","name":"Улсын бүртгэлийн ерөнхий газар","category":"9399","contact":"Санхүүгийн алба"}`

func (w *world) merchant(settle string) merchant {
	w.t.Helper()
	m := read[merchant](w.t, w.Do(201, "POST", "/v1/merchants", w.key, applying))
	return read[merchant](w.t, w.Do(200, "POST", "/v1/treasury/merchants/"+m.Number+"/decision", settle, `{"state":"active"}`))
}

func TestAMerchantIsLetIn(t *testing.T) {
	w, settle := newTreasury(t, nil)
	m := read[merchant](t, w.Do(201, "POST", "/v1/merchants", w.key, applying))
	at, decision := "/v1/merchants/"+m.Number, "/v1/treasury/merchants/"+m.Number+"/decision"
	if m.State != pending || m.LatinName != "ULSYN BURTGELIIN ERUNKHII" || m.City != "ULAANBAATAR" || m.Account != treasuryIBAN || m.PageURL != "" || len(m.Number) != 14 || m.Number[0] != '0' || checkDigit(m.Number[:13]) != m.Number[13] {
		t.Errorf("%+v", m)
	}
	w.Do(409, "POST", "/v1/merchants", w.key, applying)
	bill := func(status int, key, reference string) string {
		t.Helper()
		return w.Do(status, "POST", "/v1/bills", key, `{"reference":"`+reference+`","amount":5000,"currency":"MNT","description":"Хураамж","merchant":"`+m.Number+`"}`).Body.String()
	}
	bill(400, w.key, "early")
	w.Do(409, "GET", at+"/qr", w.key, "")
	w.Do(404, "GET", "/merchants/"+m.Number, "", "")

	w.Do(403, "POST", decision, w.key, `{"state":"active"}`)
	w.Do(400, "POST", decision, settle, `{"state":"refused"}`) // it says why
	w.Do(400, "POST", decision, settle, `{"state":"active","account":"`+trialIBAN+`"}`)
	w.Do(409, "POST", decision, settle, `{"state":"suspended","reason":"x"}`)
	m = read[merchant](t, w.Do(200, "POST", decision, settle, `{"state":"active","account":"`+otherIBAN+`"}`))
	if m.State != active || m.Account != otherIBAN || m.PageURL != "https://pay.example.mn/merchants/"+m.Number {
		t.Errorf("%+v", m)
	}

	printed := read[codeAnswer](t, w.Do(200, "GET", at+"/qr", w.key, ""))
	if len(printed.Faults) != 0 || !strings.Contains(printed.Text, otherIBAN) || !strings.Contains(printed.Text, "0114"+m.Number) || !strings.HasPrefix(printed.Text, "000201010211") {
		t.Errorf("%+v", printed)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(printed.Picture, "data:image/png;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(bytes.NewReader(raw)); err != nil {
		t.Error(err)
	}
	if html := w.Do(200, "GET", "/merchants/"+m.Number+"?lang=en", "", "").Body.String(); !strings.Contains(html, m.Name) || !strings.Contains(html, "Төрийн бусад үйлчилгээ") {
		t.Error(html)
	}

	// Its bills say who is paid. Another system's do not.
	if got := bill(201, w.key, "B-1"); !strings.Contains(got, `"merchant":"`+m.Number+`"`) {
		t.Error(got)
	}
	var id string
	if err := w.DB().QueryRow(t.Context(), `SELECT id::text FROM bills`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	b, err := w.p.billBy(t.Context(), w.DB(), `b.id = $1`, id)
	if err != nil || b.biller != m.Name || !strings.Contains(b.code().text(), "03071234567") || !strings.Contains(b.code().text(), otherIBAN) {
		t.Errorf("%+v %v", b, err)
	}
	_, stranger := w.Key(permBill)
	bill(400, stranger, "B-2")
	w.Do(404, "GET", at, stranger, "")

	w.Do(200, "POST", decision, settle, `{"state":"suspended","reason":"Данс шалгаж байна"}`)
	bill(400, w.key, "late")
	w.Do(404, "GET", "/merchants/"+m.Number, "", "")
	w.Do(200, "POST", decision, settle, `{"state":"active"}`)
	if n := w.count(`SELECT count(*) FROM block_audit WHERE target = 'merchant:` + m.Number + `'`); n != 4 {
		t.Errorf("%d in the audit", n)
	}
	if l := read[struct{ Merchants []merchant }](t, w.Do(200, "GET", "/v1/merchants", stranger, "")); len(l.Merchants) != 0 {
		t.Errorf("%+v", l)
	}
	if l := read[struct{ Merchants []merchant }](t, w.Do(200, "GET", "/v1/treasury/merchants", settle, "")); len(l.Merchants) != 1 {
		t.Errorf("%+v", l)
	}
}

func TestWhoAppliesDoesNotDecide(t *testing.T) {
	w, _ := newTreasury(t, nil)
	both, key := w.Key(permBill, permSettle)
	body := strings.Replace(applying, `{`, `{"client":"`+both.ID+`",`, 1)
	m := read[merchant](t, w.Do(201, "POST", "/v1/treasury/merchants", key, body))
	w.Do(403, "POST", "/v1/treasury/merchants/"+m.Number+"/decision", key, `{"state":"active"}`)
	_, other := w.Key(permSettle)
	w.Do(200, "POST", "/v1/treasury/merchants/"+m.Number+"/decision", other, `{"state":"refused","reason":"Гэрээ алга"}`)
	w.Do(201, "POST", "/v1/treasury/merchants", key, body) // it may apply again
	w.Do(400, "POST", "/v1/treasury/merchants", key, applying)
}

func TestAnApplicationIsLookedAt(t *testing.T) {
	w, _ := newTreasury(t, nil)
	for name, change := range map[string][2]string{"register": {"1234567", "123456"}, "category": {"9399", "9398"}, "name": {"Улсын бүртгэлийн ерөнхий газар", " "}, "contact": {"Санхүүгийн алба", ""},
		"city": {`"contact"`, `"city":"Улаанбаатар","contact"`}, "latin": {`"contact"`, `"latinName":"НЭР","contact"`}, "long": {`"contact"`, `"latinName":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","contact"`}} {
		if rec := w.Do(400, "POST", "/v1/merchants", w.key, strings.Replace(applying, change[0], change[1], 1)); !strings.Contains(rec.Body.String(), "INVALID") {
			t.Errorf("%s: %s", name, rec.Body)
		}
	}
}

// Whoever scans a printed code types the amount: nobody billed it before.
func TestMoneyByAPrintedCode(t *testing.T) {
	w, settle := newTreasury(t, nil)
	m := w.merchant(settle)
	w.treasury(settle, message(treasuryIBAN, credit{"T-1", "", m.Number, 7000}, credit{"T-2", "", m.Number, 7000}))
	w.treasury(settle, message(otherIBAN, credit{"T-3", "", m.Number, 7000}))
	w.treasury(settle, message(treasuryIBAN, credit{"T-1", "", m.Number, 7000}))
	if n := w.count(`SELECT count(*) FROM bills b JOIN merchants m ON m.id = b.merchant_id WHERE b.state = 'paid' AND b.amount = 7000`); n != 2 {
		t.Errorf("%d bills", n)
	}
	if got := w.problem("T-3"); got != "account" {
		t.Error(got)
	}
	unknown := "0000000000999"
	w.treasury(settle, message(treasuryIBAN, credit{"T-4", "", unknown + string(checkDigit(unknown)), 7000}))
	if got := w.problem("T-4"); got != "no-bill" {
		t.Error(got)
	}
}

func TestACodeIsTriedWithoutASignIn(t *testing.T) {
	w := newWorld(t, nil)
	got := read[codeAnswer](t, w.Do(200, "POST", "/merchants/sample", "", `{"name":"Дархан-Уул аймгийн ЗДТГ","category":"9222","city":"DARKHAN","amount":20000}`))
	// A bank's application finds no such bank.
	if len(got.Faults) != 0 || !strings.Contains(got.Text, "TESTMNUB") || !strings.Contains(got.Text, "540520000") {
		t.Errorf("%+v", got)
	}
	w.Do(400, "POST", "/merchants/sample", "", `{"name":"x","category":"1"}`)
	if again := read[codeAnswer](t, w.Do(200, "POST", "/merchants/read", "", `{"text":"`+strings.Replace(got.Text, "540520000", "540530000", 1)+`"}`)); !slices.Equal(again.Faults, []string{"63"}) {
		t.Errorf("%v", again.Faults)
	}
	w.Do(400, "POST", "/merchants/read", "", `{"text":"`+strings.Repeat("9", 601)+`"}`)
	if l := w.Do(200, "GET", "/merchants/lists.json", "", "").Body.String(); !strings.Contains(l, "KHUVSGUL") {
		t.Error(l)
	}
	if n := w.count(`SELECT count(*) FROM merchants`); n != 0 {
		t.Errorf("%d are kept", n)
	}
}
