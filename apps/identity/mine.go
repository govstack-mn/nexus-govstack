package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/jackc/pgx/v5"
)

// myClient is the person's own page, as a client that is signed in to.
const myClient = "my-sign-in"

const (
	linesOnPage  = 20
	linesOnFront = 5
)

// myMenu is the pages of the person's own page. The last part of an address is
// its name; the first page has none. readers is there when Registries is asked.
var myMenu = []myTab{{"", "/me", "home", "mineFront"}, {"ways", "/me/ways", "ways", "ways"}, {"browsers", "/me/browsers", "browsers", "browsers"},
	{"services", "/me/services", "services", "services"}, {"history", "/me/history", "history", "history"}, {"readers", "/me/readers", "readers", "readers"},
	{"profile", "/me/profile", "profile", "profile"}, {"help", "/me/help", "help", "help"}, {"settings", "/me/settings", "settings", "settings"}}

// myFacts are what the page shows of what e-ID says. A civil number is not
// among them: somebody may look over their shoulder. A foreigner has to learn
// here what number they were given.
var myFacts = []string{"name", "family_name", "given_name", claimCommon, "birthdate", "gender", "email", "phone_number"}

type myFact struct{ Name, Value string }

type myTab struct{ Page, Path, Icon, Word string }

func (c *client) mine() bool { return c.id == myClient }

func (i *identity) myPage() string { return i.issuer + "/me" }

// closed reports whether a person has closed their own access.
func (i *identity) closed(ctx context.Context, db querier, person string) (is bool, err error) {
	err = db.QueryRow(ctx, `SELECT closed_at IS NOT NULL FROM people WHERE id = $1`, person).Scan(&is)
	return is, err
}

// mine is what the page shows.
type mine struct {
	Page string
	Menu []myTab
	Name string
	// How, how surely, since when and until when they are signed in here.
	By, Level, Since, Until string
	Ends                    string // the same as Until, for the clock on the page
	Facts                   []myFact
	Organizations           []organization
	Partly                  bool  // the facts are not all that is kept
	Help                    []int // the questions, by their numbers in texts
	Closed                  bool
	Browsers                []myBrowser
	Services                []myService
	History                 []myLine
	Of                      string // the part of the history: data, access or all of it
	Newer, Older            int    // pages of it, 0 for none
	Ways                    *myWays
	Readers                 []myReader
	Unanswered              bool // Registries did not say
}

type myBrowser struct {
	ID, Name, At, Services string
	This                   bool
}

type myService struct {
	ID, Name, At string
	Claims       []string
}

type myLine struct{ At, What, About string }

// Word is the name of the part that is shown, among texts.
func (m *mine) Word() string {
	for _, t := range m.Menu {
		if t.Page == m.Page && t.Page != "" {
			return t.Word
		}
	}
	return ""
}

// Letters are the first letters of the first two words of the person's name.
func (m *mine) Letters() string {
	words := strings.Fields(m.Name)
	letters := ""
	for _, word := range words[:min(2, len(words))] {
		letters += string([]rune(word)[:1])
	}
	return strings.ToUpper(letters)
}

// mongolia is Mongolia's time, the same all year. Pages say so.
var mongolia = time.FixedZone("Asia/Ulaanbaatar", 8*60*60)

func when(t time.Time) string { return t.In(mongolia).Format("2006.01.02 15:04") }

