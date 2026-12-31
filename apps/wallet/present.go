package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/signin"
	"github.com/jackc/pgx/v5"
	"rsc.io/qr"
)

const requestLife = 10 * time.Minute

// asker is an organization that may ask people for something: only for what is
// registered here, so that a wallet can say who asks and that they may.
type asker struct {
	Key     string              `json:"key"` // client_id in OpenID for Verifiable Presentations
	Client  string              `json:"client,omitempty"`
	Name    string              `json:"name"`
	NameEn  string              `json:"nameEn"`
	Allowed map[string][]string `json:"allowed"` // type: claims
	Demo    bool                `json:"demo"`
	Open    bool                `json:"open"`
}

func (g *block) askers(ctx context.Context, where string, args ...any) ([]asker, error) {
	rows, err := g.DB().Query(ctx, `SELECT key, '', name, name_en, allowed, demo, open FROM verifiers WHERE `+where+` ORDER BY created_at, key`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[asker])
}

func (g *block) listVerifiers(r request) (any, error) {
	rows, err := g.DB().Query(r.Context(), `SELECT key, client, name, name_en, allowed, demo, open FROM verifiers ORDER BY created_at, key`)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[asker])
	return map[string]any{"verifiers": all}, err
}

func (g *block) saveVerifier(r request) (any, error) {
	v := asker{Open: true}
	if err := r.Read(&v); err != nil {
		return nil, err
	}
	v.Key = r.Param("key")
	if !keyIs.MatchString(v.Key) || !short(v.Name, 120) || len(v.NameEn) > 300 || len(v.Allowed) == 0 {
		return nil, invalid("a verifier has a key of small letters, digits and -, a name and what it may ask for")
	}
	for name, claims := range v.Allowed {
		k, err := g.kind(r.Context(), `key = $1`, name)
		if err != nil {
			return nil, err
		}
		for _, c := range claims {
			if !slices.ContainsFunc(k.Claims, func(x claimKind) bool { return x.Name == c }) {
				return nil, invalid(name + " has no claim " + c)
			}
		}
		if claims == nil {
			v.Allowed[name] = []string{}
		}
	}
	if err := g.knownClient(r.Context(), v.Client); err != nil {
		return nil, err
	}
	return v, g.InTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `INSERT INTO verifiers (key, client, name, name_en, allowed, demo, open) VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (key) DO UPDATE SET (client, name, name_en, allowed, demo, open) = ($2, $3, $4, $5, $6, $7)`, v.Key, v.Client, v.Name, v.NameEn, v.Allowed, v.Demo, v.Open); err != nil {
			return err
		}
		return g.audit(r, tx, "verifier.save", v.Key, nil)
	})
}

type wanted struct {
	Verifier  string              `json:"verifier"`
	Purpose   string              `json:"purpose"`
	PurposeEn string              `json:"purposeEn"`
	Claims    map[string][]string `json:"claims"`   // type: claims. A type without claims is a pseudonym
	ReturnTo  string              `json:"returnTo"` // where the browser goes afterwards
}

type asked struct {
	ID    string    `json:"id"`
	Link  string    `json:"link"`
	URI   string    `json:"uri"`
	QR    []string  `json:"qr"` // of link, a row of 0 and 1 each
	Until time.Time `json:"expiresAt"`
	Key   string    `json:"key,omitempty"` // of the page that tries it
}

