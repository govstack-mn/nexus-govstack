package main

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/jackc/pgx/v5"
)

// What an applicant does, at the block's own portal or at another one that asks
// for them. They see what is theirs; another portal sees what came through it.

// applicant is who asks, and which of their applications they get to see.
type applicant struct {
	id     string
	claims map[string]any
	client string // "" at the block's own portal
}

type claimsKey struct{}

func (g *registration) applicant(r request) (applicant, error) {
	if r.By.Person == "" {
		return applicant{}, invalid(headerPerson + " says which applicant this is for")
	}
	p := applicant{id: r.By.Person, client: r.By.Actor}
	if claims, own := r.Context().Value(claimsKey{}).(map[string]any); own {
		p.claims, p.client = claims, ""
	}
	return p, nil
}

// applying is what is kept of who did something as an applicant: which
// application it was says the rest, and that is sealed.
func applying(r request) who {
	by := r.By
	by.Person = "applicant"
	return by
}

func lang(r *http.Request) string {
	if l := r.URL.Query().Get("lang"); language.MatchString(l) {
		return l
	}
	return "mn"
}

// mine is one of the applicant's applications.
func (g *registration) mine(r request, db querier, lock string) (*application, applicant, error) {
	p, err := g.applicant(r)
	if err != nil {
		return nil, p, err
	}
	a, err := g.application(r.Context(), db, r.Param("id"), lock)
	if err != nil {
		return nil, p, err
	}
	_, trial := r.Context().Value(trialKey{}).(bool)
	if a.Trial != trial || p.client != "" && a.Client != p.client {
		return nil, p, missing("application")
	}
	if !p.is(a.Applicant) {
		// Somebody else's, for whom they may act: as long as the mandate holds.
		by, _, err := g.actsFor(r.Context(), db, p, a.Applicant, a.service.Key)
		if err != nil {
			return nil, p, err
		}
		// A mandate is among the people of one portal, and opens what was begun there.
		if by == nil || trial || a.Client != p.through() {
			return nil, p, missing("application")
		}
		// Who began it stays who began it. That this one had a hand in it is kept when it is saved.
		a.acting = true
		if !slices.Contains(a.Acted, p.id) {
			a.Acted = append(a.Acted, p.id)
		}
	} else if a.Client == ownPortal && a.open() {
		a.signedIn(p.claims)
	}
	return a, p, nil
}

type serviceCard struct {
	Key           string `json:"key"`
	Name          Text   `json:"name"`
	Description   Text   `json:"description"`
	Registrations []Text `json:"registrations"`
	Fees          bool   `json:"fees"`
	Documents     int    `json:"documents"`
}

func (g *registration) myServices(r request) (any, error) {
	rows, err := g.DB().Query(r.Context(), `SELECT DISTINCT ON (s.id) v.id FROM services s JOIN versions v ON v.service_id = s.id WHERE s.enabled AND v.version > 0 ORDER BY s.id, v.version DESC`)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	all := []serviceCard{}
	for _, id := range ids {
		s, err := g.model(r.Context(), g.DB(), id)
		if err != nil {
			return nil, err
		}
		if s.Type != "Public" {
			continue
		}
		c := serviceCard{Key: s.Key, Name: s.Name, Description: s.Description}
		documents := map[string]bool{}
		for _, x := range s.Registrations {
			c.Registrations = append(c.Registrations, x.Name)
			c.Fees = c.Fees || len(x.Fees) > 0
			for _, n := range x.Documents {
				documents[n.Document] = true
			}
		}
		c.Documents = len(documents)
		all = append(all, c)
	}
	slices.SortFunc(all, func(a, b serviceCard) int {
		return strings.Compare(a.Name.in(lang(r.Request)), b.Name.in(lang(r.Request)))
	})
	return map[string]any{"services": all}, nil
}