func (i *identity) mePage(w http.ResponseWriter, r *http.Request) {
	page := chi.URLParam(r, "page")
	if !slices.ContainsFunc(i.myMenu(), func(t myTab) bool { return t.Page == page }) {
		http.NotFound(w, r)
		return
	}
	s, err := i.sessionOf(r)
	if err != nil {
		blocksdk.Broken(w, r, err)
		return
	}
	// Nobody is signed in: they come here for the sign-in, and get it at once.
	// One who has just refused it is not asked again.
	if s == nil {
		to := "/me/sign-in"
		if r.URL.Query().Has("error") {
			to = "/"
		}
		http.Redirect(w, r, to+"?"+url.Values{"ui_locales": {languageOf(r)}}.Encode(), http.StatusSeeOther)
		return
	}
	m, err := i.mineOf(r, page, s, texts[languageOf(r)])
	if err == nil {
		m.Ways, err = i.waysOf(r, s)
	}
	// All that is kept is shown only to somebody who came in with their e-ID: a
	// Google account is easier to take over than a register number to change.
	if err == nil && page == "profile" && i.keeper.key != "" {
		if s.level != levelHigh {
			m.Partly = true
		} else if kept, no := i.recordFor(r.Context(), s.person); no == nil {
			m.Facts, m.Organizations = kept.facts(texts[languageOf(r)]), kept.Organizations
		} else if errors.Is(no, errUnanswered) || errors.Is(no, errNoRecord) {
			slog.WarnContext(r.Context(), "a person's own record is not shown", "error", no)
			m.Unanswered = true
		} else {
			err = no
		}
	}
	if err == nil && page == "readers" {
		if m.Readers, err = i.readersOf(r.Context(), s, texts[languageOf(r)]); errors.Is(err, errUnanswered) {
			slog.WarnContext(r.Context(), "who read a person's data is not known", "error", err)
			m.Unanswered, err = true, nil
		}
	}
	if err != nil {
		blocksdk.Broken(w, r, err)
		return
	}
	stay, err := i.staying(r.Context(), s)
	if err != nil {
		blocksdk.Broken(w, r, err)
		return
	}
	i.render(w, r, http.StatusOK, view{Mine: m, Known: true, Stay: stay})
}

// provedBy is what a sign-in was proved with, in the words of the page.
func provedBy(amr []string, words map[string]string) string {
	switch {
	case slices.Equal(amr, amrPasskey):
		return wayPasskey
	case slices.Equal(amr, amrAuthenticator):
		return wayAuthenticator
	case slices.Equal(amr, amrAccount):
		return words["byAccount"]
	}
	return "e-ID Mongolia"
}

func (i *identity) mineOf(r *http.Request, page string, s *session, words map[string]string) (*mine, error) {
	ctx := r.Context()
	ends := s.at.Add(sessionLife)
	m := &mine{Page: page, Menu: i.myMenu(), Name: s.attributes["name"], By: provedBy(s.amr, words), Level: s.level, Since: when(s.at),
		Until: when(ends), Ends: ends.UTC().Format(time.RFC3339), Help: []int{1, 2, 3, 4, 5}}
	for _, name := range myFacts {
		if v := s.attributes[name]; v != "" && (name != claimCommon || isGiven(v)) {
			if word := words[name+"."+v]; word != "" {
				v = word // male and female
			}
			m.Facts = append(m.Facts, myFact{name, v})
		}
	}
	var err error
	if m.Closed, err = i.closed(ctx, i.DB(), s.person); err != nil {
		return nil, err
	}
	rows, err := i.DB().Query(ctx, `SELECT s.id::text, s.browser, s.authenticated_at, coalesce(string_agg(c.name, ', ' ORDER BY c.name), '')
		FROM sessions s LEFT JOIN session_clients u ON u.session_id = s.id LEFT JOIN clients c ON c.id = u.client_id
		WHERE s.person_id = $1 AND s.expires_at > now() GROUP BY s.hash ORDER BY s.id = $2::uuid DESC, s.authenticated_at DESC`, s.person, s.id)
	if err != nil {
		return nil, err
	}
	if m.Browsers, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (b myBrowser, err error) {
		var at time.Time
		err = row.Scan(&b.ID, &b.Name, &at, &b.Services)
		b.At, b.This = when(at), b.ID == s.id
		return b, err
	}); err != nil {
		return nil, err
	}
	if rows, err = i.DB().Query(ctx, `SELECT c.id, c.name, g.at, g.claims FROM consents g JOIN clients c ON c.id = g.client_id
		WHERE g.person_id = $1 ORDER BY c.name, c.id`, s.person); err != nil {
		return nil, err
	}
	if m.Services, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (v myService, err error) {
		var at time.Time
		err = row.Scan(&v.ID, &v.Name, &at, &v.Claims)
		v.At = when(at)
		return v, err
	}); err != nil {
		return nil, err
	}
	actions, lines, number := slices.Concat(dataActions, accessActions), linesOnFront, 1
	if page == "history" {
		lines = linesOnPage
		switch r.URL.Query().Get("of") {
		case "data":
			m.Of, actions = "data", dataActions
		case "access":
			m.Of, actions = "access", accessActions
		}
		if n, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && n > 1 && n < 10_000 {
			number = n
		}
	}
	// One line more says whether there is a page after this one.
	if rows, err = i.DB().Query(ctx, `SELECT at, action, detail FROM history WHERE person_id = $1 AND action = ANY($2) ORDER BY at DESC, id LIMIT $3 OFFSET $4`,
		s.person, actions, lines+1, (number-1)*lines); err != nil {
		return nil, err
	}
	m.History, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (l myLine, err error) {
		var at time.Time
		var action string
		var detail struct {
			Client, Browser, Purpose, Reason, Evidence string
			Claims                                     []string
		}
		err = row.Scan(&at, &action, &detail)
		l.At, l.What = when(at), words[action]
		// Which service it was is what a person looks for.
		did := ""
		if detail.Client != "" {
			l.What, did = detail.Client, l.What
		}
		claims := make([]string, 0, len(detail.Claims))
		for _, c := range detail.Claims {
			claims = append(claims, words[c])
		}
		about := []string{did, strings.Join(claims, ", "), detail.Browser, detail.Purpose, detail.Reason, detail.Evidence}
		l.About = strings.Join(slices.DeleteFunc(about, func(s string) bool { return s == "" }), " · ")
		return l, err
	})
	m.Newer = number - 1
	if len(m.History) > lines {
		m.History, m.Older = m.History[:lines], number+1
	}
	return m, err
}

