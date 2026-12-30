package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// An application can take more than one person: whoever sells and whoever buys.
// The applicant sends it, and invites the other by a link. Each has turns of
// their own at the portal: a role of the kind party. In a turn they read, fill
// in, pay and sign what the service says, and agree or refuse. What the others
// wrote they see only where the service's own texts say it.

const (
	kindParty = "party"
	// partyApplicant is the applicant's own name among the parties.
	partyApplicant = "applicant"
	maxHours       = 90 * 24
)

// party is whoever joined by an invitation.
type party struct {
	ID     string         `json:"id"`
	Claims map[string]any `json:"claims,omitempty"`
	At     time.Time      `json:"at"`
}

func (o *party) is(p applicant) bool { return o != nil && p.is(o.ID) }

// partyFacts are what formulas know of those who joined.
func (a *application) partyFacts() map[string]any {
	out := map[string]any{}
	for name, o := range a.Parties {
		one := maps.Clone(o.Claims)
		if one == nil {
			one = map[string]any{}
		}
		one["id"] = o.ID
		out[name] = one
	}
	return out
}

// partyOf is which of the parties somebody is, "" when none.
func (a *application) partyOf(p applicant) string {
	if p.is(a.Applicant) {
		return partyApplicant
	}
	for name, o := range a.Parties {
		if o.is(p) {
			return name
		}
	}
	return ""
}

// turn is when a party gets the application: they are told, or have to be
// invited first.
func (m *mover) turn(ctx context.Context, r *Role) error {
	a := m.a
	if r.Party == partyApplicant {
		return m.g.notice(ctx, m.tx, a, "turn")
	}
	if o := a.Parties[r.Party]; o != nil {
		return m.g.noticeParty(ctx, m.tx, a, o, "turn")
	}
	if a.Trial || a.Invites[r.Party] != "" {
		return nil
	}
	if a.Invites == nil {
		a.Invites = map[string]string{}
	}
	code := secret()
	a.Invites[r.Party] = code
	_, err := m.tx.Exec(ctx, `INSERT INTO invitations (code, application_id, party) VALUES ($1, $2, $3)`, hashed(code), a.ID, r.Party)
	return err
}

// noticeParty tells one who joined, by what their sign-in says.
func (g *registration) noticeParty(ctx context.Context, tx pgx.Tx, a *application, o *party, about string) error {
	set, err := g.settings(ctx, tx)
	if err != nil || set.Notify == nil || a.Trial {
		return err
	}
	claim := "email"
	if set.Notify.Channel == "sms" {
		claim = "phone_number"
	}
	to, _ := o.Claims[claim].(string)
	return g.tell(ctx, tx, a, to, about)
}

// ---- Joining ----

// invited finds what an invitation is for. Whoever has the link may join, until
// one did: from then on it is theirs alone.
func (g *registration) invited(r request, db querier, lock string) (*application, applicant, string, error) {
	p, err := g.applicant(r)
	if err != nil {
		return nil, p, "", err
	}
	var id, name string
	err = db.QueryRow(r.Context(), `SELECT application_id, party FROM invitations WHERE code = $1`, hashed(r.Param("code"))).Scan(&id, &name)
	if none(err) {
		return nil, p, "", missing("invitation")
	}
	if err != nil {
		return nil, p, "", err
	}
	a, err := g.application(r.Context(), db, id, lock)
	if err != nil {
		return nil, p, "", err
	}
	if o := a.Parties[name]; o != nil && !o.is(p) {
		return nil, p, "", missing("invitation")
	}
	return a, p, name, nil
}

func (g *registration) readInvitation(r request) (any, error) {
	a, p, name, err := g.invited(r, g.DB(), "")
	if err != nil {
		return nil, err
	}
	return map[string]any{"title": a.service.Name, "from": a.who(), "joined": a.Parties[name] != nil, "own": a.touchedBy(p), "over": a.ended(), "application": a.ID}, nil
}

// touchedBy is whether somebody is the applicant, or acted for them.
func (a *application) touchedBy(p applicant) bool {
	return p.is(a.Applicant) || slices.Contains(a.Acted, p.id) || a.By != nil && a.By.ID == p.id
}

