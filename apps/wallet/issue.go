package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/signin"
	"github.com/jackc/pgx/v5"
)

const (
	offerLife = 24 * time.Hour
	ownLife   = 5 * time.Minute // of one that somebody makes for themselves and fetches at once
	tokenLife = 5 * time.Minute
	nonceLife = 5 * time.Minute
	mostTries = 5
	mostCopy  = 10 // of a credential: the wallet shows each to one verifier only, so that two cannot compare
	preAuth   = "urn:ietf:params:oauth:grant-type:pre-authorized_code"
)

var keyIs = regexp.MustCompile(`^[a-z][a-z0-9-]{1,40}$`)
var claimIs = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}$`)

// ofSignIn are the claims that the block itself knows of who signs in.
var ofSignIn = []string{"family_name", "given_name", "birthdate", "age_over_18"}

// taken are names that a claim cannot have: the standard has them for itself.
var taken = []string{"iss", "nbf", "exp", "iat", "cnf", "vct", "status", "sub", "jti", "_sd", "_sd_alg"}

type claimKind struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	LabelEn string `json:"labelEn"`
}

type kind struct {
	Key            string      `json:"key"`
	Client         string      `json:"client"`
	Name           string      `json:"name"`
	NameEn         string      `json:"nameEn"`
	Organization   string      `json:"organization"`
	OrganizationEn string      `json:"organizationEn"`
	Claims         []claimKind `json:"claims"`
	ValidDays      int         `json:"validDays"`
	SignIn         bool        `json:"signIn"`
	Open           bool        `json:"open"`
}

const kindColumns = `key, client, name, name_en, organization, organization_en, claims, valid_days, sign_in, open`

func (g *block) kinds(ctx context.Context, where string, args ...any) ([]kind, error) {
	rows, err := g.DB().Query(ctx, `SELECT `+kindColumns+` FROM types WHERE `+where+` ORDER BY created_at, key`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[kind])
}

func (g *block) kind(ctx context.Context, where string, args ...any) (kind, error) {
	all, err := g.kinds(ctx, where, args...)
	if err != nil || len(all) == 0 {
		return kind{}, orMissing(err, "type")
	}
	return all[0], nil
}

func orMissing(err error, what string) error {
	if err != nil {
		return err
	}
	return missing(what)
}

func (g *block) vct(key string) string { return g.address + "/types/" + key }

func (g *block) listTypes(r request) (any, error) {
	all, err := g.kinds(r.Context(), `true`)
	return map[string]any{"types": all}, err
}

func short(s string, most int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= most
}

func (g *block) saveType(r request) (any, error) {
	k := kind{Open: true}
	if err := r.Read(&k); err != nil {
		return nil, err
	}
	k.Key = r.Param("key")
	names := []string{}
	for _, c := range k.Claims {
		if !claimIs.MatchString(c.Name) || slices.Contains(taken, c.Name) || slices.Contains(names, c.Name) || !short(c.Label, 80) || len(c.LabelEn) > 200 {
			return nil, invalid("claims have each a name of small letters, digits and _, and a label")
		}
		if k.SignIn && !slices.Contains(ofSignIn, c.Name) {
			return nil, invalid("of who signs in there is only " + strings.Join(ofSignIn, ", "))
		}
		names = append(names, c.Name)
	}
	switch {
	case !keyIs.MatchString(k.Key):
		return nil, invalid("a type's key is small letters, digits and -")
	case !short(k.Name, 80) || !short(k.Organization, 120) || len(k.NameEn) > 200 || len(k.OrganizationEn) > 300:
		return nil, invalid("name and organization are needed, and short")
	case len(names) == 0 || len(names) > 30:
		return nil, invalid("a type has 1 to 30 claims")
	case k.ValidDays < 1 || k.ValidDays > 3660:
		return nil, invalid("validDays is from 1 to 3660")
	}
	if err := g.knownClient(r.Context(), k.Client); err != nil {
		return nil, err
	}
	return k, g.InTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), `INSERT INTO types (`+kindColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT (key) DO UPDATE SET (client, name, name_en, organization, organization_en, claims, valid_days, sign_in, open) = ($2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			k.Key, k.Client, k.Name, k.NameEn, k.Organization, k.OrganizationEn, k.Claims, k.ValidDays, k.SignIn, k.Open); err != nil {
			return err
		}
		return g.audit(r, tx, "type.save", k.Key, nil)
	})
}

func (g *block) knownClient(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}
	var ok bool
	if err := g.DB().QueryRow(ctx, `SELECT EXISTS (SELECT FROM block_clients WHERE id::text = $1)`, id).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return invalid("client is the id of a system that has a key")
	}
	return nil
}

func (g *block) audit(r request, tx pgx.Tx, action, target string, detail map[string]any) error {
	if r.By.Person != "" && strings.HasPrefix(r.By.Actor, "client:") {
		if detail == nil {
			detail = map[string]any{}
		}
		detail["person"] = r.By.Person
	}
	return blocksdk.Audit(r.Context(), tx, blocksdk.Entry{Actor: r.By.Actor, Action: action, Target: target, Detail: detail})
}

// ---- Offers ----

func digits(n int) (string, error) {
	x, err := rand.Int(rand.Reader, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil))
	return fmt.Sprintf("%0*d", n, x), err
}

type offered struct {
	ID   string `json:"id"`
	Link string `json:"link"` // opens this block's wallet
	URI  string `json:"uri"`  // opens any other
	PIN  string `json:"pin,omitempty"`
}

// newOffer keeps what a credential will say until its owner fetches it.
func (g *block) newOffer(r request, tx pgx.Tx, k kind, values map[string]any, subject []byte, pinned bool, life time.Duration) (o offered, err error) {
	if err := tx.QueryRow(r.Context(), `SELECT gen_random_uuid()::text`).Scan(&o.ID); err != nil {
		return o, err
	}
	code := rand.Text() + rand.Text()
	var pin []byte
	if pinned {
		if o.PIN, err = digits(6); err != nil {
			return o, err
		}
		pin = g.Fingerprint([]byte("pin:" + o.ID + o.PIN))
	}
	// The wallet asks for the offer by its address, which has the code in it too:
	// the database has no code that somebody could read there.
	if _, err := tx.Exec(r.Context(), `INSERT INTO offers (id, type, client, subject, code, pin, claims, expires_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		o.ID, k.Key, r.By.Actor, subject, hashed(code), pin, g.Seal(encode(values), "offer:"+o.ID), time.Now().Add(life)); err != nil {
		return o, err
	}
	at := url.QueryEscape(g.address + "/offers/" + code)
	o.Link, o.URI = g.address+"/app#/offer?credential_offer_uri="+at, "openid-credential-offer://?credential_offer_uri="+at
	return o, nil
}

