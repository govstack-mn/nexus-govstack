package main

import (
	"context"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/jackc/pgx/v5"
)

// Somebody applies for another. A parent or a guardian does for a child and
// whoever leads an organisation for it: those in charge note that, from a
// register that knows. A power of attorney the person gives themselves, to
// whom they name, and takes back when they like.
//
// The application is the other's: it is found among theirs, its answer is
// theirs, and it says who acted and by what right.

const (
	kindParent         = "parent"
	kindGuardian       = "guardian"
	kindOrganisation   = "organisation"
	kindRepresentative = "representative"

	// A power of attorney lasts a year when nobody says how long, and never more
	// than three.
	mandateYears    = 1
	maxMandateYears = 3
	maxMandates     = 50 // that one person gives
)

// mandate is the right of holder to apply for person.
type mandate struct {
	ID        string     `json:"id"`
	Kind      string     `json:"kind"`
	Given     bool       `json:"given"`    // by the person themselves
	Services  []string   `json:"services"` // null is every service
	Until     *time.Time `json:"until"`
	CreatedAt time.Time  `json:"createdAt"`
	Client    string     `json:"client,omitempty"`
	pair
}

// pair is what of a mandate is kept sealed.
type pair struct {
	Holder     string `json:"holder"`
	HolderName string `json:"holderName"`
	Person     string `json:"person"`
	PersonName string `json:"personName"`
	Basis      string `json:"basis"`
	// What is known of the person, as a sign-in would say it. An application for
	// them has this and nothing else in the fields that nobody types.
	Claims map[string]any `json:"claims,omitempty"`
}

// acting is who filled in an application for its applicant.
type acting struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Mandate string `json:"mandate"`
	Kind    string `json:"kind"`
	Basis   string `json:"basis,omitempty"`
	Email   string `json:"email,omitempty"` // where the answer goes
	Phone   string `json:"phone,omitempty"`
}

// behalf is what an applicant or an official is told of it.
type behalf struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Basis string `json:"basis,omitempty"`
}

func (a *application) behalf(basis bool) *behalf {
	if a.By == nil {
		return nil
	}
	b := &behalf{Name: a.By.Name, Kind: a.By.Kind}
	if basis {
		b.Basis = a.By.Basis
	}
	return b
}

func mandateAbout(id string) string { return "mandate:" + id }

// envPersonClaim is the claim of the sign-in by which people name each other: a
// number that somebody can tell another. Where it is left out it is the
// subject, which a provider that gives every system another one makes useless.
const envPersonClaim = "REGISTRATION_PERSON_CLAIM"

func personClaim() string { return strings.TrimSpace(os.Getenv(envPersonClaim)) }

// number is what an applicant is called in mandates, and "" when the sign-in
// did not say it. A portal of others names its people as it likes.
func (p applicant) number() string {
	if c := personClaim(); c != "" && p.client == "" {
		n, _ := p.claims[c].(string)
		return strings.TrimSpace(n)
	}
	return p.id
}

// is says whether an application's applicant is the one who is there: by the
// subject when they began it, by the number when another did for them.
func (p applicant) is(applicant string) bool {
	return applicant == p.id || applicant != "" && applicant == p.number()
}

// prints are the fingerprints that the applications of somebody are found by.
func (g *registration) prints(p applicant) [][]byte {
	out := [][]byte{g.fingerprint(p.id)}
	if n := p.number(); n != "" && n != p.id {
		out = append(out, g.fingerprint(n))
	}
	return out
}

// through is the portal whose people an applicant is one of.
func (p applicant) through() string {
	if p.client == "" {
		return ownPortal
	}
	return p.client
}

func (p applicant) name() string { name, _ := p.claims["name"].(string); return cut(name, 200) }

const mandateColumns = `SELECT id::text, client, kind, given, sealed, services, until, created_at FROM mandates `

const current = ` AND (until IS NULL OR until > now()) `

