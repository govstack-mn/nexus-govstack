package main

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// A merchant is an organisation that people pay. The system that bills for it
// applies, and the treasury decides: only then may a bill name it, and only then
// has it a QR code. The Bank of Mongolia's rule asks an acquirer to know its
// merchants and to have a contract with each (А-91, 5.3, 5.4 and 5.34.5); that
// is between people, and the decision here says that it was done.

const (
	pending   = "pending"
	active    = "active"
	refused   = "refused"
	suspended = "suspended"

	eventMerchant = "merchant.decided"
)

// categories are the "Мерчантын үйл ажиллагааны ангиллын код" of
// https://www.mongolbank.mn/mn/p/1307.
//
//go:embed categories.json
var categoriesFile []byte

type category struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

var categories, categoryNames = func() (all []category, names map[string]string) {
	if err := json.Unmarshal(categoriesFile, &all); err != nil {
		panic(err)
	}
	names = map[string]string{}
	for _, c := range all {
		names[c.Code] = c.Name
	}
	return all, names
}()

type merchant struct {
	Number    string     `json:"number"`
	Register  string     `json:"register"`
	Name      string     `json:"name"`
	LatinName string     `json:"latinName"`
	Category  string     `json:"category"`
	City      string     `json:"city"`
	Account   string     `json:"account"`
	Contact   string     `json:"contact"`
	Biller    string     `json:"biller"`
	State     string     `json:"state"`
	Reason    string     `json:"reason"`
	AppliedAt time.Time  `json:"appliedAt"`
	DecidedAt *time.Time `json:"decidedAt"`
	PageURL   string     `json:"pageUrl"` // with the QR code to print; "" until it is active

	id, client, appliedBy string
}

const merchantFrom = `SELECT m.number, m.register, m.name, m.latin_name, m.category, m.city, coalesce(nullif(m.account, ''), i.account), m.contact, c.name, m.state, m.reason, m.applied_at, m.decided_at,
	m.id::text, m.client_id::text, m.applied_by
	FROM merchants m JOIN block_clients c ON c.id = m.client_id JOIN billers i ON i.client_id = m.client_id WHERE `

func (p *block) merchantsBy(ctx context.Context, db blockapi.Querier, where string, args ...any) ([]merchant, error) {
	rows, err := db.Query(ctx, merchantFrom+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (m merchant, err error) {
		err = row.Scan(&m.Number, &m.Register, &m.Name, &m.LatinName, &m.Category, &m.City, &m.Account, &m.Contact, &m.Biller, &m.State, &m.Reason, &m.AppliedAt, &m.DecidedAt, &m.id, &m.client, &m.appliedBy)
		if m.Account == "" {
			m.Account = p.account
		}
		if m.State == active {
			m.PageURL = p.address + "/merchants/" + m.Number
		}
		return m, err
	})
}

func (p *block) merchantBy(ctx context.Context, db blockapi.Querier, where string, args ...any) (*merchant, error) {
	all, err := p.merchantsBy(ctx, db, where, args...)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, blockapi.Missing("merchant")
	}
	return &all[0], nil
}

func (m *merchant) code() code {
	return code{account: m.Account, category: m.Category, name: m.LatinName, city: m.City, register: m.Register, number: m.Number}
}

type application struct {
	Register  string `json:"register"`
	Name      string `json:"name"`
	LatinName string `json:"latinName"`
	Category  string `json:"category"`
	City      string `json:"city"`
	Contact   string `json:"contact"`
}

var sevenDigits = regexp.MustCompile(`^[0-9]{7}$`)

func (a *application) check() error {
	a.Name, a.Contact = strings.TrimSpace(a.Name), strings.TrimSpace(a.Contact)
	if a.LatinName = strings.ToUpper(strings.TrimSpace(a.LatinName)); a.LatinName == "" {
		a.LatinName = latin(a.Name)
	}
	if a.City == "" {
		a.City = treasury.city
	}
	switch {
	case !sevenDigits.MatchString(a.Register):
		return blockapi.Invalid("register is the organisation's number in the state registry, 7 digits")
	case a.Name == "" || utf8.RuneCountInString(a.Name) > 200:
		return blockapi.Invalid("name is the organisation's, up to 200 characters")
	case !latinName.MatchString(a.LatinName):
		return blockapi.Invalid("latinName is what a bank's application shows: up to 25 Latin letters, digits and spaces")
	case categoryNames[a.Category] == "":
		return blockapi.Invalid("category is one of the Bank of Mongolia's codes of what a merchant does (/merchants/lists.json)")
	case !slices.Contains(cities, a.City):
		return blockapi.Invalid("city is one of the names in the Bank of Mongolia's order (/merchants/lists.json)")
	case a.Contact == "" || utf8.RuneCountInString(a.Contact) > 200:
		return blockapi.Invalid("contact is the office that answers for payments, up to 200 characters")
	}
	return nil
}

