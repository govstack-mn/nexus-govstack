package main

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"rsc.io/qr"
)

// One QR code that every bank's application can read, in the layout of EMVCo's
// merchant-presented mode, on which national QR codes are built. The Bank of
// Mongolia's own instruction for it is not public: the scheme's name in tag 26
// (PAYMENTS_QR_SCHEME) and what is inside have to be those of the instruction
// before any real money. It holds nothing about the person.
const (
	tugrik         = "496"  // ISO 4217
	governmentWork = "9399" // ISO 18245: government services
)

// tlv is one field: its tag, its length and its value.
func tlv(tag, value string) string {
	return fmt.Sprintf("%s%02d%s", tag, utf8.RuneCountInString(value), value)
}

// qrText is what the code says: pay this much, for this bill, into this account.
func qrText(scheme string, b *bill) string {
	text := tlv("00", "01") + tlv("01", "12") + // for one payment only
		tlv("26", tlv("00", scheme)+tlv("01", b.account)+tlv("02", b.Number)) +
		tlv("52", governmentWork) + tlv("53", tugrik) + tlv("54", fmt.Sprint(b.Amount)) + tlv("58", "MN") +
		tlv("59", fmt.Sprintf("STATE TREASURY %04d", b.code)) + tlv("60", "ULAANBAATAR") + tlv("62", tlv("01", b.Number)) +
		tlv("64", tlv("00", "mn")+tlv("01", cut(b.biller, 25))) + "6304"
	return text + fmt.Sprintf("%04X", crc16(text))
}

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