func (g *registration) mandates(ctx context.Context, db querier, where string, args ...any) ([]mandate, error) {
	rows, err := db.Query(ctx, mandateColumns+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (mandate, error) {
		var m mandate
		var sealed []byte
		if err := row.Scan(&m.ID, &m.Client, &m.Kind, &m.Given, &sealed, &m.Services, &m.Until, &m.CreatedAt); err != nil {
			return m, err
		}
		return m, g.Unseal(sealed, mandateAbout(m.ID), &m.pair)
	})
}

// held are the mandates by which an applicant may act for others now.
func (g *registration) held(ctx context.Context, db querier, p applicant) ([]mandate, error) {
	if p.number() == "" {
		return nil, nil
	}
	return g.mandates(ctx, db, `WHERE client = $1 AND holder = $2`+current+`ORDER BY created_at DESC`, p.through(), g.fingerprint(p.number()))
}

func (m mandate) covers(service string) bool {
	return m.Services == nil || slices.Contains(m.Services, service)
}

// actsFor is the mandate by which an applicant uses a service for somebody
// else, with what it says of them, and nil when they have none.
func (g *registration) actsFor(ctx context.Context, db querier, p applicant, person, service string) (*acting, map[string]any, error) {
	if p.number() == "" || person == "" {
		return nil, nil, nil
	}
	all, err := g.mandates(ctx, db, `WHERE client = $1 AND holder = $2 AND person = $3`+current+`ORDER BY created_at DESC`, p.through(), g.fingerprint(p.number()), g.fingerprint(person))
	if err != nil {
		return nil, nil, err
	}
	for _, m := range all {
		if m.covers(service) {
			by := &acting{ID: p.id, Name: p.name(), Mandate: m.ID, Kind: m.Kind, Basis: m.Basis}
			if by.Name == "" {
				by.Name = m.HolderName
			}
			by.Email, _ = p.claims["email"].(string)
			by.Phone, _ = p.claims["phone_number"].(string)
			known := map[string]any{}
			maps.Copy(known, m.Claims)
			if isEmpty(known["name"]) && m.PersonName != "" {
				known["name"] = m.PersonName
			}
			return by, known, nil
		}
	}
	return nil, nil, nil
}

// notOfThePerson is what a sign-in says that is of the sign-in, and not of who
// signed in.
var notOfThePerson = []string{"sub", "iss", "aud", "exp", "iat", "nbf", "nonce", "auth_time", "acr", "amr", "azp", "at_hash", "c_hash", "sid", "jti", ownToken}

// known is what a mandate keeps of what is said of a person.
func known(claims map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for k, v := range claims {
		if !slices.Contains(notOfThePerson, k) && !isEmpty(v) {
			out[k] = v
		}
	}
	if len(encode(out)) > 8<<10 {
		return nil, invalid("claims are at most 8 KB")
	}
	return out, nil
}

type mandateBody struct {
	pair
	Kind     string     `json:"kind"`
	Services []string   `json:"services"`
	Until    *time.Time `json:"until"`
	Client   string     `json:"client"`
}

