package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"rsc.io/qr"
)

// The QR code that every bank's application has to read: "QR кодын мессежийн
// бүтэц, заавар", order A-1 of the Governor of the Bank of Mongolia of
// 2022-01-03, changed by A-147 of 2022-05-12
// (https://www.mongolbank.mn/mn/r/3245). It is EMVCo's merchant-presented code.
// Since 2023-12-01 no other may be used for payments.
const (
	qrScheme  = "A0000008430001" // the same in every code
	tugrik    = "496"            // ISO 4217
	isPayment = "03"             // 01 is a purchase, 02 a transfer between people. Rule А-91, 5.34.10: what people pay the state is a payment

	treasuryBank = "0090" // the Ministry of Finance's number among the participants of the payment system
	trialBank    = "0000" // nobody's: a bank's application that reads a trial's code finds no such bank, so no real money goes there
)

// participants are the banks by the number in an account: who has which BIC in
// ACH+, as the Bank of Mongolia publishes it (https://www.mongolbank.mn/mn/p/1306).
var participants = map[string]string{
	"0001": "BOMUMNUB", "0003": "INEHMNUB", "0004": "TDBMMNUB", "0005": "AGMOMNUB", "0015": "GLMTMNUB", "0018": "SVEHMNUB", "0019": "TRDMMNUB",
	"0021": "ARGBMNUB", "0029": "NAIMMNUB", "0030": "CPITMNUB", "0032": "CAXBMNUB", "0033": "CHKHMNUB", "0034": "STBMMNUB", "0036": "DEVBMNUB",
	"0038": "BOGDMNUB", "0039": "MBNKMNUB", treasuryBank: "MOFUMNUB", "0095": "CSDMMNUB",
	trialBank: "TESTMNUB",
}

// cities are the only names that field 60 may have.
var cities = []string{"ULAANBAATAR", "ARKHAN-GAI", "BAYANULGII", "BAYANKHONGOR", "BULGAN", "GOVI-ALTAI", "GOVISUMBER", "DARKHAN", "DORNOGOVI", "DORNOD", "DUNDGOVI",
	"ZAVKHAN", "ERDENET", "UVURKHANGAI", "UMNUGOVI", "SUKHBAATAR", "SELENGE", "TUV", "UVS", "KHOVD", "KHUVSGUL", "KHENTII"}

// code is what a QR code says. It has nothing of the person who pays.
type code struct {
	account, category, name, city, register string
	number                                  string // the bill's, or the merchant's when it is printed once for all
	amount                                  int64  // 0 is that the person types it
	once                                    bool
}

// tlv is one field: its number, its length and its value, all of it ASCII.
func tlv(id, value string) string { return fmt.Sprintf("%s%02d%s", id, len(value), value) }

func (c code) text() string {
	kind := "11"
	if c.once {
		kind = "12"
	}
	// The table of the order gives 42 as the length of 26. That is the sum of the
	// three values; by EMVCo, whom the order follows, the length is of all that is inside.
	text := tlv("00", "01") + tlv("01", kind) +
		tlv("26", tlv("00", qrScheme)+tlv("01", participants[c.account[4:8]])+tlv("02", c.account)) +
		tlv("52", c.category) + tlv("53", tugrik)
	if c.amount > 0 {
		text += tlv("54", strconv.FormatInt(c.amount, 10))
	}
	more := tlv("01", c.number)
	if c.register != "" {
		more += tlv("03", c.register)
	}
	// 08 is what the transfer says of itself, and by which it is matched.
	more += tlv("08", c.number)
	text += tlv("58", "MN") + tlv("59", c.name) + tlv("60", c.city) + tlv("62", more) + tlv("80", isPayment) + "6304"
	return text + fmt.Sprintf("%04X", crc16(text))
}

func (b *bill) code() code {
	c := b.payee
	c.account, c.number, c.amount, c.once = b.account, b.Number, b.Amount, true
	return c
}

// treasury is who is paid by a bill that names no merchant.
var treasury = code{category: "9399", name: "TURIIN SAN", city: "ULAANBAATAR"}

func cut(s string, most int) string {
	r := []rune(s)
	return strings.TrimSpace(string(r[:min(len(r), most)]))
}