// form is what of a service its applicants need to know: not how it is
// processed, whom it calls or by what rules.
func (g *registration) form(ctx context.Context, s *Service) (map[string]any, error) {
	catalogs, err := g.catalogs(ctx, g.DB(), s)
	if err != nil {
		return nil, err
	}
	names, err := g.institutionNames(ctx)
	if err != nil {
		return nil, err
	}
	screens := []map[string]any{}
	for _, c := range s.Screens {
		if !c.Off {
			screens = append(screens, map[string]any{"id": c.ID, "kind": c.Kind, "name": c.Name, "elements": publicElements(c.Elements, catalogs)})
		}
	}
	registrations, fees := []map[string]any{}, map[string]any{}
	for _, x := range s.Registrations {
		registrations = append(registrations, map[string]any{"id": x.ID, "name": x.Name, "description": x.Description, "basis": x.Basis, "entity": names[x.Entity]})
		for _, f := range x.Fees {
			fees[f.ID] = map[string]any{"name": f.Name, "description": f.Description}
		}
	}
	return map[string]any{"key": s.Key, "name": s.Name, "description": s.Description, "languages": s.languages(), "screens": screens, "registrations": registrations,
		"documents": s.Documents, "fees": fees, "cash": s.takesCash()}, nil
}

type publicElement struct {
	ID       string          `json:"id"`
	Type     string          `json:"type"`
	Label    Text            `json:"label,omitempty"`
	Hint     Text            `json:"hint,omitempty"`
	Text     Text            `json:"text,omitempty"`
	Half     bool            `json:"half,omitempty"`
	Image    string          `json:"image,omitempty"`
	Required bool            `json:"required,omitempty"`
	Fixed    bool            `json:"fixed,omitempty"` // it is not for the person to fill in
	Claim    string          `json:"claim,omitempty"`
	Options  []Option        `json:"options,omitempty"`
	Within   string          `json:"within,omitempty"`
	Mask     string          `json:"mask,omitempty"`
	Acts     bool            `json:"acts,omitempty"` // something happens when it changes
	Scan     bool            `json:"scan,omitempty"`
	Elements []publicElement `json:"elements,omitempty"`
}

func publicElements(all []*Element, catalogs map[string][]Option) []publicElement {
	out := []publicElement{}
	for _, e := range all {
		p := publicElement{ID: e.ID, Type: e.Type, Label: e.Label, Hint: e.Hint, Text: e.Text, Half: e.Half, Image: e.Image, Required: e.Required, Fixed: e.Formula != "" || e.ReadOnly,
			Claim: e.Claim, Options: e.Options, Within: e.Within, Acts: e.Action != "", Scan: e.Scan}
		if e.Catalog != "" {
			p.Options = catalogs[e.Catalog]
		}
		if e.Rules != nil {
			p.Mask = e.Rules.Mask
		}
		if len(e.Elements) > 0 {
			p.Elements = publicElements(e.Elements, catalogs)
		}
		out = append(out, p)
	}
	return out
}

// fixClaims says of what comes from the sign-in that nobody fills it in.
func fixClaims(all []publicElement) {
	for i := range all {
		all[i].Fixed = all[i].Fixed || all[i].Claim != ""
		if all[i].Type == typeBlock {
			fixClaims(all[i].Elements)
		}
	}
}

func (g *registration) myService(r request) (any, error) {
	_, _, s, err := g.live(r.Context(), g.DB(), r.Param("key"))
	if err != nil {
		return nil, err
	}
	return g.form(r.Context(), s)
}

// texts are the infos of the screens that are shown, filled in.
func (in *situation) texts(st *State, all []*Element) map[string]string {
	out := map[string]string{}
	each(all, func(e *Element) {
		if e.Type == typeInfo && st.shown[e.ID] {
			out[e.ID] = filled(e.Text.in(in.lang), st.sc, nil)
		}
	})
	return out
}

func (s *Service) screenElements() []*Element {
	all := []*Element{}
	for _, c := range s.Screens {
		all = append(all, c.Elements...)
	}
	return all
}