func (g *block) offer(r request) (any, error) {
	var in struct {
		Type   string         `json:"type"`
		Claims map[string]any `json:"claims"`
	}
	if err := r.Read(&in); err != nil {
		return nil, err
	}
	k, err := g.kind(r.Context(), `key = $1 AND open AND NOT sign_in AND ('client:' || client = $2 OR $3)`, in.Type, r.By.Actor, !strings.HasPrefix(r.By.Actor, "client:"))
	if err != nil {
		return nil, err
	}
	for name, v := range in.Claims {
		if !slices.ContainsFunc(k.Claims, func(c claimKind) bool { return c.Name == name }) {
			return nil, invalid(name + " is not a claim of this type")
		}
		switch v := v.(type) {
		case bool, float64:
		case string:
			if !short(v, 1000) {
				return nil, invalid(name + " is empty or too long")
			}
		default:
			return nil, invalid(name + " is a text, a number or true or false")
		}
	}
	if len(in.Claims) != len(k.Claims) {
		return nil, invalid("a credential has a value for each claim of its type")
	}
	var o offered
	if err := g.InTx(r.Context(), func(tx pgx.Tx) (err error) {
		if o, err = g.newOffer(r, tx, k, in.Claims, nil, true, offerLife); err != nil {
			return err
		}
		return g.audit(r, tx, "credential.offer", o.ID, map[string]any{"type": k.Key})
	}); err != nil {
		return nil, err
	}
	return blockapi.Created(o), nil
}

type offerState struct {
	ID      string     `json:"id"`
	Type    string     `json:"type"`
	Status  string     `json:"status"`
	Made    time.Time  `json:"madeAt"`
	Fetched *time.Time `json:"issuedAt"`
	Revoked *time.Time `json:"revokedAt"`
}