func (g *registration) join(r request) (any, error) {
	out := map[string]any{}
	err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		a, p, name, err := g.invited(r, tx, forUpdate)
		if err != nil {
			return err
		}
		out["application"] = a.ID
		switch {
		case a.Parties[name] != nil:
			return nil
		case a.ended():
			return conflict("OVER", "it is over")
		case a.touchedBy(p) || a.partyOf(p) != "":
			return conflict("OWN", "nobody is two of the parties")
		case p.number() == "":
			return conflict("NO_NUMBER", "the sign-in did not say the number by which people name each other: sign in again and share it")
		}
		claims, err := known(p.claims)
		if err != nil {
			return err
		}
		if a.Parties == nil {
			a.Parties = map[string]*party{}
		}
		a.Parties[name] = &party{ID: p.id, Claims: claims, At: time.Now()}
		if err := g.note(r.Context(), tx, acts(name), &a.ID, a.service.Key, "joined", map[string]any{"party": name}); err != nil {
			return err
		}
		return g.save(r.Context(), tx, a)
	})
	return out, err
}

// acts is what the log says of a party: which one, and nobody's number.
func acts(party string) who { return who{Actor: ownPortal, Person: party} }

// invitations are the links that the applicant has to pass on.
func (a *application) invitations(address string, open []task) []map[string]any {
	out := []map[string]any{}
	for _, t := range open {
		code := a.Invites[t.Party]
		if code == "" || a.Parties[t.Party] != nil {
			continue
		}
		link := address + "/portal#/invitation/" + code
		out = append(out, map[string]any{"name": a.service.role(t.Role).Name, "link": link, "until": t.DueAt, "qr": squares(link)})
	}
	return out
}

// squares is a QR code as rows of 0 and 1, for a page to draw.
func squares(text string) []string {
	code, err := qrcode.NewQRCodeWriter().Encode(text, gozxing.BarcodeFormat_QR_CODE, 0, 0, map[gozxing.EncodeHintType]any{gozxing.EncodeHintType_MARGIN: 0})
	if err != nil {
		return nil
	}
	rows := make([]string, code.GetHeight())
	for y := range rows {
		row := make([]byte, code.GetWidth())
		for x := range row {
			row[x] = '0'
			if code.Get(x, y) {
				row[x] = '1'
			}
		}
		rows[y] = string(row)
	}
	return rows
}

// ---- A turn ----

// part is an application as one of its parties has it. task is nil when it is
// not their turn.
type part struct {
	a    *application
	p    applicant
	name string
	open []task // of all parties
	task *task
	role *Role
}

func (g *registration) part(r request, db querier, lock string) (*part, error) {
	p, err := g.applicant(r)
	if err != nil {
		return nil, err
	}
	a, err := g.application(r.Context(), db, r.Param("id"), lock)
	if err != nil {
		return nil, err
	}
	x := &part{a: a, p: p, name: a.partyOf(p)}
	if x.name == "" || a.Trial || a.Client != ownPortal {
		return nil, missing("application")
	}
	if x.open, err = g.readTasks(r, db, `WHERE t.application_id = $1 AND t.state = 'open' AND t.party <> '' ORDER BY t.created_at`, a.ID); err != nil {
		return nil, err
	}
	for i, t := range x.open {
		if t.Party == x.name && x.task == nil {
			x.task, x.role = &x.open[i], a.service.role(t.Role)
		}
	}
	return x, nil
}

type signing struct {
	State string `json:"state"`
	Code  string `json:"code,omitempty"`
	Why   string `json:"why,omitempty"`
}

func (s *signing) going() bool { return s != nil && (s.State == "asking" || s.State == "waiting") }

func signingOf(ctx context.Context, db querier, task string) (*signing, error) {
	var s signing
	err := db.QueryRow(ctx, `SELECT state, code, why FROM signings WHERE task_id = $1 ORDER BY created_at DESC LIMIT 1`, task).Scan(&s.State, &s.Code, &s.Why)
	if none(err) {
		return nil, nil
	}
	return &s, err
}

// papersOf are the files that a party has: what the parties sign, and the
// results that are for them too.
func (g *registration) papersOf(ctx context.Context, a *application, name string) ([]*document, error) {
	all, err := g.documents(ctx, g.DB(), `WHERE application_id = $1 AND given AND (NOT result OR handed_at IS NOT NULL) ORDER BY created_at`, a.ID)
	return slices.DeleteFunc(all, func(d *document) bool { return !a.service.isFor(d, name) }), err
}