var letters = strings.NewReplacer("А", "A", "Б", "B", "В", "V", "Г", "G", "Д", "D", "Е", "E", "Ё", "YO", "Ж", "J", "З", "Z", "И", "I", "Й", "I", "К", "K", "Л", "L", "М", "M", "Н", "N", "О", "O",
	"Ө", "U", "П", "P", "Р", "R", "С", "S", "Т", "T", "У", "U", "Ү", "U", "Ф", "F", "Х", "KH", "Ц", "TS", "Ч", "CH", "Ш", "SH", "Щ", "SH", "Ъ", "I", "Ы", "Y", "Ь", "I", "Э", "E", "Ю", "YU", "Я", "YA")

// latin proposes a name for a code, by whole words: whoever applies may write a better one.
func latin(name string) string {
	out := ""
	for _, word := range strings.FieldsFunc(letters.Replace(strings.ToUpper(name)), func(r rune) bool { return r > unicode.MaxASCII || !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len(out)+1+len(word) > 25 {
			break
		}
		out = strings.TrimSpace(out + " " + word)
	}
	return out
}

func (p *block) enrol(ctx context.Context, actor, client string, a application) (made *merchant, err error) {
	if err := a.check(); err != nil {
		return nil, err
	}
	err = p.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := p.billerCode(ctx, tx, client); err != nil {
			return err
		}
		var serial int64
		if err := tx.QueryRow(ctx, `SELECT nextval('merchant_serial')`).Scan(&serial); err != nil {
			return err
		}
		digits := fmt.Sprintf("0%012d", serial)
		number := digits + string(checkDigit(digits))
		_, err := tx.Exec(ctx, `INSERT INTO merchants (number, client_id, register, name, latin_name, category, city, contact, applied_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			number, client, a.Register, a.Name, a.LatinName, a.Category, a.City, a.Contact, actor)
		var database *pgconn.PgError
		if errors.As(err, &database) && database.ConstraintName == "merchants_once" {
			return blockapi.Conflict("REGISTERED", "this merchant is registered already")
		}
		if err != nil {
			return err
		}
		if made, err = p.merchantBy(ctx, tx, `m.number = $1`, number); err != nil {
			return err
		}
		return blocksdk.Audit(ctx, tx, blocksdk.Entry{Actor: actor, Action: "merchant.applied", Target: "merchant:" + number, Detail: map[string]any{"register": a.Register, "name": a.Name}})
	})
	return made, err
}

// apply is a system's, for an organisation that it bills for.
func (p *block) apply(r request, c blocksdk.Client) (any, error) {
	var in application
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	m, err := p.enrol(r.Context(), c.Actor(), c.ID, in)
	if err != nil {
		return nil, err
	}
	return blockapi.Created(m), nil
}

func (p *block) myMerchants(r request, c blocksdk.Client) (any, error) {
	all, err := p.merchantsBy(r.Context(), p.DB(), `m.client_id = $1 ORDER BY m.applied_at, m.id`, c.ID)
	return map[string]any{"merchants": all}, err
}

func (p *block) myMerchant(r request, c blocksdk.Client) (any, error) {
	return p.merchantBy(r.Context(), p.DB(), `m.number = $1 AND m.client_id = $2`, r.Param("number"), c.ID)
}

// Of the treasury, by its key or in the block's window.

func (p *block) allMerchants(r request) (any, error) {
	all, err := p.merchantsBy(r.Context(), p.DB(), `true ORDER BY m.state = 'pending' DESC, m.applied_at DESC, m.id LIMIT 1000`)
	return map[string]any{"merchants": all}, err
}

func (p *block) applyFor(r request) (any, error) {
	var in struct {
		Client string `json:"client"`
		application
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	var may bool
	if err := p.DB().QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM block_clients WHERE id = $1 AND revoked_at IS NULL AND $2 = ANY(permissions))`, blocksdk.ID(in.Client), permBill).Scan(&may); err != nil {
		return nil, err
	}
	if !may {
		return nil, blockapi.Invalid("client is the id of a system that may send bills")
	}
	m, err := p.enrol(r.Context(), r.By.Actor, in.Client, in.application)
	if err != nil {
		return nil, err
	}
	return blockapi.Created(m), nil
}

// decide lets a merchant in, refuses it or stops it. Whoever applied does not
// decide, but in a trial, which may have one person only.
func (p *block) decide(r request) (any, error) {
	var in struct {
		State   string `json:"state"`
		Reason  string `json:"reason"`
		Account string `json:"account"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	in.Reason, in.Account = strings.TrimSpace(in.Reason), strings.ReplaceAll(in.Account, " ", "")
	switch {
	case in.State != active && in.State != refused && in.State != suspended:
		return nil, blockapi.Invalid("state is active, refused or suspended")
	case in.State != active && in.Reason == "" || utf8.RuneCountInString(in.Reason) > 500:
		return nil, blockapi.Invalid("reason says why, in up to 500 characters")
	case in.Account != "" && !p.ours(in.Account):
		return nil, blockapi.Invalid(p.whichAccount())
	}
	ctx := r.Context()
	var out *merchant
	err := p.InTx(ctx, func(tx pgx.Tx) error {
		m, err := p.merchantBy(ctx, tx, `m.number = $1 FOR UPDATE OF m`, r.Param("number"))
		if err != nil {
			return err
		}
		switch {
		case m.appliedBy == r.By.Actor && !p.trial:
			return blockapi.Forbidden("somebody other than who applied has to decide")
		case !slices.Contains(map[string][]string{active: {pending, suspended}, refused: {pending}, suspended: {active}}[in.State], m.State):
			return blockapi.Conflict("STATE", "the merchant is "+m.State)
		case in.State == active && in.Account == "" && !p.ours(m.Account):
			return blockapi.Conflict("NO_ACCOUNT", "neither the merchant nor its biller has an account: "+p.whichAccount())
		}
		if _, err := tx.Exec(ctx, `UPDATE merchants SET state = $2, reason = $3, account = CASE WHEN $4 <> '' THEN $4 ELSE account END, decided_by = $5, decided_at = now() WHERE id = $1`,
			m.id, in.State, in.Reason, in.Account, r.By.Actor); err != nil {
			return err
		}
		if out, err = p.merchantBy(ctx, tx, `m.id = $1`, m.id); err != nil {
			return err
		}
		if err := blocksdk.Audit(ctx, tx, blocksdk.Entry{Actor: r.By.Actor, Action: "merchant." + in.State, Target: "merchant:" + m.Number,
			Detail: map[string]any{"from": m.State, "reason": in.Reason, "account": out.Account, "accountBefore": m.Account}}); err != nil {
			return err
		}
		return p.Publish(ctx, tx, m.client, eventMerchant, map[string]any{"number": m.Number, "state": in.State})
	})
	return out, err
}

func (c config) whichAccount() string {
	if c.trial {
		return "account of a trial is an IBAN of the bank " + trialBank + ", which nobody is"
	}
	return "account is an IBAN at the treasury: MN, two check digits, " + treasuryBank + " and twelve digits"
}

type codeAnswer struct {
	Text    string   `json:"text"`
	Picture string   `json:"picture"` // a data: URL
	Fields  []field  `json:"fields"`
	Faults  []string `json:"faults"` // the numbers of the fields that differ from the order
}

func answerOf(text string) (*codeAnswer, error) {
	picture, err := qrPicture(text)
	if err != nil {
		return nil, blockapi.Invalid("the text is too long for a QR code")
	}
	out := codeAnswer{Text: text, Picture: pictureURL(picture), Faults: []string{}}
	var faults []string
	if out.Fields, faults = readQR(text); faults != nil {
		out.Faults = faults
	}
	return &out, nil
}

func pictureURL(png []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
}

// merchantQR is the code that a merchant prints and puts up.
func (p *block) merchantQR(r request, c blocksdk.Client) (any, error) {
	m, err := p.merchantBy(r.Context(), p.DB(), `m.number = $1 AND m.client_id = $2`, r.Param("number"), c.ID)
	if err != nil {
		return nil, err
	}
	if m.State != active {
		return nil, blockapi.Conflict("STATE", "the merchant is "+m.State)
	}
	return answerOf(m.code().text())
}

// lists are what the fields category and city may have.
func lists(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=3600")
	blocksdk.Answer(w, http.StatusOK, map[string]any{"categories": categories, "cities": cities})
}

// anybody is for the pages without a sign-in, which keep nothing.
func (p *block) anybody(h blockapi.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if kind, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";"); strings.TrimSpace(kind) != "application/json" {
			blocksdk.Fail(w, http.StatusBadRequest, "INVALID", "the body has to be JSON")
			return
		}
		if !p.Within(blocksdk.Client{ID: "page:anybody"}) {
			blocksdk.TooMany(w)
			return
		}
		p.Answer(request{Request: r, W: w, By: blockapi.Who{Actor: itself}}, h)
	}
}

// sample is a code of nobody's, for whoever wants to see how one is made. Its
// account is of the bank that is not there.
func (p *block) sample(r request) (any, error) {
	var in struct {
		Name     string `json:"name"`
		Latin    string `json:"latinName"`
		Category string `json:"category"`
		City     string `json:"city"`
		Amount   int64  `json:"amount"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	if in.Amount < 0 || in.Amount > 9_999_999_999 {
		return nil, blockapi.Invalid("amount is in whole tugriks, up to ten digits")
	}
	a := application{Register: "0000000", Name: in.Name, LatinName: in.Latin, Category: in.Category, City: in.City, Contact: "-"}
	if err := a.check(); err != nil {
		return nil, err
	}
	digits := fmt.Sprintf("0%012d", 0)
	c := code{account: "MN610000000000001001", category: a.Category, name: a.LatinName, city: a.City, register: a.Register, number: digits + string(checkDigit(digits)), amount: in.Amount, once: in.Amount > 0}
	return answerOf(c.text())
}

// readCode says what a code has inside, and where it differs from the order.
func (p *block) readCode(r request) (any, error) {
	var in struct {
		Text string `json:"text"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	if in.Text = strings.TrimSpace(in.Text); in.Text == "" || len(in.Text) > 600 {
		return nil, blockapi.Invalid("text is what a QR code says, up to 600 characters")
	}
	return answerOf(in.Text)
}

type merchantView struct {
	Merchant *merchant
	Category string
	Account  string
	QR       template.URL
	Lang     string
	T        map[string]string
}

// showMerchant is the page to print.
func (p *block) showMerchant(w http.ResponseWriter, r *http.Request) {
	v := merchantView{Lang: "mn"}
	if r.URL.Query().Get("lang") == "en" {
		v.Lang = "en"
	}
	v.T = texts[v.Lang]
	m, err := p.merchantBy(r.Context(), p.DB(), `m.number = $1 AND m.state = 'active'`, chi.URLParam(r, "number"))
	var none blockapi.Problem
	status := http.StatusOK
	switch {
	case errors.As(err, &none):
		status = http.StatusNotFound
	case err != nil:
		blocksdk.Broken(w, r, err)
		return
	default:
		picture, err := qrPicture(m.code().text())
		if err != nil {
			blocksdk.Broken(w, r, err)
			return
		}
		v.Merchant, v.Category, v.Account = m, categoryNames[m.Category], spaced(m.Account)
		v.QR = template.URL(pictureURL(picture)) // #nosec G203 -- letters, digits and +/= only
	}
	p.pageOf(w, "merchant.html", status, v)
}

// standing makes a bill of money that came by a merchant's printed code: nobody
// billed it, and the merchant is told of it as of any other.
func (p *block) standing(ctx context.Context, entry string, e entry, number string) (string, error) {
	m, err := p.merchantBy(ctx, p.DB(), `m.number = $1 AND m.state IN ('active', 'suspended')`, number)
	var none blockapi.Problem
	if errors.As(err, &none) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if m.Account != e.account {
		return "", errOtherAccount
	}
	b, _, err := p.make(ctx, blocksdk.Client{ID: m.client}, order{Reference: "qr-" + entry, Amount: e.amount, Currency: "MNT", Description: "Тогтмол QR кодоор төлсөн", merchant: m.id})
	if err != nil {
		return "", err
	}
	return b.ID, nil
}

var errOtherAccount = errors.New("the money came to another account than the merchant's")