// judged is what the form shows after a change.
func (g *registration) judged(ctx context.Context, db querier, a *application, lang string) (map[string]any, error) {
	in, st, err := g.judge(ctx, db, a, lang)
	if err != nil {
		return nil, err
	}
	// Roles' fields are the office's business.
	own := map[string]bool{}
	each(a.service.screenElements(), func(e *Element) { own[e.ID] = true })
	values, shown := map[string]any{}, []string{}
	for _, id := range st.Shown {
		if own[id] {
			shown = append(shown, id)
			if v, there := st.Values[id]; there {
				values[id] = v
			}
		}
	}
	st.Values, st.Shown = values, shown
	raw := map[string]any{}
	for name, v := range a.Values {
		if own[name] {
			raw[name] = v
		}
	}
	// What another pays in their turn is not the applicant's to pay.
	st.Fees = slices.DeleteFunc(st.Fees, func(f FeeState) bool { return f.At != "" })
	fees, currency, sum := st.due(a, "")
	return map[string]any{"state": st, "answers": raw, "texts": in.texts(st, a.service.screenElements()), "due": map[string]any{"fees": fees, "currency": currency, "amount": sum}}, nil
}

type applicationAnswer struct {
	ID        string     `json:"id"`
	Number    *string    `json:"number"`
	Service   string     `json:"service"`
	Title     Text       `json:"title"` // the service's
	Name      string     `json:"name"`  // the applicant's own for it
	State     string     `json:"state"`
	Trial     bool       `json:"trial"`
	CreatedAt time.Time  `json:"createdAt"`
	ChangedAt time.Time  `json:"changedAt"`
	SentAt    *time.Time `json:"sentAt"`
	DueAt     *time.Time `json:"dueAt"`
	EndedAt   *time.Time `json:"endedAt"`
	At        []place    `json:"at"` // who has it now
	Unread    int        `json:"unread"`
	By        *behalf    `json:"by,omitempty"`   // who filled it in for the applicant
	For       *string    `json:"for,omitempty"`  // whose it is, when it is not the reader's own
	Part      string     `json:"part,omitempty"` // which of the parties the reader is, when it takes several
	Turn      bool       `json:"turn,omitempty"` // and it is waiting for them
}