func (s *Service) isFor(d *document, party string) bool {
	if !d.Result {
		return d.Signed && slices.ContainsFunc(s.Roles, func(r *Role) bool { return r.Party == party && r.Sign == d.Document })
	}
	return party == partyApplicant || slices.ContainsFunc(s.Registrations, func(x *Registration) bool {
		return slices.ContainsFunc(x.Results, func(res *Result) bool { return res.Document == d.Document && slices.Contains(res.Parties, party) })
	})
}

func (g *registration) readPart(r request) (any, error) {
	x, err := g.part(r, g.DB(), "")
	if err != nil {
		return nil, err
	}
	return g.showPart(r, x)
}

func (g *registration) showPart(r request, x *part) (any, error) {
	ctx, a, s := r.Context(), x.a, x.a.service
	documents, err := g.papersOf(ctx, a, x.name)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"application": map[string]any{"id": a.ID, "number": a.Number, "title": s.Name, "state": a.State, "sentAt": a.SentAt, "endedAt": a.EndedAt},
		"party": x.name, "documents": documents, "names": s.Documents, "mayRefuse": x.refusable() != nil, "turn": nil}
	if x.name == partyApplicant {
		out["invitations"] = a.invitations(g.address(), x.open)
	}
	if x.task == nil {
		return out, nil
	}
	in, st, err := g.judge(ctx, g.DB(), a, lang(r.Request))
	if err != nil {
		return nil, err
	}
	catalogs, err := g.catalogs(ctx, g.DB(), s)
	if err != nil {
		return nil, err
	}
	signed, err := signingOf(ctx, g.DB(), x.task.ID)
	if err != nil {
		return nil, err
	}
	faults := in.wrong(st, x.role.ID, x.role.Elements)
	if faults == nil {
		faults = []FieldFault{}
	}
	values, shown := map[string]any{}, []string{}
	each(x.role.Elements, func(e *Element) {
		if st.shown[e.ID] {
			shown = append(shown, e.ID)
			if v, there := st.Values[e.ID]; there {
				values[e.ID] = v
			}
		}
	})
	fees, currency, sum := st.due(a, x.role.ID)
	names := map[string]Text{}
	for _, reg := range s.Registrations {
		for _, f := range reg.Fees {
			names[f.ID] = f.Name
		}
	}
	out["turn"] = map[string]any{"name": x.role.Name, "until": x.task.DueAt, "elements": publicElements(x.role.Elements, catalogs), "answers": values,
		"state": map[string]any{"values": values, "shown": shown, "faults": faults}, "texts": in.texts(st, x.role.Elements),
		"due": map[string]any{"fees": fees, "currency": currency, "amount": sum}, "feeNames": names, "sign": x.role.Sign != "", "signing": signed}
	return out, nil
}

// inTurn does something in a party's turn, and shows it as it is then. Nothing
// is changed under a paper that somebody is signing.
func (g *registration) inTurn(r request, do func(tx pgx.Tx, x *part) error) (any, error) {
	if err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		x, err := g.part(r, tx, forUpdate)
		if err != nil {
			return err
		}
		if x.task == nil {
			return conflict("NOT_YOUR_TURN", "it is not with you now")
		}
		s, err := signingOf(r.Context(), tx, x.task.ID)
		if err != nil {
			return err
		}
		if s.going() {
			return conflict("SIGNING", "it is being signed on the phone")
		}
		return do(tx, x)
	}); err != nil {
		return nil, err
	}
	return g.readPart(r)
}

func (x *part) put(values map[string]any) error {
	return (&desk{a: x.a, role: x.role}).putValues(values, "")
}