func (g *block) showOffer(r request) (any, error) {
	rows, err := g.DB().Query(r.Context(), `SELECT id::text, type, CASE WHEN revoked_at IS NOT NULL THEN 'revoked' WHEN fetched_at IS NOT NULL THEN 'issued' WHEN expires_at < now() OR tries >= $3 THEN 'over' ELSE 'waiting' END, created_at, fetched_at, revoked_at
		FROM offers WHERE id = $1 AND (client = $2 OR $2 NOT LIKE 'client:%')`, blocksdk.ID(r.Param("id")), r.By.Actor, mostTries)
	if err != nil {
		return nil, err
	}
	o, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[offerState])
	if none(err) {
		err = missing("offer")
	}
	return o, err
}

const revoke = `WITH gone AS (UPDATE offers SET revoked_at = now(), claims = NULL, token = NULL WHERE revoked_at IS NULL AND `

func (g *block) revokeOffer(r request) (any, error) {
	if _, err := g.showOffer(r); err != nil {
		return nil, err
	}
	if err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(r.Context(), revoke+`id = $1 RETURNING id) UPDATE copies SET revoked = true WHERE offer_id IN (SELECT id FROM gone)`, blocksdk.ID(r.Param("id"))); err != nil {
			return err
		}
		return g.audit(r, tx, "credential.revoke", r.Param("id"), nil)
	}); err != nil {
		return nil, err
	}
	return g.showOffer(r)
}

// ---- For whoever signs in ----

func (g *block) subject(who *signin.Person) []byte {
	return g.Fingerprint([]byte("subject:" + who.Subject))
}

func (g *block) me(r request) (any, error) {
	who, err := g.people.Session(r.Request)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"signedIn": who != nil, "canSignIn": g.issuer != ""}
	if who != nil {
		out["name"] = who.Name
	}
	if out["types"], err = g.kinds(r.Context(), `open AND sign_in`); err != nil {
		return nil, err
	}
	out["demos"], err = g.askers(r.Context(), `open AND demo`)
	return out, err
}

// getOwn makes an offer of what the sign-in says of a person, for their wallet
// to fetch at once.
func (g *block) getOwn(r request, who *signin.Person) (any, error) {
	k, err := g.kind(r.Context(), `key = $1 AND open AND sign_in`, r.Param("key"))
	if err != nil {
		return nil, err
	}
	know := map[string]any{"family_name": who.Family, "given_name": who.Given, "birthdate": who.Born}
	if born, err := time.Parse(time.DateOnly, who.Born); err == nil {
		know["age_over_18"] = !born.AddDate(18, 0, 0).After(time.Now())
	}
	values := map[string]any{}
	for _, c := range k.Claims {
		v := know[c.Name]
		if v == nil || v == "" {
			return nil, conflict("NOT_KNOWN", "the sign-in does not say "+c.Name)
		}
		values[c.Name] = v
	}
	var o offered
	return &o, g.InTx(r.Context(), func(tx pgx.Tx) (err error) {
		o, err = g.newOffer(r, tx, k, values, g.subject(who), false, ownLife)
		return err
	})
}

// lost takes back everything that somebody fetched for themselves.
func (g *block) lost(r request, who *signin.Person) (any, error) {
	var n int
	if err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		if err := tx.QueryRow(r.Context(), revoke+`subject = $1 AND fetched_at IS NOT NULL RETURNING id), c AS (UPDATE copies SET revoked = true WHERE offer_id IN (SELECT id FROM gone)) SELECT count(*) FROM gone`, g.subject(who)).Scan(&n); err != nil {
			return err
		}
		return g.audit(r, tx, "credential.lost", "", map[string]any{"credentials": n})
	}); err != nil {
		return nil, err
	}
	return map[string]any{"revoked": n}, nil
}

// ---- OpenID for Verifiable Credential Issuance ----