func (g *registration) addMandate(ctx context.Context, tx pgx.Tx, by who, in mandateBody, given bool) (*mandate, error) {
	in.Holder, in.Person = strings.TrimSpace(in.Holder), strings.TrimSpace(in.Person)
	switch {
	case in.Holder == "" || in.Person == "" || len(in.Holder) > 200 || len(in.Person) > 200:
		return nil, invalid("holder is the number of who acts, and person of whom they act for")
	case strings.EqualFold(in.Holder, in.Person):
		return nil, invalid("nobody needs a mandate for themselves")
	case !slices.Contains([]string{kindParent, kindGuardian, kindOrganisation, kindRepresentative}, in.Kind):
		return nil, invalid("kind is parent, guardian, organisation or representative")
	case len(in.Basis) > 400 || len(in.HolderName) > 200 || len(in.PersonName) > 200:
		return nil, invalid("basis is at most 400 bytes, and a name 200")
	case !given && in.Basis == "":
		return nil, invalid("basis says by what right: an entry of a register, a court's decision")
	case in.Until != nil && !in.Until.After(time.Now()):
		return nil, invalid("until is over already")
	case in.Services != nil && len(in.Services) == 0:
		return nil, invalid("services says which may be used; leave it out for all")
	case len(in.Services) > 100:
		return nil, invalid("at most 100 services")
	}
	var err error
	if in.Claims, err = known(in.Claims); err != nil {
		return nil, err
	}
	for _, key := range in.Services {
		var there bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM services WHERE key = $1)`, key).Scan(&there); err != nil {
			return nil, err
		}
		if !there {
			return nil, invalid("there is no service " + cut(key, 100))
		}
	}
	m := &mandate{ID: uuid.NewString(), Kind: in.Kind, Given: given, Services: in.Services, Until: in.Until, Client: in.Client, pair: in.pair}
	if err := tx.QueryRow(ctx, `INSERT INTO mandates (id, client, holder, person, kind, given, sealed, services, until, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING created_at`,
		m.ID, m.Client, g.fingerprint(m.Holder), g.fingerprint(m.Person), m.Kind, given, g.Seal(encode(m.pair), mandateAbout(m.ID)), m.Services, m.Until, by.Actor).Scan(&m.CreatedAt); err != nil {
		return nil, err
	}
	return m, g.note(ctx, tx, by, nil, "", "mandate added", map[string]any{"mandate": m.ID, "kind": m.Kind, "given": given})
}

// What those in charge do.

func (g *registration) listMandates(r request) (any, error) {
	q := r.URL.Query()
	client := q.Get("client")
	if client == "" {
		client = ownPortal
	}
	var holder, person []byte
	if v := q.Get("holder"); v != "" {
		holder = g.fingerprint(v)
	}
	if v := q.Get("person"); v != "" {
		person = g.fingerprint(v)
	}
	all, err := g.mandates(r.Context(), g.DB(), `WHERE client = $1 AND ($2::bytea IS NULL OR holder = $2) AND ($3::bytea IS NULL OR person = $3) ORDER BY created_at DESC LIMIT 500`, client, holder, person)
	if all == nil {
		all = []mandate{}
	}
	return map[string]any{"mandates": all}, err
}

func (g *registration) createMandate(r request) (any, error) {
	var in mandateBody
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	if in.Client == "" {
		in.Client = ownPortal
	}
	var m *mandate
	err := g.InTx(r.Context(), func(tx pgx.Tx) (err error) {
		m, err = g.addMandate(r.Context(), tx, r.By, in, false)
		return err
	})
	if err != nil {
		return nil, err
	}
	return created(m), nil
}

func (g *registration) deleteMandate(r request) (any, error) {
	err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		tag, err := tx.Exec(r.Context(), `DELETE FROM mandates WHERE id = $1`, blocksdk.ID(r.Param("id")))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return missing("mandate")
		}
		return g.note(r.Context(), tx, r.By, nil, "", "mandate ended", map[string]any{"mandate": r.Param("id")})
	})
	return gone(), err
}

// What people do themselves.

// myMandates are those by which the person acts for others, and those that they
// gave or that others have for them.
func (g *registration) myMandates(r request) (any, error) {
	p, err := g.applicant(r)
	if err != nil {
		return nil, err
	}
	// Without a number nobody can name them, and they hold and give nothing.
	number := p.number()
	if number == "" {
		return map[string]any{"number": "", "held": []mandate{}, "given": []mandate{}}, nil
	}
	print := g.fingerprint(number)
	all, err := g.mandates(r.Context(), g.DB(), `WHERE client = $1 AND (holder = $2 OR person = $2)`+current+`ORDER BY created_at DESC LIMIT 500`, p.through(), print)
	if err != nil {
		return nil, err
	}
	held, given := []mandate{}, []mandate{}
	for _, m := range all {
		// What the mandate knows of the person is for their applications, not for the one who acts.
		claims := m.Claims
		m.Client, m.Claims = "", nil
		if m.Person == number {
			given = append(given, m)
			continue
		}
		// Whoever gave it knew a number. The name is what the sign-in says.
		if name := p.name(); name != "" && name != m.HolderName {
			m.HolderName = name
			whole := m.pair
			whole.Claims = claims
			if _, err := g.DB().Exec(r.Context(), `UPDATE mandates SET sealed = $2 WHERE id = $1`, m.ID, g.Seal(encode(whole), mandateAbout(m.ID))); err != nil {
				return nil, err
			}
		}
		held = append(held, m)
	}
	return map[string]any{"number": number, "held": held, "given": given}, nil
}

// giveMandate is a power of attorney.
func (g *registration) giveMandate(r request) (any, error) {
	var in struct {
		Holder   string         `json:"holder"`
		Name     string         `json:"name"`   // the person's own, from a portal of others
		Claims   map[string]any `json:"claims"` // and what that portal knows of them
		Services []string       `json:"services"`
		Until    *time.Time     `json:"until"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	p, err := g.applicant(r)
	if err != nil {
		return nil, err
	}
	number := p.number()
	if number == "" {
		return nil, problem{Status: http.StatusConflict, Code: "NO_NUMBER", Message: "the sign-in did not say the number by which people name each other: sign in again and share it"}
	}
	now := time.Now()
	if in.Until == nil {
		in.Until = new(now.AddDate(mandateYears, 0, 0))
	}
	if in.Until.After(now.AddDate(maxMandateYears, 0, 1)) {
		return nil, invalid("a power of attorney is for three years at most")
	}
	// What the person's own sign-in says of them goes with it: whoever acts for
	// them types none of that.
	name, claims := p.name(), p.claims
	if p.client != "" {
		name, claims = cut(in.Name, 200), in.Claims
	} else if in.Claims != nil {
		return nil, invalid("claims are for portals of others")
	}
	var m *mandate
	err = g.InTx(r.Context(), func(tx pgx.Tx) (err error) {
		// One at a time for a person, so that the count holds.
		if _, err = tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended('mandates:' || $1, 0))`, number); err != nil {
			return err
		}
		var n int
		if err = tx.QueryRow(r.Context(), `SELECT count(*) FROM mandates WHERE client = $1 AND person = $2 AND given`+current, p.through(), g.fingerprint(number)).Scan(&n); err != nil {
			return err
		}
		if n >= maxMandates {
			return conflict("TOO_MANY", "take one back first")
		}
		m, err = g.addMandate(r.Context(), tx, applying(r), mandateBody{pair: pair{Holder: in.Holder, Person: number, PersonName: name, Claims: claims}, Kind: kindRepresentative, Services: in.Services, Until: in.Until, Client: p.through()}, true)
		return err
	})
	if err != nil {
		return nil, err
	}
	m.Client, m.Claims = "", nil
	return created(m), nil
}

// endMandate takes a power of attorney back, or gives it up.
func (g *registration) endMandate(r request) (any, error) {
	p, err := g.applicant(r)
	if err != nil {
		return nil, err
	}
	if p.number() == "" {
		return nil, missing("mandate")
	}
	err = g.InTx(r.Context(), func(tx pgx.Tx) error {
		var given bool
		err := tx.QueryRow(r.Context(), `SELECT given FROM mandates WHERE id = $1 AND client = $2 AND (holder = $3 OR person = $3) FOR UPDATE`, blocksdk.ID(r.Param("id")), p.through(), g.fingerprint(p.number())).Scan(&given)
		if none(err) {
			return missing("mandate")
		}
		if err != nil {
			return err
		}
		if !given {
			return problem{Status: http.StatusConflict, Code: "NOT_GIVEN", Message: "this one comes from a register, and ends there"}
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM mandates WHERE id = $1`, r.Param("id")); err != nil {
			return err
		}
		return g.note(r.Context(), tx, applying(r), nil, "", "mandate ended", map[string]any{"mandate": r.Param("id")})
	})
	return gone(), err
}