// asParty says of an application that takes several people which of them the
// reader is. What the applicant called it, and what the office wrote to them, is
// not for the others.
func (g *registration) asParty(ctx context.Context, a *application, p applicant, one *applicationAnswer) error {
	name := a.partyOf(p)
	if name == "" || len(a.service.parties()) == 0 {
		return nil
	}
	if name != partyApplicant {
		one.Name, one.Unread, one.By = "", 0, nil
	}
	one.Part = name
	return g.DB().QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tasks WHERE application_id = $1 AND state = 'open' AND party = $2)`, a.ID, name).Scan(&one.Turn)
}

// place is a role that has an application, or had it.
type place struct {
	Role     string     `json:"role"`
	Entity   Text       `json:"entity"`
	State    string     `json:"state"`
	From     time.Time  `json:"from"`
	DueAt    *time.Time `json:"dueAt"`
	ClosedAt *time.Time `json:"closedAt"`
	Note     string     `json:"note,omitempty"`
}

func (g *registration) places(ctx context.Context, a *application) ([]place, error) {
	names, err := g.institutionNames(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := g.DB().Query(ctx, `SELECT id, role, entity, state, created_at, due_at, closed_at, note FROM tasks WHERE application_id = $1 AND state <> 'cancelled' ORDER BY created_at`, a.ID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (place, error) {
		var p place
		var id, role, entity string
		var note []byte
		if err := row.Scan(&id, &role, &entity, &p.State, &p.From, &p.DueAt, &p.ClosedAt, &note); err != nil {
			return p, err
		}
		if x := a.service.role(role); x != nil {
			p.Role = a.service.title(x.Name)
		}
		p.Entity = names[entity]
		if len(note) > 0 {
			return p, g.Unseal(note, "task:"+id, &p.Note)
		}
		return p, nil
	})
}

func (g *registration) summary(ctx context.Context, a *application, applicant bool) (*applicationAnswer, []place, error) {
	out := &applicationAnswer{ID: a.ID, Number: a.Number, Service: a.service.Key, Title: a.service.Name, Name: a.Name, State: a.State, Trial: a.Trial, CreatedAt: a.CreatedAt, ChangedAt: a.ChangedAt,
		SentAt: a.SentAt, DueAt: a.DueAt, EndedAt: a.EndedAt, At: []place{}, By: a.behalf(!applicant)}
	all, err := g.places(ctx, a)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range all {
		if p.State == "open" {
			out.At = append(out.At, p)
		}
	}
	err = g.DB().QueryRow(ctx, `SELECT count(*) FROM messages WHERE application_id = $1 AND from_applicant <> $2 AND read_at IS NULL`, a.ID, applicant).Scan(&out.Unread)
	return out, all, err
}

func (g *registration) myApplications(r request) (any, error) {
	p, err := g.applicant(r)
	if err != nil {
		return nil, err
	}
	// Their own, and those of whom they may act for.
	held, err := g.held(r.Context(), g.DB(), p)
	if err != nil {
		return nil, err
	}
	whose := g.prints(p)
	for _, m := range held {
		whose = append(whose, g.fingerprint(m.Person))
	}
	found, err := g.applications(r.Context(), g.DB(), `WHERE (a.applicant = ANY ($1) OR a.representatives && $1) AND NOT a.trial AND ($2 = '' OR a.client = $2) AND ($3 = '' OR a.state = $3) ORDER BY a.created_at DESC LIMIT 500`,
		whose, p.client, r.URL.Query().Get("state"))
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	found = slices.DeleteFunc(found, func(a *application) bool {
		return a.partyOf(p) == "" && !slices.ContainsFunc(held, func(m mandate) bool {
			names[m.Person] = m.PersonName
			return m.Person == a.Applicant && m.covers(a.service.Key) && a.Client == p.through()
		})
	})
	all := []*applicationAnswer{}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	for _, a := range found {
		// What is looked for is encrypted, so it is found here.
		text := strings.ToLower(strings.Join([]string{a.Name, a.service.Name.in(lang(r.Request)), day(a.SentAt), day(a.DueAt)}, "\n"))
		if a.Number != nil {
			text += "\n" + *a.Number
		}
		if !strings.Contains(text, q) {
			continue
		}
		one, _, err := g.summary(r.Context(), a, true)
		if err != nil {
			return nil, err
		}
		if err := g.asParty(r.Context(), a, p, one); err != nil {
			return nil, err
		}
		if a.partyOf(p) == "" {
			one.For = new(names[a.Applicant])
		}
		all = append(all, one)
	}
	return map[string]any{"applications": all}, nil
}

func day(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.In(zone).Format(dateLayout)
}

func (g *registration) beginMine(r request) (any, error) {
	var in struct {
		Service string         `json:"service"`
		Name    string         `json:"name"`
		Claims  map[string]any `json:"claims"` // what the calling portal knows of the person
		For     string         `json:"for"`    // whom the person applies for, when not for themselves
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	p, err := g.applicant(r)
	if err != nil {
		return nil, err
	}
	if p.client != "" {
		p.claims = in.Claims
	} else if in.Claims != nil {
		return nil, invalid("claims are for portals of others")
	}
	service, version, _, err := g.live(r.Context(), g.DB(), in.Service)
	if err != nil {
		return nil, err
	}
	f := file{Applicant: p.id, Claims: p.claims, Name: cut(in.Name, 200)}
	if in.For != "" && !p.is(in.For) {
		// What the sign-in says is of who acts. Of the other, it is what the mandate knows.
		f.Applicant = in.For
		if f.By, f.Claims, err = g.actsFor(r.Context(), g.DB(), p, in.For, in.Service); err != nil {
			return nil, err
		}
		if f.By == nil {
			return nil, problem{Status: http.StatusForbidden, Code: "NO_MANDATE", Message: "there is no mandate to apply for them"}
		}
	}
	var a *application
	if err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		a, err = g.begin(r.Context(), tx, applying(r), service, version, false, f)
		return err
	}); err != nil {
		return nil, err
	}
	out, err := g.whole(r, a)
	return created(out), err
}

// whole is everything that an applicant sees of an application.
func (g *registration) whole(r request, a *application) (map[string]any, error) {
	ctx := r.Context()
	form, err := g.form(ctx, a.service)
	if err != nil {
		return nil, err
	}
	if a.Client == ownPortal || a.represented() {
		for _, c := range form["screens"].([]map[string]any) {
			fixClaims(c["elements"].([]publicElement))
		}
	}
	out, err := g.judged(ctx, g.DB(), a, lang(r.Request))
	if err != nil {
		return nil, err
	}
	summary, history, err := g.summary(ctx, a, true)
	if err != nil {
		return nil, err
	}
	if len(a.service.parties()) > 0 && !a.acting {
		summary.Part = partyApplicant
	}
	documents, err := g.documents(ctx, g.DB(), `WHERE application_id = $1 AND (NOT given OR NOT result OR handed_at IS NOT NULL) ORDER BY created_at`, a.ID)
	if err != nil {
		return nil, err
	}
	paid, err := g.payments(ctx, g.DB(), a.ID)
	if err != nil {
		return nil, err
	}
	written, err := g.messages(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	may, err := g.mayWrite(ctx, a, true)
	if err != nil {
		return nil, err
	}
	marks := a.Marks
	if marks == nil {
		marks = []Mark{}
	}
	// Of the roles' own fields, which another back office may correct, nothing.
	changed := maps.Clone(a.changes())
	for _, o := range a.service.Roles {
		each(o.Elements, func(e *Element) { delete(changed, e.ID) })
	}
	// Whoever was refused, or lost a certificate, is told where to complain.
	if set, err := g.settings(ctx, g.DB()); err != nil {
		return nil, err
	} else if set.Complaint != "" && set.Complaint != a.service.Key && !a.Trial &&
		(a.State == stateRejected || slices.ContainsFunc(documents, func(d *document) bool { return d.RevokedAt != nil })) {
		if _, _, _, err := g.live(ctx, g.DB(), set.Complaint); err == nil {
			out["complain"] = set.Complaint
		}
	}
	out["application"], out["history"], out["form"], out["documents"], out["payments"], out["messages"], out["mayWrite"], out["marks"], out["open"], out["changed"] =
		summary, history, form, documents, paid, written, may, marks, a.open(), changed
	return out, nil
}

// changes are the answers that an operator corrected, with what was there.
func (a *application) changes() map[string]change {
	if a.Changed == nil {
		return map[string]change{}
	}
	return a.Changed
}

func (g *registration) readMine(r request) (any, error) {
	a, _, err := g.mine(r, g.DB(), "")
	if err != nil {
		return nil, err
	}
	return g.whole(r, a)
}

// changing does something with one of the applicant's applications that is
// still open, and saves it.
func (g *registration) changing(r request, do func(tx pgx.Tx, a *application) error) (*application, error) {
	var a *application
	err := g.InTx(r.Context(), func(tx pgx.Tx) (err error) {
		if a, _, err = g.mine(r, tx, forUpdate); err != nil {
			return err
		}
		if !a.open() {
			return conflict("SENT", "it was sent already, and cannot be changed now")
		}
		if err := do(tx, a); err != nil {
			return err
		}
		return g.save(r.Context(), tx, a)
	})
	return a, err
}

type answers struct {
	Values map[string]any `json:"values"`
	Chosen *[]string      `json:"chosen"`
	Name   *string        `json:"name"`
}

func (in answers) put(a *application) error {
	values, chosen := maps.Clone(a.Values), a.Chosen
	if err := a.fillIn(in.Values, true); err != nil {
		return err
	}
	// What was marked as wrong and is corrected is not marked any more.
	a.Marks = slices.DeleteFunc(a.Marks, func(m Mark) bool { _, now := in.Values[m.Field]; return now })
	if in.Name != nil {
		a.Name = cut(strings.TrimSpace(*in.Name), 200)
	}
	if in.Chosen != nil {
		if err := a.choose(*in.Chosen); err != nil {
			return err
		}
	}
	// What another system answered was not about these values.
	for _, name := range a.stale(values, chosen) {
		delete(a.Values, name)
	}
	return nil
}

func (g *registration) changeMine(r request) (any, error) {
	var in answers
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	a, err := g.changing(r, func(_ pgx.Tx, a *application) error { return in.put(a) })
	if err != nil {
		return nil, err
	}
	return g.judged(r.Context(), g.DB(), a, lang(r.Request))
}

func (g *registration) deleteMine(r request) (any, error) {
	return gone(), g.InTx(r.Context(), func(tx pgx.Tx) error {
		a, _, err := g.mine(r, tx, forUpdate)
		if err != nil {
			return err
		}
		if a.State != stateDraft {
			return conflict("SENT", "only a draft can be deleted")
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM applications WHERE id = $1`, a.ID); err != nil {
			return err
		}
		return g.note(r.Context(), tx, applying(r), &a.ID, a.service.Key, "deleted", nil)
	})
}