// These are what a person did, or what was done about them. The page's words
// for them are in texts by the same names.
const (
	didBegin    = "session.began"
	didEnd      = "session.ended"
	didWithdraw = "consent.withdrawn"
	didClose    = "access.closed"
	didOpen     = "access.opened"
)

// dataActions are about who got to know what of a person, accessActions about
// how they get in.
var (
	dataActions   = []string{"identity.consented", "identity.verified", "number.given", didWithdraw, "history.read"}
	accessActions = []string{didBegin, didEnd, didAddWay, didRemoveWay, didClose, didOpen, eventDisabled, eventEnabled}
)

// meSignIn signs a person in to their own page. With again they prove it with
// the strongest way, now, and again=ways goes on to the ways to sign in.
func (i *identity) meSignIn(w http.ResponseWriter, r *http.Request) {
	s, err := i.sessionOf(r)
	var c *client
	if err == nil {
		c, err = i.clientByID(r.Context(), myClient)
	}
	if err != nil {
		blocksdk.Broken(w, r, err)
		return
	}
	again, to := r.URL.Query().Get("again") != "", i.myPage()
	if r.URL.Query().Get("again") == "ways" {
		to += "/ways"
	}
	if s != nil && !again || c == nil {
		http.Redirect(w, r, "/me", http.StatusSeeOther)
		return
	}
	t := &transaction{client: c, redirect: to, scopes: []string{"openid"}, essential: []string{}, voluntary: []string{}, level: levelLow}
	if again {
		t.level = levelHigh
	}
	id, err := i.openTransaction(w, r, t, nil, "")
	if err != nil {
		blocksdk.Broken(w, r, err)
		return
	}
	i.signInPage(w, r, t, id, false)
}

// ownPage refuses what another site asks for.
func ownPage(w http.ResponseWriter, r *http.Request) bool {
	if from := r.Header.Get("Sec-Fetch-Site"); from != "" && from != "same-origin" {
		blocksdk.Fail(w, http.StatusForbidden, "OTHER_SITE", "only the page itself may ask for this")
		return false
	}
	return true
}

// forMe runs what a person does on their own page. The session's cookie does not
// come with a form of another site; the header is one more look at the same. page
// is the one they come back to.
func (i *identity) forMe(page string, do func(w http.ResponseWriter, r *http.Request, tx pgx.Tx, s *session) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if !ownPage(w, r) {
			return
		}
		if err := r.ParseForm(); err != nil {
			blocksdk.Fail(w, http.StatusBadRequest, "INVALID", "the form cannot be read")
			return
		}
		s, err := i.sessionOf(r)
		if err == nil && s != nil {
			err = pgx.BeginFunc(r.Context(), i.DB(), func(tx pgx.Tx) error { return do(w, r, tx, s) })
		}
		if err != nil {
			blocksdk.Broken(w, r, err)
			return
		}
		to := "/me" + page
		if v := w.Header().Get("Location"); v != "" {
			to = v
		} else if l := languageOf(r); l != "mn" {
			to += "?ui_locales=" + l
		}
		http.Redirect(w, r, to, http.StatusSeeOther)
	}
}

