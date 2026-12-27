package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/jackc/pgx/v5"
)

// What an account was proved by at its provider is not known, so it is said
// only that somebody else vouches for it.
var amrAccount = []string{"fed"}

// using is the provider that a path names, or an answer that there is none.
func (i *identity) using(w http.ResponseWriter, r *http.Request) *accountProvider {
	for _, p := range i.accounts {
		if p.Key == chi.URLParam(r, "provider") {
			return p
		}
	}
	blocksdk.Fail(w, http.StatusNotFound, "NOT_FOUND", "this provider is not used here")
	return nil
}

// accountReturn is where a provider sends the browser: a page whose script goes on.
func (i *identity) accountReturn(w http.ResponseWriter, r *http.Request) {
	if providerNames[chi.URLParam(r, "provider")] == "" {
		blocksdk.Fail(w, http.StatusNotFound, "NOT_FOUND", "no such provider")
		return
	}
	if r.Method == http.MethodGet {
		i.returnPage(w, r)
		return
	}
	// Apple comes with a form. As a page it is like the others.
	r.Body = http.MaxBytesReader(w, r.Body, maxSignature)
	if err := r.ParseForm(); err != nil {
		blocksdk.Fail(w, http.StatusBadRequest, "INVALID", "this is not a form")
		return
	}
	http.Redirect(w, r, r.URL.Path+"?"+url.Values{"state": {r.PostForm.Get("state")}, "code": {r.PostForm.Get("code")}}.Encode(), http.StatusSeeOther)
}

type accountBody struct {
	TransactionID string `json:"transactionId"`
	State         string `json:"state"`
	Code          string `json:"code"`
}

type accountGoto struct {
	Goto string `json:"goto"`
}

// through is the two steps of both pages: first without a state, for the
// address to go to, and then with what the provider sent back. It answers the
// page itself unless it gives an account. The question is kept in table, at hash.
func (i *identity) through(w http.ResponseWriter, r *http.Request, p *accountProvider, table string, hash []byte, body accountBody) *account {
	ctx := r.Context()
	if body.State == "" {
		to, question := p.ask(p.callback(i.issuer))
		if _, err := i.DB().Exec(ctx, `UPDATE `+table+` SET account = $2 WHERE hash = $1`, hash, question); err != nil {
			blocksdk.Broken(w, r, err)
			return nil
		}
		blocksdk.Answer(w, http.StatusOK, accountGoto{to})
		return nil
	}
	question, err := spend[asked](ctx, i, table, "account", hash)
	if err != nil {
		blocksdk.Broken(w, r, err)
		return nil
	}
	refused := errors.New("nothing was asked, or it was answered")
	if question != nil && question.Provider == p.Key && subtle.ConstantTimeCompare([]byte(question.State), []byte(body.State)) == 1 {
		var a *account
		if a, refused = p.account(ctx, body.Code, p.callback(i.issuer), question); refused == nil {
			return a
		}
	}
	slog.InfoContext(ctx, "an account was refused", "provider", p.Key, "log_type", "security", "error", refused)
	notProven(w)
	return nil
}

// ---------------------------------------------------------- signing in