// crc16 is CRC-16/CCITT-FALSE, by which a reader knows that it read all of it.
func crc16(text string) uint16 {
	crc := uint16(0xFFFF)
	for i := range len(text) {
		crc ^= uint16(text[i]) << 8
		for range 8 {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

func qrPicture(text string) ([]byte, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return nil, err
	}
	code.Scale = 6
	return code.PNG(), nil
}

// rightIBAN is a Mongolian account number, by its length and its check digits:
// MN, two of those, four of the bank and twelve of the account.
func rightIBAN(s string) bool {
	if len(s) != 20 || !strings.HasPrefix(s, "MN") {
		return false
	}
	rest := 0
	for _, c := range s[4:] + s[:4] {
		switch {
		case c >= '0' && c <= '9':
			rest = (rest*10 + int(c-'0')) % 97
		case c >= 'A' && c <= 'Z':
			rest = (rest*100 + int(c-'A') + 10) % 97
		default:
			return false
		}
	}
	return rest == 1
}

// ours reports whether money may go to the account: the treasury's when it is
// real, and nobody's when it is a trial.
func (c config) ours(account string) bool {
	bank := treasuryBank
	if c.trial {
		bank = trialBank
	}
	return rightIBAN(account) && account[4:8] == bank
}

// field is one field of a code that was read.
type field struct {
	ID    string  `json:"id"`
	Value string  `json:"value"`
	Parts []field `json:"parts,omitempty"`
}

func fieldsOf(text string) ([]field, bool) {
	var all []field
	for text != "" {
		if len(text) < 4 {
			return all, false
		}
		n, err := strconv.Atoi(text[2:4])
		if err != nil || n < 0 || len(text) < 4+n {
			return all, false
		}
		all = append(all, field{ID: text[:2], Value: text[4 : 4+n]})
		text = text[4+n:]
	}
	return all, true
}

var (
	latinName = regexp.MustCompile(`^[A-Z0-9][A-Z0-9 .,&/-]{0,24}$`)
	anAmount  = regexp.MustCompile(`^[0-9]{1,10}(\.[0-9]{1,2})?$`)
)

// readQR reads a code and says where it differs from the Bank of Mongolia's order.
func readQR(text string) (all []field, faults []string) {
	fault := func(id string) { faults = append(faults, id) }
	all, whole := fieldsOf(text)
	if !whole || len(all) == 0 {
		return all, []string{"layout"}
	}
	have := map[string]string{}
	merchant := -1
	for i, f := range all {
		if _, twice := have[f.ID]; twice {
			fault(f.ID)
		}
		have[f.ID] = f.Value
		if f.ID == "62" || f.ID >= "26" && f.ID <= "51" {
			parts, right := fieldsOf(f.Value)
			if !right {
				fault(f.ID)
				continue
			}
			all[i].Parts = parts
			if f.ID != "62" && len(parts) > 0 && parts[0].ID == "00" && parts[0].Value == qrScheme {
				merchant = i
			}
		}
	}
	for id, right := range map[string]func(string) bool{
		"00": func(v string) bool { return v == "01" },
		"01": func(v string) bool { return v == "11" || v == "12" },
		"52": func(v string) bool { return categoryNames[v] != "" },
		"53": func(v string) bool { return v == tugrik },
		"58": func(v string) bool { return v == "MN" },
		"59": latinName.MatchString,
		"60": func(v string) bool { return slices.Contains(cities, v) },
		"80": func(v string) bool { return v == "01" || v == "02" || v == isPayment },
	} {
		if !right(have[id]) {
			fault(id)
		}
	}
	if v, there := have["54"]; there && !anAmount.MatchString(v) {
		fault("54")
	}
	if merchant < 0 {
		fault("26")
	} else {
		in := map[string]string{}
		for _, f := range all[merchant].Parts {
			in[f.ID] = f.Value
		}
		if a := in["02"]; !rightIBAN(a) || participants[a[4:8]] != in["01"] {
			fault("26")
		}
	}
	if last := all[len(all)-1]; last.ID != "63" || len(last.Value) != 4 || last.Value != fmt.Sprintf("%04X", crc16(text[:len(text)-4])) {
		fault("63")
	}
	slices.Sort(faults)
	return all, slices.Compact(faults)
}