func (g *block) newRequest(r request, v asker, in wanted, secret []byte) (a asked, err error) {
	if !short(in.Purpose, 200) || len(in.PurposeEn) > 600 {
		return a, invalid("say in purpose why you ask")
	}
	if in.ReturnTo != "" && !signin.WebAddress(in.ReturnTo) {
		return a, invalid("returnTo is an https address")
	}
	if len(in.Claims) == 0 {
		return a, invalid("claims says of which types to ask for what")
	}
	query := []any{}
	for _, name := range slices.Sorted(maps.Keys(in.Claims)) {
		may, ok := v.Allowed[name]
		q := map[string]any{"id": strings.ReplaceAll(name, "-", "_"), "format": vcFormat, "meta": map[string]any{"vct_values": []string{g.vct(name)}}, "require_cryptographic_holder_binding": true}
		claims := []any{}
		for _, c := range in.Claims[name] {
			ok = ok && slices.Contains(may, c)
			claims = append(claims, map[string]any{"path": []string{c}})
		}
		if !ok {
			return a, problem{Status: http.StatusForbidden, Code: "NOT_ALLOWED", Message: v.Key + " is not registered to ask for that of " + name}
		}
		if len(claims) > 0 {
			q["claims"] = claims
		}
		query = append(query, q)
	}
	a.Until = time.Now().Add(requestLife).UTC().Truncate(time.Second)
	state := rand.Text()
	if err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), `SELECT gen_random_uuid()::text`).Scan(&a.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `INSERT INTO requests (id, verifier, purpose, purpose_en, query, nonce, state, secret, return_to, expires_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			a.ID, v.Key, in.Purpose, in.PurposeEn, map[string]any{"credentials": query}, rand.Text(), g.Seal([]byte(state), "state:"+a.ID), secret, in.ReturnTo, a.Until); err != nil {
			return err
		}
		return g.audit(r, tx, "presentation.ask", a.ID, map[string]any{"verifier": v.Key})
	}); err != nil {
		return a, err
	}
	q := "client_id=" + url.QueryEscape(v.Key) + "&request_uri=" + url.QueryEscape(g.address+"/requests/"+a.ID)
	a.Link, a.URI = g.address+"/app#/request?"+q, "openid4vp://?"+q
	code, err := qr.Encode(a.Link, qr.M)
	if err != nil {
		return a, err
	}
	for y := range code.Size {
		row := make([]byte, code.Size)
		for x := range row {
			row[x] = '0'
			if code.Black(x, y) {
				row[x] = '1'
			}
		}
		a.QR = append(a.QR, string(row))
	}
	return a, nil
}

func (g *block) ask(r request) (any, error) {
	var in wanted
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	v, err := g.asker(r.Context(), `key = $1 AND open AND ('client:' || client = $2 OR $3)`, in.Verifier, r.By.Actor, !strings.HasPrefix(r.By.Actor, "client:"))
	if err != nil {
		return nil, err
	}
	a, err := g.newRequest(r, v, in, nil)
	if err != nil {
		return nil, err
	}
	return blockapi.Created(a), nil
}

func (g *block) asker(ctx context.Context, where string, args ...any) (asker, error) {
	all, err := g.askers(ctx, where, args...)
	if err != nil || len(all) == 0 {
		return asker{}, orMissing(err, "verifier")
	}
	return all[0], nil
}

type answered struct {
	ID       string          `json:"id"`
	Status   string          `json:"status"`
	Why      string          `json:"why,omitempty"`
	Answered *time.Time      `json:"answeredAt"`
	Shown    json.RawMessage `json:"shown"` // for an hour
}

func (g *block) result(ctx context.Context, where string, args ...any) (any, error) {
	var a answered
	var sealed []byte
	err := g.DB().QueryRow(ctx, `SELECT q.id::text, CASE WHEN q.status = 'waiting' AND q.expires_at < now() THEN 'over' ELSE q.status END, q.why, q.answered_at, q.result FROM requests q JOIN verifiers v ON v.key = q.verifier WHERE `+where, args...).
		Scan(&a.ID, &a.Status, &a.Why, &a.Answered, &sealed)
	if none(err) {
		return nil, missing("request")
	}
	if err != nil {
		return nil, err
	}
	if sealed != nil {
		err = g.Unseal(sealed, "request:"+a.ID, &a.Shown)
	}
	return a, err
}

func (g *block) answerOf(r request) (any, error) {
	return g.result(r.Context(), `q.id = $1 AND ('client:' || v.client = $2 OR $2 NOT LIKE 'client:%')`, blocksdk.ID(r.Param("id")), r.By.Actor)
}

// ---- OpenID for Verifiable Presentations ----

type waiting struct {
	ID, Verifier, Purpose, PurposeEn, Nonce, ReturnTo string
	Query                                             query
	State                                             []byte
	Until                                             time.Time
}

type query struct {
	Credentials []struct {
		ID     string `json:"id"`
		Format string `json:"format"`
		Meta   struct {
			Types []string `json:"vct_values"`
		} `json:"meta"`
		Binding bool `json:"require_cryptographic_holder_binding"`
		Claims  []struct {
			Path []string `json:"path"`
		} `json:"claims,omitempty"`
	} `json:"credentials"`
}

func open(ctx context.Context, q blockapi.Querier, id, lock string) (w waiting, err error) {
	err = q.QueryRow(ctx, `SELECT q.id::text, q.verifier, q.purpose, q.purpose_en, q.nonce, q.return_to, q.query, q.state, q.expires_at FROM requests q JOIN verifiers v ON v.key = q.verifier
		WHERE q.id = $1 AND q.status = 'waiting' AND q.expires_at > now() AND v.open`+lock, blocksdk.ID(id)).Scan(&w.ID, &w.Verifier, &w.Purpose, &w.PurposeEn, &w.Nonce, &w.ReturnTo, &w.Query, &w.State, &w.Until)
	if none(err) {
		err = missing("request")
	}
	return w, err
}

// requestObject is what a wallet is asked, signed.
func (g *block) requestObject(r request) (any, error) {
	w, err := open(r.Context(), g.DB(), r.Param("id"), "")
	if err != nil {
		return nil, err
	}
	state, err := g.Open(w.State, "state:"+w.ID)
	if err != nil {
		return nil, err
	}
	claims := map[string]any{"iss": w.Verifier, "aud": "https://self-issued.me/v2", "iat": time.Now().Unix(), "exp": w.Until.Unix(), "response_type": "vp_token", "response_mode": "direct_post", "client_id": w.Verifier,
		"response_uri": g.address + "/responses/" + w.ID, "nonce": w.Nonce, "state": string(state), "dcql_query": w.Query,
		"client_metadata": map[string]any{"vp_formats_supported": map[string]any{vcFormat: map[string]any{"sd-jwt_alg_values": []string{"ES256"}, "kb-jwt_alg_values": []string{"ES256"}}}},
		// Not of the standard: why it is asked, which the person reads before they agree.
		"purpose": w.Purpose, "purpose_en": w.PurposeEn}
	if err := r.ParseForm(); err == nil && r.PostForm.Get("wallet_nonce") != "" {
		claims["wallet_nonce"] = r.PostForm.Get("wallet_nonce")
	}
	token, err := g.signed(r.Context(), "oauth-authz-req+jwt", claims)
	if err != nil {
		return nil, err
	}
	return said(r, "application/oauth-authz-req+jwt", token)
}

type shown struct {
	Type      string         `json:"type"`
	Claims    map[string]any `json:"claims"`
	Pseudonym string         `json:"pseudonym"` // the same each time one person shows it here, and another elsewhere
	Until     time.Time      `json:"validUntil"`
}

// respond takes what a wallet shows, once.
func (g *block) respond(r request) (any, error) {
	if err := r.ParseForm(); err != nil {
		return refused(400, "invalid_request", "the body is a form")
	}
	f := r.PostForm
	w, err := open(r.Context(), g.DB(), r.Param("id"), "")
	if err != nil {
		return nil, err
	}
	state, err := g.Open(w.State, "state:"+w.ID)
	if err != nil {
		return nil, err
	}
	if f.Get("state") != string(state) {
		return refused(400, "invalid_request", "the state is of another request")
	}
	status, why, all := "shown", "", []shown{}
	if f.Get("error") != "" {
		status = "refused"
	} else if all, err = g.checkAll(r.Context(), w, f.Get("vp_token")); err != nil {
		var bad notGood
		if !errors.As(err, &bad) {
			return nil, err
		}
		status, why = "failed", bad.Error()
	}
	if err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := open(r.Context(), tx, w.ID, " FOR UPDATE OF q"); err != nil { // somebody was quicker
			return err
		}
		var sealed []byte
		if status == "shown" {
			sealed = g.Seal(encode(all), "request:"+w.ID)
		}
		if _, err := tx.Exec(r.Context(), `UPDATE requests SET status = $2, why = $3, result = $4, answered_at = now() WHERE id = $1`, w.ID, status, why, sealed); err != nil {
			return err
		}
		var client string
		if err := tx.QueryRow(r.Context(), `SELECT client FROM verifiers WHERE key = $1`, w.Verifier).Scan(&client); err != nil || client == "" {
			return err
		}
		return g.Publish(r.Context(), tx, client, eventShown, map[string]any{"request": w.ID, "status": status})
	}); err != nil {
		return nil, err
	}
	if status == "failed" {
		return refused(400, "invalid_request", why)
	}
	out := map[string]any{}
	if w.ReturnTo != "" {
		out["redirect_uri"] = w.ReturnTo
	}
	return out, nil
}

func (g *block) checkAll(ctx context.Context, w waiting, raw string) ([]shown, error) {
	no := func(why string) ([]shown, error) { return nil, notGood(why) }
	var token map[string][]string
	if err := json.Unmarshal([]byte(raw), &token); err != nil || len(token) != len(w.Query.Credentials) {
		return no("vp_token does not have what was asked for")
	}
	all := []shown{}
	for _, q := range w.Query.Credentials {
		if len(token[q.ID]) != 1 || len(token[q.ID][0]) > 64<<10 {
			return no("vp_token does not have what was asked for")
		}
		p, err := g.check(ctx, token[q.ID][0], w.Verifier, w.Nonce)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(q.Meta.Types, p.Type) {
			return no("another credential was shown than the one asked for")
		}
		claims := map[string]any{}
		for _, c := range q.Claims {
			v, ok := p.Claims[c.Path[0]]
			if !ok {
				return no(c.Path[0] + " was not shown")
			}
			claims[c.Path[0]] = v
		}
		if len(claims) != len(p.Claims) { // nobody asked for it: do not keep it
			return no("more was shown than was asked for")
		}
		all = append(all, shown{strings.TrimPrefix(p.Type, g.address+"/types/"), claims, p.Pseudonym(), time.Unix(p.Until, 0).UTC()})
	}
	return all, nil
}

// ---- To try it ----

// try asks as one of the verifiers that anybody may try, for all that it may ask.
func (g *block) try(r request) (any, error) {
	if r.Header.Get(g.people.Header) == "" {
		return nil, blockapi.Forbidden(g.people.Header + " is missing")
	}
	v, err := g.asker(r.Context(), `key = $1 AND open AND demo`, r.Param("key"))
	if err != nil {
		return nil, err
	}
	secret := rand.Text()
	a, err := g.newRequest(r, v, wanted{Purpose: "Туршиж үзэх", PurposeEn: "To try it", Claims: v.Allowed}, hashed(secret))
	a.Key = secret
	return a, err
}

func (g *block) tried(r request) (any, error) {
	return g.result(r.Context(), `q.id = $1 AND q.secret = $2`, blocksdk.ID(r.Param("id")), hashed(r.URL.Query().Get("key")))
}

// report counts, and names nobody.
func (g *block) report(r request) (any, error) {
	rows, err := g.DB().Query(r.Context(), `SELECT t.key, count(o.fetched_at) AS issued, count(o.fetched_at) FILTER (WHERE o.revoked_at IS NOT NULL) AS revoked, count(*) FILTER (WHERE o.fetched_at IS NULL AND o.expires_at > now() AND o.revoked_at IS NULL) AS waiting
		FROM types t LEFT JOIN offers o ON o.type = t.key GROUP BY t.key ORDER BY t.key`)
	if err != nil {
		return nil, err
	}
	issued, err := pgx.CollectRows(rows, pgx.RowToMap)
	if err != nil {
		return nil, err
	}
	if rows, err = g.DB().Query(r.Context(), `SELECT v.key, count(q.id) AS asked, count(q.id) FILTER (WHERE q.status = 'shown') AS shown, count(q.id) FILTER (WHERE q.status = 'refused') AS refused, count(q.id) FILTER (WHERE q.status = 'failed') AS failed
		FROM verifiers v LEFT JOIN requests q ON q.verifier = v.key GROUP BY v.key ORDER BY v.key`); err != nil {
		return nil, err
	}
	asked, err := pgx.CollectRows(rows, pgx.RowToMap)
	return map[string]any{"types": issued, "verifiers": asked}, err
}