// accountOnPage signs in the person who has linked the account. One that nobody
// has linked waits for its person's e-ID, once: the provider does not say who
// a person is. So does one whose person has not shown the e-ID for too long.
func (i *identity) accountOnPage(w http.ResponseWriter, r *http.Request) {
	p := i.using(w, r)
	var body accountBody
	if p == nil || !blocksdk.Read(w, r, &body) {
		return
	}
	t := i.onPage(w, r, body.TransactionID)
	if t == nil || !offered(w, t, levelLow) {
		return
	}
	a := i.through(w, r, p, "transactions", t.hash, body)
	if a == nil {
		return
	}
	ctx := r.Context()
	var person string
	var attributes map[string]string
	err := ignoreNone(i.DB().QueryRow(ctx, `UPDATE accounts SET used_at = now() WHERE subject_print = $1 RETURNING person_id::text`, i.print(p.Key, a.Subject)).Scan(&person))
	if err == nil && person != "" {
		attributes, err = i.proven(ctx, person)
	}
	if err == nil && attributes == nil {
		err = i.wait(ctx, t, &linking{account: *a})
		if err == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	if err != nil {
		blocksdk.Broken(w, r, err)
		return
	}
	i.enter(w, r, t, person, levelLow, amrAccount)
}

// ---------------------------------------------------------- the first time

// linking is an account that waits for its person's e-ID. Agreed says that they
// were shown what goes where, and want it.
type linking struct {
	account
	Agreed bool
}

func (l *linking) ProviderName() string { return providerNames[l.Provider] }

// text is what the phone shows. Whoever has the page can write anybody's number
// on it, so it says what is approved, and whose account it is.
func (l *linking) text() string {
	text := l.ProviderName() + " бүртгэл холбох"
	if who := masked(l.label()); who != "" {
		text += ": " + who
	}
	return text
}

// masked is enough of an address or a name to know one's own by.
func masked(label string) string {
	name, host, is := strings.Cut(label, "@")
	if name == "" { // @name, of X
		name, host, is = label, "", false
	}
	if r := []rune(name); len(r) > 3 {
		name = string(r[:3])
	}
	if name == "" {
		return ""
	}
	if is {
		return name + "***@" + host
	}
	return name + "***"
}

func linkingOf(hash []byte) string { return "linking:" + string(hash) }

// wait keeps the account with the transaction, or with nil forgets it. A phone
// that was asked about another one links nothing any more.
func (i *identity) wait(ctx context.Context, t *transaction, l *linking) error {
	var sealed []byte
	if l != nil {
		var err error
		if sealed, err = i.sealJSON(l, linkingOf(t.hash)); err != nil {
			return err
		}
	}
	return pgx.BeginFunc(ctx, i.DB(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE transactions SET linking = $2 WHERE hash = $1`, t.hash, sealed); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE attempts SET linking = NULL WHERE transaction_hash = $1`, t.hash)
		return err
	})
}

// waiting is the account that waits with the transaction, or nil.
func (i *identity) waiting(ctx context.Context, t *transaction) (*linking, error) {
	var sealed []byte
	if err := i.DB().QueryRow(ctx, `SELECT linking FROM transactions WHERE hash = $1`, t.hash).Scan(&sealed); err != nil || sealed == nil {
		return nil, ignoreNone(err)
	}
	var l linking
	return &l, i.openJSON(sealed, linkingOf(t.hash), &l)
}