// trigger is the element of some that sets off an action.
func trigger(all []*Element, id string) *Element {
	var found *Element
	each(all, func(e *Element) {
		if e.ID == id && e.Action != "" {
			found = e
		}
	})
	return found
}

// actMine is a button that was pressed, or a field that changed.
func (g *registration) actMine(r request) (any, error) {
	var in answers
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	a, err := g.changing(r, func(_ pgx.Tx, a *application) error { return in.put(a) })
	if err != nil {
		return nil, err
	}
	situation, st, err := g.judge(r.Context(), g.DB(), a, lang(r.Request))
	if err != nil {
		return nil, err
	}
	e := trigger(a.service.screenElements(), r.Param("element"))
	if e == nil || !st.shown[e.ID] {
		return nil, missing("button")
	}
	d, err := g.perform(r.Context(), situation, a, a.service.action(e.Action), a.ID+"-"+strconv.FormatInt(a.ChangedAt.UnixNano(), 36)+"-"+e.ID)
	if err != nil {
		return nil, err
	}
	values, chosen := a.Values, a.Chosen
	if a, err = g.changing(r, func(tx pgx.Tx, a *application) error {
		// It may have been changed while the other system was asked.
		for _, name := range a.stale(values, chosen) {
			delete(d.saves, name)
		}
		return g.keepDone(r.Context(), tx, a, d, false, applying(r))
	}); err != nil {
		return nil, err
	}
	out, err := g.judged(r.Context(), g.DB(), a, lang(r.Request))
	if err == nil {
		out["did"] = d
	}
	return out, err
}