func (g *block) issuerMetadata(r request) (any, error) {
	all, err := g.kinds(r.Context(), `open`)
	if err != nil {
		return nil, err
	}
	configurations := map[string]any{}
	for _, k := range all {
		claims := []any{}
		for _, c := range k.Claims {
			claims = append(claims, map[string]any{"path": []string{c.Name}, "display": display(c.Label, c.LabelEn)})
		}
		configurations[k.Key] = map[string]any{"format": vcFormat, "vct": g.vct(k.Key), "cryptographic_binding_methods_supported": []string{"jwk"}, "credential_signing_alg_values_supported": []string{"ES256"},
			"proof_types_supported": map[string]any{"jwt": map[string]any{"proof_signing_alg_values_supported": []string{"ES256"}}},
			"credential_metadata":   map[string]any{"display": display(k.Name, k.NameEn), "claims": claims}}
	}
	return map[string]any{"credential_issuer": g.address, "credential_endpoint": g.address + "/credential", "nonce_endpoint": g.address + "/nonce", "batch_credential_issuance": map[string]any{"batch_size": mostCopy},
		"display": []any{map[string]any{"name": g.name, "locale": "mn"}}, "credential_configurations_supported": configurations}, nil
}

func display(mn, en string) []any {
	out := []any{map[string]any{"name": mn, "locale": "mn"}}
	if en != "" {
		out = append(out, map[string]any{"name": en, "locale": "en"})
	}
	return out
}

func (g *block) serverMetadata(request) (any, error) {
	return map[string]any{"issuer": g.address, "token_endpoint": g.address + "/token", "grant_types_supported": []string{preAuth}, "response_types_supported": []string{},
		"token_endpoint_auth_methods_supported": []string{"none"}, "pre-authorized_grant_anonymous_access_supported": true}, nil
}

func (g *block) issuerKeys(r request) (any, error) {
	set, err := g.publicKeys(r.Context())
	return map[string]any{"issuer": g.address, "jwks": set}, err
}

// trust is who may issue what and ask for what, signed: a wallet looks it up
// before it takes or shows anything.
func (g *block) trust(r request) (any, error) {
	kinds, err := g.kinds(r.Context(), `true`)
	if err != nil {
		return nil, err
	}
	askers, err := g.askers(r.Context(), `open`)
	if err != nil {
		return nil, err
	}
	types := []any{}
	for _, k := range kinds {
		types = append(types, map[string]any{"vct": g.vct(k.Key), "key": k.Key, "name": k.Name, "nameEn": k.NameEn, "organization": k.Organization, "organizationEn": k.OrganizationEn, "claims": k.Claims})
	}
	now := time.Now()
	token, err := g.signed(r.Context(), "wallet-trust+jwt", map[string]any{"iss": g.address, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(), "types": types, "verifiers": askers})
	if err != nil {
		return nil, err
	}
	return said(r, "application/jwt", token)
}

func (g *block) typeMetadata(r request) (any, error) {
	k, err := g.kind(r.Context(), `key = $1`, r.Param("key"))
	if err != nil {
		return nil, err
	}
	claims := []any{}
	for _, c := range k.Claims {
		claims = append(claims, map[string]any{"path": []string{c.Name}, "display": labels(c.Label, c.LabelEn), "sd": "always"})
	}
	return map[string]any{"vct": g.vct(k.Key), "name": k.Name, "description": k.Organization, "display": labels(k.Name, k.NameEn), "claims": claims}, nil
}

func labels(mn, en string) []any {
	out := []any{map[string]any{"locale": "mn", "name": mn, "label": mn}}
	if en != "" {
		out = append(out, map[string]any{"locale": "en", "name": en, "label": en})
	}
	return out
}

// fetchOffer is the offer by the address that the link or the QR code has.
func (g *block) fetchOffer(r request) (any, error) {
	code := r.Param("id")
	var kind string
	var pinned bool
	err := g.DB().QueryRow(r.Context(), `SELECT type, pin IS NOT NULL FROM offers WHERE code = $1 AND fetched_at IS NULL AND revoked_at IS NULL AND expires_at > now() AND tries < $2`, hashed(code), mostTries).Scan(&kind, &pinned)
	if none(err) {
		return nil, missing("offer")
	}
	if err != nil {
		return nil, err
	}
	grant := map[string]any{"pre-authorized_code": code}
	if pinned {
		grant["tx_code"] = map[string]any{"input_mode": "numeric", "length": 6}
	}
	return map[string]any{"credential_issuer": g.address, "credential_configuration_ids": []string{kind}, "grants": map[string]any{preAuth: grant}}, nil
}