// linkOnPage is what the person says to it: to go on with their e-ID, or not.
func (i *identity) linkOnPage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TransactionID string `json:"transactionId"`
		Accept        bool   `json:"accept"`
	}
	if !blocksdk.Read(w, r, &body) {
		return
	}
	t := i.onPage(w, r, body.TransactionID)
	if t == nil {
		return
	}
	l, err := i.waiting(r.Context(), t)
	if err == nil && l == nil && body.Accept {
		blocksdk.Fail(w, http.StatusConflict, "NOTHING_WAITS", "no account waits to be linked")
		return
	}
	if err == nil && l != nil {
		if l.Agreed = true; !body.Accept {
			l = nil
		}
		err = i.wait(r.Context(), t, l)
	}
	if err != nil {
		blocksdk.Broken(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// linkApproved links the account that the phone named to the person who
// approved it there.
func (i *identity) linkApproved(ctx context.Context, tx pgx.Tx, a *attempt, sealed []byte, person string, attributes map[string]string) error {
	var l linking
	if err := i.openJSON(sealed, "linking:"+a.id, &l); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE transactions SET linking = NULL WHERE hash = $1`, a.transaction); err != nil {
		return err
	}
	if shut, err := i.closed(ctx, tx, person); err != nil || shut {
		return err
	}
	_, err := i.link(ctx, tx, &session{person: person, attributes: attributes, at: time.Now()}, &l.account)
	return err
}

// link makes the account the person's. It is not taken from somebody else who
// has it, nor is anything said to one who has it already.
func (i *identity) link(ctx context.Context, tx pgx.Tx, s *session, a *account) (done bool, err error) {
	tag, err := tx.Exec(ctx, `INSERT INTO accounts (person_id, provider, subject_print, label_sealed, used_at) VALUES ($1, $2, $3, $4, now()) ON CONFLICT (subject_print) DO NOTHING`,
		s.person, a.Provider, i.print(a.Provider, a.Subject), i.Seal([]byte(a.label()), a.Provider+":"+s.person))
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	return true, i.addedWay(ctx, tx, s, providerNames[a.Provider], "")
}

// ---------------------------------------------------------- on one's own page

// meAccount links an account, in the same two steps.
func (i *identity) meAccount(w http.ResponseWriter, r *http.Request) {
	p := i.using(w, r)
	var body accountBody
	if p == nil || !ownPage(w, r) || !blocksdk.Read(w, r, &body) {
		return
	}
	s, err := i.sessionOf(r)
	if err != nil {
		blocksdk.Broken(w, r, err)
		return
	}
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); s == nil || !s.fresh() || kind != "application/json" {
		blocksdk.Fail(w, http.StatusForbidden, "SIGN_IN_AGAIN", "an account is linked right after a sign-in with the e-ID")
		return
	}
	a := i.through(w, r, p, "sessions", s.hash, body)
	if a == nil {
		return
	}
	var done bool
	if err := pgx.BeginFunc(r.Context(), i.DB(), func(tx pgx.Tx) (err error) {
		done, err = i.link(r.Context(), tx, s, a)
		return err
	}); err != nil {
		blocksdk.Broken(w, r, err)
		return
	}
	if !done {
		blocksdk.Fail(w, http.StatusConflict, "TAKEN", "the account is linked already")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (i *identity) meRemoveAccount(_ http.ResponseWriter, r *http.Request, tx pgx.Tx, s *session) error {
	var provider string
	if err := tx.QueryRow(r.Context(), `DELETE FROM accounts WHERE person_id = $1 AND id = $2 RETURNING provider`, s.person, blocksdk.ID(r.PostFormValue("account"))).Scan(&provider); err != nil {
		return ignoreNone(err)
	}
	return i.removedWay(r.Context(), tx, s, providerNames[provider], "")
}

// myProvider is a provider on a person's page, with their accounts there.
type myProvider struct {
	Key, Name string
	On        bool // may be linked here
	Accounts  []myWay
}

func (i *identity) accountsOf(ctx context.Context, person string) ([]*myProvider, error) {
	rows, err := i.DB().Query(ctx, `SELECT id::text, provider, label_sealed, created_at, used_at FROM accounts WHERE person_id = $1 ORDER BY created_at`, person)
	if err != nil {
		return nil, err
	}
	has := map[string][]myWay{}
	var way myWay
	var provider string
	var sealed []byte
	var at time.Time
	var last *time.Time
	if _, err := pgx.ForEachRow(rows, []any{&way.ID, &provider, &sealed, &at, &last}, func() error {
		label, err := i.Open(sealed, provider+":"+person)
		has[provider] = append(has[provider], myWay{ID: way.ID, Name: string(label), At: when(at), Used: lastly(last)})
		return err
	}); err != nil {
		return nil, err
	}
	var all []*myProvider
	for _, key := range []string{"google", "apple", "facebook", "x"} {
		p := &myProvider{Key: key, Name: providerNames[key], Accounts: has[key]}
		for _, is := range i.accounts {
			p.On = p.On || is.Key == key
		}
		if p.On || p.Accounts != nil {
			all = append(all, p)
		}
	}
	return all, nil
}