func (g *registration) changePart(r request) (any, error) {
	var in struct {
		Values map[string]any `json:"values"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	return g.inTurn(r, func(tx pgx.Tx, x *part) error {
		if err := x.put(in.Values); err != nil {
			return err
		}
		return g.save(r.Context(), tx, x.a)
	})
}

// agree is when a party approves. Where the turn has something to sign, the
// phone is asked, and the approval is when it was signed.
func (g *registration) agree(r request) (any, error) {
	var in struct {
		Confirmed bool `json:"confirmed"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	if !in.Confirmed {
		return nil, invalid("confirmed is true when the person agrees")
	}
	ctx := r.Context()
	return g.inTurn(r, func(tx pgx.Tx, x *part) error {
		judged, st, err := g.judge(ctx, tx, x.a, lang(r.Request))
		if err != nil {
			return err
		}
		faults := judged.wrong(st, x.role.ID, x.role.Elements)
		for _, f := range st.Fees {
			if f.At == x.role.ID && !f.Paid {
				name := byID(x.a.service.registration(f.Registration).Fees, f.ID, func(f *Fee) string { return f.ID }).Name.in(judged.lang)
				code := "UNPAID"
				if f.Amount == nil {
					code = "FEE"
				}
				faults = append(faults, FieldFault{x.role.ID, f.ID, code, say(judged.lang, code, name)})
			}
		}
		if len(faults) > 0 {
			return problem{Status: http.StatusUnprocessableEntity, Code: "INCOMPLETE", Message: say(judged.lang, "INCOMPLETE", ""), Details: faults}
		}
		if x.role.Sign == "" {
			return g.endTurn(ctx, tx, x.a, x.task, x.role, approved, "", acts(x.name))
		}
		set, err := g.settings(ctx, tx)
		if err != nil {
			return err
		}
		if set.Signature == nil {
			return conflict("NO_SIGNATURE", "nobody has set up the signatures yet")
		}
		if _, err := tx.Exec(ctx, `INSERT INTO signings (task_id) VALUES ($1)`, x.task.ID); err != nil {
			return err
		}
		return g.note(ctx, tx, acts(x.name), &x.a.ID, x.a.service.Key, "asked to sign", map[string]any{"task": x.task.ID, "document": x.role.Sign})
	})
}

// refusable is the turn that ends when a party wants no more of it: their own,
// or else the one that the others are at. nil when no turn is open: then the
// office has it, and nobody can stop it from here.
func (x *part) refusable() *task {
	may := func(t task) bool { return x.a.service.role(t.Role).Rejected != nil }
	if x.task != nil && may(*x.task) {
		return x.task
	}
	if i := slices.IndexFunc(x.open, may); i >= 0 {
		return &x.open[i]
	}
	return nil
}

// refuse is a party that does not agree, or takes back that they did. Any of
// them can, for as long as one of them still has it.
func (g *registration) refuse(r request) (any, error) {
	var in struct {
		Note string `json:"note"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	if in.Note = strings.TrimSpace(in.Note); len(in.Note) > 2000 {
		return nil, invalid("the note is too long")
	}
	if err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		x, err := g.part(r, tx, forUpdate)
		if err != nil {
			return err
		}
		t := x.refusable()
		if t == nil {
			return conflict("OVER", "it cannot be stopped any more")
		}
		return g.endTurn(r.Context(), tx, x.a, t, x.a.service.role(t.Role), rejected, in.Note, acts(x.name))
	}); err != nil {
		return nil, err
	}
	return g.readPart(r)
}

// endTurn closes a turn, and the application goes on. Its row is held.
func (g *registration) endTurn(ctx context.Context, tx pgx.Tx, a *application, t *task, role *Role, decision, note string, by who) error {
	tag, err := tx.Exec(ctx, `UPDATE tasks SET state = $2, closed_at = now(), note = $3 WHERE id = $1 AND state = 'open'`, t.ID, decision, g.Seal(encode(note), "task:"+t.ID))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return conflict("OVER", "it was decided already")
	}
	if _, err := tx.Exec(ctx, `UPDATE signings SET state = 'refused', next_at = NULL WHERE task_id = $1 AND state IN ('asking', 'waiting')`, t.ID); err != nil {
		return err
	}
	if err := g.note(ctx, tx, by, &a.ID, a.service.Key, "role "+decision, map[string]any{"task": t.ID, "role": t.Role}); err != nil {
		return err
	}
	return g.decided(ctx, tx, a, role, decision, by)
}

// lateTurns ends those that nobody took in time. One that is being signed is
// left until that is over.
func (g *registration) lateTurns(ctx context.Context) error {
	rows, err := g.DB().Query(ctx, `SELECT t.id, t.application_id FROM tasks t WHERE t.state = 'open' AND t.party <> '' AND NOT t.trial AND t.due_at <= now()
		AND NOT EXISTS (SELECT 1 FROM signings s WHERE s.task_id = t.id AND s.state IN ('asking', 'waiting')) ORDER BY t.due_at LIMIT 50`)
	if err != nil {
		return err
	}
	type late struct{ Task, Application string }
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[late])
	if err != nil {
		return err
	}
	for _, one := range all {
		if err := g.InTx(ctx, func(tx pgx.Tx) error {
			a, err := g.application(ctx, tx, one.Application, forUpdate)
			if err != nil {
				return err
			}
			var t task
			var signs bool
			err = tx.QueryRow(ctx, `SELECT t.id, t.role, EXISTS (SELECT 1 FROM signings s WHERE s.task_id = t.id AND s.state IN ('asking', 'waiting')) FROM tasks t WHERE t.id = $1 AND t.state = 'open'`, one.Task).Scan(&t.ID, &t.Role, &signs)
			if none(err) || signs {
				return nil
			}
			if err != nil {
				return err
			}
			return g.endTurn(ctx, tx, a, &t, a.service.role(t.Role), rejected, say(a.service.languages()[0], "LATE", ""), itself)
		}); err != nil {
			return err
		}
	}
	return nil
}

func (g *registration) payPart(r request) (any, error) {
	x, err := g.part(r, g.DB(), "")
	if err != nil {
		return nil, err
	}
	if x.task == nil {
		return nil, conflict("NOT_YOUR_TURN", "it is not with you now")
	}
	paid, err := g.pay(r.Context(), x.a, x.role.ID, g.address()+"/portal#/part/"+x.a.ID, acts(x.name))
	return created(paid), err
}

func (g *registration) checkPart(r request) (any, error) {
	x, err := g.part(r, g.DB(), "")
	if err != nil {
		return nil, err
	}
	if err := g.askPayments(r.Context(), x.a); err != nil {
		return nil, err
	}
	return g.readPart(r)
}

// ---- What is signed ----

// toSign is the paper of a turn: the one that others have signed already, or
// what the template says now.
func (g *registration) toSign(ctx context.Context, db querier, a *application, role *Role) ([]byte, error) {
	all, err := g.documents(ctx, db, `WHERE application_id = $1 AND document = $2 AND given AND NOT result ORDER BY created_at DESC`, a.ID, role.Sign)
	if err != nil {
		return nil, err
	}
	anew, err := g.signedBefore(ctx, db, a, role)
	if err != nil {
		return nil, err
	}
	for _, d := range all {
		if d.Signed && !anew {
			return g.body(ctx, db, d)
		}
	}
	_, st, err := g.judge(ctx, db, a, a.service.languages()[0])
	if err != nil {
		return nil, err
	}
	return g.paper(ctx, db, a.service, a.service.template(role.Template), st.sc, a.service.languages()[0])
}

// readPaper is for whoever reads before signing.
func (g *registration) readPaper(r request) (any, error) {
	x, err := g.part(r, g.DB(), "")
	if err != nil {
		return nil, err
	}
	if x.task == nil || x.role.Sign == "" {
		return nil, missing("paper")
	}
	body, err := g.toSign(r.Context(), g.DB(), x.a, x.role)
	if err != nil {
		return nil, err
	}
	return blockapi.File("application/pdf", x.a.service.title(x.a.service.document(x.role.Sign).Name)+".pdf", body), nil
}

func (g *registration) downloadPart(r request) (any, error) {
	x, err := g.part(r, g.DB(), "")
	if err != nil {
		return nil, err
	}
	all, err := g.papersOf(r.Context(), x.a, x.name)
	if err != nil {
		return nil, err
	}
	for _, d := range all {
		if d.ID == r.Param("document") {
			return g.contents(r.Context(), g.DB(), d)
		}
	}
	return nil, missing("document")
}

const (
	signingTries = 5
	signingPace  = 2 * time.Second
)

// signings sees to the papers that are being signed, one after another.
func (g *registration) signings(ctx context.Context) error {
	for range 50 {
		var id, task, state, reference string
		var attempts int
		err := g.DB().QueryRow(ctx, `UPDATE signings SET next_at = now() + interval '1 minute', attempts = attempts + 1
			WHERE id = (SELECT id FROM signings WHERE next_at <= now() ORDER BY next_at LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING id, task_id, state, reference, attempts`).Scan(&id, &task, &state, &reference, &attempts)
		if none(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if state == "asking" {
			err = g.askToSign(ctx, id, task)
		} else {
			err = g.lookSigned(ctx, id, task, reference)
		}
		if err == nil {
			continue
		}
		if ctx.Err() != nil {
			return err
		}
		// While the phone may still answer, it is asked about for as long as it
		// takes. What could not be asked at all is given up, and can be tried again.
		var failed blockapi.CallError
		passing := errors.As(err, &failed) && (failed.Code == "CALL_FAILED" || failed.Code == "HTTP_429" || strings.HasPrefix(failed.Code, "HTTP_5"))
		if passing && (state == "waiting" || attempts < signingTries) {
			_, err = g.DB().Exec(ctx, `UPDATE signings SET next_at = now() + make_interval(secs => $2) WHERE id = $1 AND state = $3`, id, 5*min(attempts, 12), state)
		} else {
			slog.WarnContext(ctx, "a paper could not be signed", "error", err)
			err = g.notSigned(ctx, id, "FAILED")
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (g *registration) notSigned(ctx context.Context, id, why string) error {
	_, err := g.DB().Exec(ctx, `UPDATE signings SET state = 'refused', why = $2, next_at = NULL WHERE id = $1 AND state IN ('asking', 'waiting')`, id, cut(why, 100))
	return err
}

// atTurn reads the turn that is being signed.
func (g *registration) atTurn(ctx context.Context, db querier, id, lock string) (*application, *task, *Role, error) {
	var application string
	if err := db.QueryRow(ctx, `SELECT application_id FROM tasks WHERE id = $1`, id).Scan(&application); err != nil {
		return nil, nil, nil, err
	}
	a, err := g.application(ctx, db, application, lock)
	if err != nil {
		return nil, nil, nil, err
	}
	t := &task{ID: id}
	err = db.QueryRow(ctx, `SELECT role, party, state FROM tasks WHERE id = $1`, id).Scan(&t.Role, &t.Party, &t.State)
	return a, t, a.service.role(t.Role), err
}

// askToSign makes the paper and has the person's phone show it.
func (g *registration) askToSign(ctx context.Context, id, task string) error {
	a, t, role, err := g.atTurn(ctx, g.DB(), task, "")
	if err != nil {
		return err
	}
	set, err := g.settings(ctx, g.DB())
	if err != nil {
		return err
	}
	if set.Signature == nil || t.State != "open" {
		return g.notSigned(ctx, id, "FAILED")
	}
	signer := a.claims()
	if t.Party != partyApplicant {
		signer, _ = a.partyFacts()[t.Party].(map[string]any)
	}
	number := asText(formula(set.Signature.Person, scope{today: today(), values: map[string]any{"signer": signer}}))
	if t.Party == "" {
		o, err := g.officialOf(ctx, g.DB(), id, task)
		if err != nil {
			return err
		}
		if o == nil {
			return g.notSigned(ctx, id, "FAILED")
		}
		number = o.Number
	}
	if number == "" {
		return g.notSigned(ctx, id, "NO_NUMBER")
	}
	body, err := g.toSign(ctx, g.DB(), a, role)
	if err != nil {
		return err
	}
	s := a.service
	language := s.languages()[0]
	if language != "mn" {
		language = "en"
	}
	title := []rune(strings.NewReplacer("/", "-", "\\", "-").Replace(s.title(s.document(role.Sign).Name)))
	_, answer, err := g.Do(ctx, blockapi.Call{Connection: set.Signature.Connection, Method: "POST", Path: "/v1/documents", HasBody: true, Timeout: 30 * time.Second, ID: id,
		Body: map[string]any{"individualId": number, "title": string(title[:min(len(title), 30)]), "document": body, "language": language}})
	if err != nil {
		return err
	}
	said, _ := answer.(map[string]any)
	reference, _ := said["id"].(string)
	code, _ := said["verificationCode"].(string)
	if reference == "" {
		return errors.New("the E-Signature block gave no id")
	}
	_, err = g.DB().Exec(ctx, `UPDATE signings SET state = 'waiting', reference = $2, code = $3, attempts = 0, next_at = now() + make_interval(secs => $4) WHERE id = $1 AND state = 'asking'`, id, reference, cut(code, 20), signingPace.Seconds())
	return err
}

var plainID = regexp.MustCompile(`^[A-Za-z0-9-]{1,100}$`)

// lookSigned asks what became of it. When it is signed, the paper is kept and
// the party has agreed.
func (g *registration) lookSigned(ctx context.Context, id, task, reference string) error {
	set, err := g.settings(ctx, g.DB())
	if err != nil {
		return err
	}
	if set.Signature == nil || !plainID.MatchString(reference) {
		return g.notSigned(ctx, id, "FAILED")
	}
	get := blockapi.Call{Connection: set.Signature.Connection, Method: "GET", Path: "/v1/documents/" + reference, Timeout: 20 * time.Second, ID: id}
	_, answer, err := g.Do(ctx, get)
	if err != nil {
		return err
	}
	said, _ := answer.(map[string]any)
	switch status, _ := said["status"].(string); status {
	case "signed":
	case "waiting", "finishing":
		code, _ := said["verificationCode"].(string)
		_, err := g.DB().Exec(ctx, `UPDATE signings SET code = $2, next_at = now() + make_interval(secs => $3) WHERE id = $1 AND state = 'waiting'`, id, cut(code, 20), signingPace.Seconds())
		return err
	default:
		return g.notSigned(ctx, id, "REFUSED")
	}
	get.Path += "/file"
	get.MaxAnswer = maxFileMB << 20
	get.Raw = true
	_, answer, err = g.Do(ctx, get)
	if err != nil {
		return err
	}
	file, _ := answer.([]byte)
	if http.DetectContentType(file) != "application/pdf" {
		return errors.New("what was signed is not a PDF")
	}
	return g.InTx(ctx, func(tx pgx.Tx) error {
		a, t, role, err := g.atTurn(ctx, tx, task, forUpdate)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE signings SET state = 'signed', next_at = NULL WHERE id = $1 AND state = 'waiting'`, id)
		if err != nil || tag.RowsAffected() == 0 || t.State != "open" {
			return err // somebody stopped it meanwhile: the paper counts for nothing
		}
		if _, err := tx.Exec(ctx, `DELETE FROM documents WHERE application_id = $1 AND document = $2 AND given AND NOT result`, a.ID, role.Sign); err != nil {
			return err
		}
		var o *official
		by := acts(t.Party)
		if t.Party == "" {
			if o, err = g.officialOf(ctx, tx, id, task); err != nil || o == nil {
				return err
			}
			by = o.By
		}
		name := a.service.title(a.service.document(role.Sign).Name) + ".pdf"
		if _, err := g.keep(ctx, tx, &a.ID, incoming{Document: role.Sign, Name: name, Type: "application/pdf", Content: file}, documentMeta{Signed: true}, true, false, by); err != nil {
			return err
		}
		hash := sha256.Sum256(file)
		if a.Signed == nil {
			a.Signed = map[string]string{}
		}
		a.Signed[role.Sign] = hex.EncodeToString(hash[:])
		if o != nil {
			return g.officialSigned(ctx, tx, a, t, role, o)
		}
		return g.endTurn(ctx, tx, a, t, role, approved, "", by)
	})
}