// meEnd signs one browser out, or all of them.
func (i *identity) meEnd(w http.ResponseWriter, r *http.Request, tx pgx.Tx, s *session) error {
	where, args := `s.person_id = $1`, []any{s.person}
	if id := r.PostFormValue("session"); id != "all" {
		where, args = where+` AND s.id = $2`, append(args, blocksdk.ID(id))
	}
	rows, err := tx.Query(r.Context(), `SELECT s.id::text, s.browser FROM sessions s WHERE s.expires_at > now() AND `+where, args...)
	if err != nil {
		return err
	}
	type one struct{ ID, Browser string }
	ended, err := pgx.CollectRows(rows, pgx.RowToStructByPos[one])
	if err != nil {
		return err
	}
	for _, e := range ended {
		if err := i.note(r.Context(), tx, s.person, "person", didEnd, map[string]any{"browser": e.Browser}); err != nil {
			return err
		}
		if e.ID == s.id {
			http.SetCookie(w, i.sessionCookie("", -1))
		}
	}
	return i.endSessions(r.Context(), tx, "", where, args...)
}

// meWithdraw takes back what a person agreed to give a service: it is signed out
// of, and asks again the next time. What it has already got is its own to keep.
func (i *identity) meWithdraw(_ http.ResponseWriter, r *http.Request, tx pgx.Tx, s *session) error {
	client := r.PostFormValue("client")
	var name string
	err := tx.QueryRow(r.Context(), `DELETE FROM consents g USING clients c WHERE c.id = g.client_id AND g.person_id = $1 AND g.client_id = $2 RETURNING c.name`, s.person, client).Scan(&name)
	if err != nil {
		return ignoreNone(err)
	}
	for _, q := range []string{
		`INSERT INTO logouts (client_id, person_id, session_id) SELECT c.id, s.person_id, s.id FROM sessions s JOIN session_clients u ON u.session_id = s.id
			JOIN clients c ON c.id = u.client_id WHERE s.person_id = $1 AND c.id = $2 AND c.active AND c.backchannel_logout_uri <> ''`,
		`DELETE FROM session_clients u USING sessions s WHERE s.id = u.session_id AND s.person_id = $1 AND u.client_id = $2`,
		`DELETE FROM grants WHERE person_id = $1 AND client_id = $2`,
	} {
		if _, err := tx.Exec(r.Context(), q, s.person, client); err != nil {
			return err
		}
	}
	return i.note(r.Context(), tx, s.person, "person", didWithdraw, map[string]any{"client": name})
}

// meClose closes the person's access, and ends what is open but this page.
func (i *identity) meClose(_ http.ResponseWriter, r *http.Request, tx pgx.Tx, s *session) error {
	tag, err := tx.Exec(r.Context(), `UPDATE people SET closed_at = now() WHERE id = $1 AND closed_at IS NULL`, s.person)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	if err := i.leaveServices(r.Context(), tx, s.id); err != nil {
		return err
	}
	if err := i.endSessions(r.Context(), tx, "", `s.person_id = $1 AND s.id::text <> $2`, s.person, s.id); err != nil {
		return err
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM grants WHERE person_id = $1`, s.person); err != nil {
		return err
	}
	return i.note(r.Context(), tx, s.person, "person", didClose, nil)
}

// meOpen opens it again, for somebody who has proved who they are by the
// strongest way.
func (i *identity) meOpen(w http.ResponseWriter, r *http.Request, tx pgx.Tx, s *session) error {
	if s.level != levelHigh {
		w.Header().Set("Location", "/me/sign-in?again=1")
		return nil
	}
	tag, err := tx.Exec(r.Context(), `UPDATE people SET closed_at = NULL WHERE id = $1 AND closed_at IS NOT NULL`, s.person)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return i.note(r.Context(), tx, s.person, "person", didOpen, nil)
}