func (g *registration) sendMine(r request) (any, error) {
	var in struct {
		Confirmed bool `json:"confirmed"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	if !in.Confirmed {
		return nil, invalid("confirmed is true when the applicant wants to apply")
	}
	if err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		a, _, err := g.mine(r, tx, forUpdate)
		if err != nil {
			return err
		}
		return g.sendChecked(r.Context(), tx, a, lang(r.Request), applying(r))
	}); err != nil {
		return nil, err
	}
	return g.readMine(r)
}

// sendChecked sends an application when nothing is missing in it.
func (g *registration) sendChecked(ctx context.Context, tx pgx.Tx, a *application, lang string, by who) error {
	if !a.open() {
		return conflict("SENT", "it was sent already")
	}
	_, st, err := g.judge(ctx, tx, a, lang)
	if err != nil {
		return err
	}
	if !st.Ready {
		return problem{Status: http.StatusUnprocessableEntity, Code: "INCOMPLETE", Message: say(lang, "INCOMPLETE", ""), Details: st.Faults}
	}
	return g.send(ctx, tx, a, by)
}

func (g *registration) addMine(r request) (any, error) {
	var f incoming
	if err := r.Read(&f); err != nil {
		return nil, err
	}
	var id string
	a, err := g.changing(r, func(tx pgx.Tx, a *application) (err error) {
		if a.service.document(f.Document) != nil && !a.service.asksFor(f.Document) {
			return invalid(f.Document + " is not for the applicant to give")
		}
		id, err = g.add(r.Context(), tx, a, f, false, applying(r))
		return err
	})
	if err != nil {
		return nil, err
	}
	out, err := g.judged(r.Context(), g.DB(), a, lang(r.Request))
	if err == nil {
		out["id"] = id
	}
	return created(out), err
}

func (g *registration) removeMine(r request) (any, error) {
	a, err := g.changing(r, func(tx pgx.Tx, a *application) error {
		tag, err := tx.Exec(r.Context(), `DELETE FROM documents WHERE id = $1 AND application_id = $2 AND NOT given`, blocksdk.ID(r.Param("document")), a.ID)
		if err == nil && tag.RowsAffected() == 0 {
			err = missing("document")
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return g.judged(r.Context(), g.DB(), a, lang(r.Request))
}

func (g *registration) downloadMine(r request) (any, error) {
	a, _, err := g.mine(r, g.DB(), "")
	if err != nil {
		return nil, err
	}
	all, err := g.documents(r.Context(), g.DB(), `WHERE id = $1 AND application_id = $2 AND (NOT result OR handed_at IS NOT NULL)`, blocksdk.ID(r.Param("document")), a.ID)
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, missing("document")
	}
	return g.contents(r.Context(), g.DB(), all[0])
}

// myDocuments are all that the applicant has here, of every application.
func (g *registration) myDocuments(r request) (any, error) {
	p, err := g.applicant(r)
	if err != nil {
		return nil, err
	}
	found, err := g.applications(r.Context(), g.DB(), `WHERE (a.applicant = ANY ($1) OR a.representatives && $1) AND ($2 = '' OR a.client = $2) AND NOT a.trial ORDER BY a.created_at DESC LIMIT 500`, g.prints(p), p.client)
	if err != nil {
		return nil, err
	}
	type one struct {
		*document
		Application string  `json:"application"`
		Of          *string `json:"applicationNumber"`
		Part        string  `json:"part,omitempty"` // it is of another's application
		Title       Text    `json:"title"`
	}
	found = slices.DeleteFunc(found, func(a *application) bool { return a.partyOf(p) == "" })
	all := []one{}
	ids := make([]string, len(found))
	for i, a := range found {
		ids[i] = a.ID
	}
	documents, err := g.documents(r.Context(), g.DB(), `WHERE application_id = ANY($1) AND (NOT result OR handed_at IS NOT NULL) ORDER BY result DESC, created_at`, ids)
	if err != nil {
		return nil, err
	}
	of := map[string][]*document{}
	for _, d := range documents {
		if d.application != nil {
			of[*d.application] = append(of[*d.application], d)
		}
	}
	for _, a := range found {
		name, part := a.partyOf(p), ""
		if name != partyApplicant {
			part = name
		}
		for _, d := range of[a.ID] {
			if part != "" && (!d.Given || !a.service.isFor(d, name)) {
				continue
			}
			title := Text{"": d.Name}
			if kind := a.service.document(d.Document); kind != nil {
				title = kind.Name
			}
			all = append(all, one{d, a.ID, a.Number, part, title})
		}
	}
	return map[string]any{"documents": all}, nil
}

func (g *registration) payMine(r request) (any, error) {
	var in struct {
		ReturnURL string `json:"returnUrl"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	a, p, err := g.mine(r, g.DB(), "")
	if err != nil {
		return nil, err
	}
	if p.client == "" {
		in.ReturnURL = g.address() + "/portal#/application/" + a.ID
	}
	paid, err := g.pay(r.Context(), a, "", in.ReturnURL, applying(r))
	return created(paid), err
}

// checkMine asks the payment system now, when the applicant comes back from it.
func (g *registration) checkMine(r request) (any, error) {
	a, _, err := g.mine(r, g.DB(), "")
	if err != nil {
		return nil, err
	}
	if err := g.askPayments(r.Context(), a); err != nil {
		return nil, err
	}
	return g.readMine(r)
}

// askPayments asks now about what of an application is waiting to be paid.
func (g *registration) askPayments(ctx context.Context, a *application) error {
	all, err := g.payments(ctx, g.DB(), a.ID)
	if err != nil {
		return err
	}
	for _, p := range all {
		if p.State == "waiting" && p.Reference != "" {
			if err := g.checkPayment(ctx, p.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

type written struct {
	Text string `json:"text"`
}

func (g *registration) writeMine(r request) (any, error) {
	var in written
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	a, p, err := g.mine(r, g.DB(), "")
	if err != nil {
		return nil, err
	}
	may, err := g.mayWrite(r.Context(), a, true)
	if err != nil {
		return nil, err
	}
	if !may {
		return nil, conflict("NO_MESSAGES", "this service takes no messages from applicants")
	}
	name := p.name()
	if err := g.InTx(r.Context(), func(tx pgx.Tx) error { return g.write(r.Context(), tx, a, true, name, in.Text, applying(r)) }); err != nil {
		return nil, err
	}
	all, err := g.messages(r.Context(), a.ID)
	return created(map[string]any{"messages": all}), err
}

func (g *registration) readMyMessages(r request) (any, error) {
	a, _, err := g.mine(r, g.DB(), "")
	if err != nil {
		return nil, err
	}
	return gone(), g.readBy(r.Context(), a.ID, true)
}