// ---- What a service may say of it ----

// party checks a role of the kind party.
func (c *checker) party(r *Role) {
	s := c.s
	if !identifier.MatchString(r.Party) {
		c.bad(r.ID, "it does not say whose turn it is: applicant, or a name for the other")
	}
	if r.Hours < 1 || r.Hours > maxHours {
		c.bad(r.ID, "a turn lasts from 1 to %d hours", maxHours)
	}
	if r.Approved == nil || r.Rejected == nil || r.SentBack != nil {
		c.bad(r.ID, "a party agrees or refuses, and sends nothing back")
	}
	if len(r.Groups)+len(r.Documents)+len(r.Gives)+len(r.Apart) > 0 || r.Edits || r.Cash || r.Claim {
		c.bad(r.ID, "a party has nothing of what officials do")
	}
	if r.Sign != "" && s.document(r.Sign) == nil {
		c.bad(r.ID, "it signs a document that the service does not have")
	}
	if r.Sign != "" && s.template(r.Template) == nil {
		c.bad(r.ID, "there is no template %s", r.Template)
	}
	each(r.Elements, func(e *Element) {
		if e.Type == typeButton || e.Action != "" || e.Claim != "" {
			c.bad(e.ID, "in a turn there are no buttons, actions or answers of the sign-in")
		}
	})
	if len(r.Elements) > 0 {
		c.elements(r.Elements, 0, false)
	}
}

// parties are those that a service invites.
func (s *Service) parties() []string {
	var out []string
	for _, r := range s.Roles {
		if r.Kind == kindParty && r.Party != partyApplicant && !slices.Contains(out, r.Party) {
			out = append(out, r.Party)
		}
	}
	return out
}