func (g *block) token(r request) (any, error) {
	if err := r.ParseForm(); err != nil {
		return refused(400, "invalid_request", "the body is a form")
	}
	f := r.PostForm
	if f.Get("grant_type") != preAuth {
		return refused(400, "unsupported_grant_type", "only the pre-authorized code is taken")
	}
	token := rand.Text() + rand.Text()
	out, code, about := any(nil), "invalid_grant", "the code is not known, was used or is over"
	err := g.InTx(r.Context(), func(tx pgx.Tx) error {
		var id, kind string
		var pin []byte
		err := tx.QueryRow(r.Context(), `SELECT id::text, type, pin FROM offers WHERE code = $1 AND token IS NULL AND fetched_at IS NULL AND revoked_at IS NULL AND expires_at > now() AND tries < $2 FOR UPDATE`,
			hashed(f.Get("pre-authorized_code")), mostTries).Scan(&id, &kind, &pin)
		if none(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if pin == nil && f.Get("tx_code") != "" {
			code, about = "invalid_request", "no transaction code is expected"
			return nil
		}
		if pin != nil && subtle.ConstantTimeCompare(pin, g.Fingerprint([]byte("pin:"+id+f.Get("tx_code")))) != 1 {
			about = "the transaction code is wrong"
			if f.Get("tx_code") == "" {
				code, about = "invalid_request", "the transaction code is missing"
				return nil
			}
			_, err := tx.Exec(r.Context(), `UPDATE offers SET tries = tries + 1 WHERE id = $1`, id)
			return err
		}
		if _, err := tx.Exec(r.Context(), `UPDATE offers SET token = $2, token_until = $3 WHERE id = $1`, id, hashed(token), time.Now().Add(tokenLife)); err != nil {
			return err
		}
		out = map[string]any{"access_token": token, "token_type": "Bearer", "expires_in": int(tokenLife / time.Second)}
		return nil
	})
	if err != nil || out != nil {
		return out, err
	}
	return refused(400, code, about)
}

func (g *block) nonce(r request) (any, error) {
	n := rand.Text()
	_, err := g.DB().Exec(r.Context(), `INSERT INTO nonces (nonce, expires_at) VALUES ($1, $2)`, hashed(n), time.Now().Add(nonceLife))
	return map[string]any{"c_nonce": n}, err
}

// holders are the keys that a wallet proves to have, each for a copy of its own.
func (g *block) holders(r request, proofs []string) ([]*jose.JSONWebKey, string, error) {
	var keys []*jose.JSONWebKey
	nonce, seen := "", map[string]bool{}
	for _, raw := range proofs {
		p, err := jwt.ParseSigned(raw, es256)
		if err != nil {
			return nil, "invalid_proof", nil //nolint:nilerr // it is the answer
		}
		h := p.Headers[0]
		var c struct {
			Audience jwt.Audience `json:"aud"`
			At       int64        `json:"iat"`
			Nonce    string       `json:"nonce"`
		}
		if h.ExtraHeaders[jose.HeaderType] != "openid4vci-proof+jwt" || h.JSONWebKey == nil || !h.JSONWebKey.IsPublic() || p.Claims(h.JSONWebKey.Key, &c) != nil || !c.Audience.Contains(g.address) {
			return nil, "invalid_proof", nil //nolint:nilerr // the wallet is told by the code, it is no failure of this server
		}
		if at := time.Unix(c.At, 0); time.Since(at) > nonceLife+clockSkew || time.Until(at) > clockSkew {
			return nil, "invalid_proof", nil
		}
		if c.Nonce == "" || nonce != "" && nonce != c.Nonce {
			return nil, "invalid_nonce", nil
		}
		t, err := thumbprint(h.JSONWebKey)
		if err != nil {
			return nil, "", err
		}
		if seen[t] {
			return nil, "invalid_proof", nil
		}
		nonce, seen[t] = c.Nonce, true
		keys = append(keys, &jose.JSONWebKey{Key: h.JSONWebKey.Key})
	}
	done, err := g.DB().Exec(r.Context(), `DELETE FROM nonces WHERE nonce = $1 AND expires_at > now()`, hashed(nonce))
	if err != nil {
		return nil, "", err
	}
	if done.RowsAffected() == 0 {
		return nil, "invalid_nonce", nil
	}
	return keys, "", nil
}

func (g *block) credential(r request) (any, error) {
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	noToken := func() (any, error) {
		r.W.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		return refused(401, "invalid_token", "the access token is not known or is over")
	}
	var known bool
	if err := g.DB().QueryRow(r.Context(), `SELECT EXISTS (SELECT FROM offers WHERE token = $1 AND token_until > now())`, hashed(token)).Scan(&known); err != nil {
		return nil, err
	}
	if !known {
		return noToken()
	}
	var in struct {
		Configuration string              `json:"credential_configuration_id"`
		Proofs        map[string][]string `json:"proofs"`
	}
	if err := r.ReadLoose(&in); err != nil {
		return refused(400, "invalid_credential_request", "the body cannot be read")
	}
	proofs := in.Proofs["jwt"]
	if len(in.Proofs) != 1 || len(proofs) == 0 || len(proofs) > mostCopy {
		return refused(400, "invalid_proof", fmt.Sprintf("1 to %d proofs of the kind jwt are needed", mostCopy))
	}
	keys, wrong, err := g.holders(r, proofs)
	if err != nil {
		return nil, err
	}
	if wrong != "" {
		return refused(400, wrong, "a proof is not good for this")
	}

	signer, err := g.signingKey(r.Context())
	if err != nil {
		return nil, err
	}
	out := []any{}
	problem := ""
	err = g.InTx(r.Context(), func(tx pgx.Tx) error {
		var id, client string
		var sealed []byte
		var k kind
		err := tx.QueryRow(r.Context(), `SELECT o.id::text, o.client, o.claims, t.key, t.claims, t.valid_days FROM offers o JOIN types t ON t.key = o.type
			WHERE o.token = $1 AND o.token_until > now() AND o.fetched_at IS NULL AND o.revoked_at IS NULL FOR UPDATE OF o`, hashed(token)).Scan(&id, &client, &sealed, &k.Key, &k.Claims, &k.ValidDays)
		if none(err) {
			problem = "token"
			return nil
		}
		if err != nil {
			return err
		}
		if in.Configuration != k.Key {
			problem = "unknown_credential_configuration"
			return nil
		}
		values := map[string]any{}
		if err := g.Unseal(sealed, "offer:"+id, &values); err != nil {
			return err
		}
		claims := []claim{}
		for _, c := range k.Claims {
			if v, ok := values[c.Name]; ok { // the type may have got another one since
				claims = append(claims, claim{c.Name, v})
			}
		}
		// Whole days: the exact moment would tell two copies of one person from others'.
		today := time.Now().UTC().Truncate(24 * time.Hour)
		until := today.AddDate(0, 0, k.ValidDays+1)
		list, places, err := place(r.Context(), tx, id, until, len(keys))
		if err != nil {
			return err
		}
		for i, key := range keys {
			vc, err := makeSDJWT(signer, map[string]any{"iss": g.address, "vct": g.vct(k.Key), "iat": today.Unix(), "exp": until.Unix(), "cnf": map[string]any{"jwk": key},
				"status": map[string]any{"status_list": map[string]any{"idx": places[i], "uri": fmt.Sprintf("%s/status/%d", g.address, list)}}}, claims)
			if err != nil {
				return err
			}
			out = append(out, map[string]string{"credential": vc})
		}
		if _, err := tx.Exec(r.Context(), `UPDATE offers SET fetched_at = now(), claims = NULL, token = NULL WHERE id = $1`, id); err != nil {
			return err
		}
		if err := blocksdk.Audit(r.Context(), tx, blocksdk.Entry{Actor: "wallet", Action: "credential.issue", Target: id, Detail: map[string]any{"type": k.Key, "copies": len(keys)}}); err != nil {
			return err
		}
		if of, ok := strings.CutPrefix(client, "client:"); ok {
			return g.Publish(r.Context(), tx, of, eventIssued, map[string]any{"offer": id, "type": k.Key})
		}
		return nil
	})
	switch {
	case err != nil:
		return nil, err
	case problem == "token":
		return noToken()
	case problem != "":
		return refused(http.StatusBadRequest, problem, "the token is for another credential")
	}
	return map[string]any{"credentials": out}, nil
}
