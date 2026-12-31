package main

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/jackc/pgx/v5"
)

// Credentials are SD-JWT VCs signed with ES256: each claim is in the signed part
// only as a digest, so that the person can leave out what they do not show.

const (
	vcFormat = "dc+sd-jwt"
	// clockSkew is how far the clock of somebody's phone may be off.
	clockSkew = 2 * time.Minute
)

var es256 = []jose.SignatureAlgorithm{jose.ES256}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func digest(s string) string { h := sha256.Sum256([]byte(s)); return b64(h[:]) }

func thumbprint(k *jose.JSONWebKey) (string, error) {
	t, err := k.Thumbprint(crypto.SHA256)
	return b64(t), err
}

// signingKey is what the block signs with now. The first time it is made.
func (g *block) signingKey(ctx context.Context) (*jose.JSONWebKey, error) {
	const newest = `SELECT id, private FROM keys WHERE retired_at IS NULL ORDER BY created_at DESC, id LIMIT 1`
	var id string
	var sealed []byte
	err := g.DB().QueryRow(ctx, newest).Scan(&id, &sealed)
	if none(err) {
		if err = g.makeKey(ctx); err == nil {
			err = g.DB().QueryRow(ctx, newest).Scan(&id, &sealed)
		}
	}
	if err != nil {
		return nil, err
	}
	raw, err := g.Open(sealed, "key:"+id)
	if err != nil {
		return nil, err
	}
	k := &jose.JSONWebKey{}
	return k, k.UnmarshalJSON(raw)
}

func (g *block) makeKey(ctx context.Context) error {
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	k := jose.JSONWebKey{Key: private, Algorithm: string(jose.ES256), Use: "sig"}
	if k.KeyID, err = thumbprint(&k); err != nil {
		return err
	}
	return g.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `LOCK TABLE keys`); err != nil { // two copies of the block start at once
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO keys (id, public, private) SELECT $1, $2, $3 WHERE NOT EXISTS (SELECT FROM keys WHERE retired_at IS NULL)`, k.KeyID, k.Public(), g.Seal(encode(k), "key:"+k.KeyID))
		return err
	})
}

// publicKeys are those that anything the block signed can be checked with.
func (g *block) publicKeys(ctx context.Context) (jose.JSONWebKeySet, error) {
	set := jose.JSONWebKeySet{}
	if _, err := g.signingKey(ctx); err != nil { // there is one
		return set, err
	}
	rows, err := g.DB().Query(ctx, `SELECT public FROM keys ORDER BY created_at DESC, id`)
	if err != nil {
		return set, err
	}
	set.Keys, err = pgx.CollectRows(rows, pgx.RowTo[jose.JSONWebKey])
	return set, err
}

// signed is a JWT of a kind from the block.
func (g *block) signed(ctx context.Context, kind string, claims any) (string, error) {
	k, err := g.signingKey(ctx)
	if err != nil {
		return "", err
	}
	return sign(k, kind, claims)
}

func sign(k *jose.JSONWebKey, kind string, claims any) (string, error) {
	s, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: k}, (&jose.SignerOptions{}).WithType(jose.ContentType(kind)))
	if err != nil {
		return "", err
	}
	return jwt.Signed(s).Claims(claims).Serialize()
}

type claim struct {
	Name  string
	Value any
}

// makeSDJWT is a credential of which each claim can be shown or left out.
func makeSDJWT(k *jose.JSONWebKey, plain map[string]any, claims []claim) (string, error) {
	digests, shown := []string{}, ""
	for _, c := range claims {
		salt := make([]byte, 16)
		if _, err := rand.Read(salt); err != nil {
			return "", err
		}
		d := b64(encode([]any{b64(salt), c.Name, c.Value}))
		digests, shown = append(digests, digest(d)), shown+d+"~"
	}
	slices.Sort(digests) // their order says nothing
	plain["_sd"], plain["_sd_alg"] = digests, "sha-256"
	token, err := sign(k, vcFormat, plain)
	return token + "~" + shown, err
}

// credentialClaims are the ones that are in the signed part as they are.
type credentialClaims struct {
	Issuer string   `json:"iss"`
	Type   string   `json:"vct"`
	Until  int64    `json:"exp"`
	SD     []string `json:"_sd"`
	Alg    string   `json:"_sd_alg"`
	Holder struct {
		Key *jose.JSONWebKey `json:"jwk"`
	} `json:"cnf"`
	Status struct {
		List struct {
			Place int    `json:"idx"`
			URI   string `json:"uri"`
		} `json:"status_list"`
	} `json:"status"`
}

// presented is a credential that somebody showed, checked.
type presented struct {
	credentialClaims
	Claims map[string]any
	holder string
}

// Pseudonym is the thumbprint of the key that this copy is bound to. A wallet
// shows one copy to one verifier only, so it is the same there each time.
func (p *presented) Pseudonym() string { return p.holder }

// check goes through what was shown: signed by the block, not over, in the hands
// of whom it was issued to, and shown for this very request.
//
// An error that is notGood is of what was shown, any other of the block.
func (g *block) check(ctx context.Context, raw, audience, nonce string) (*presented, error) {
	end := strings.LastIndexByte(raw, '~')
	if end < 0 || end == len(raw)-1 {
		return nil, notGood("there is no proof of who holds the credential")
	}
	parts, proof := strings.Split(raw[:end], "~"), raw[end+1:]
	keys, err := g.publicKeys(ctx)
	if err != nil {
		return nil, err
	}
	p := &presented{Claims: map[string]any{}}
	token, err := jwt.ParseSigned(parts[0], es256)
	if err != nil || token.Headers[0].ExtraHeaders[jose.HeaderType] != vcFormat || token.Claims(keys, &p.credentialClaims) != nil {
		return nil, notGood("the credential is not signed by a trusted issuer")
	}
	now := time.Now()
	if p.Issuer != g.address || p.Alg != "sha-256" || p.Holder.Key == nil {
		return nil, notGood("the credential is not one of a trusted issuer")
	}
	if now.Unix() >= p.Until {
		return nil, notGood("the credential is over")
	}
	for _, d := range parts[1:] {
		var one []json.RawMessage
		var name string
		var value any
		plain, err := base64.RawURLEncoding.DecodeString(d)
		if err != nil || !slices.Contains(p.SD, digest(d)) || json.Unmarshal(plain, &one) != nil || len(one) != 3 || json.Unmarshal(one[1], &name) != nil || json.Unmarshal(one[2], &value) != nil {
			return nil, notGood("something was shown that is not in the credential")
		}
		if _, twice := p.Claims[name]; twice {
			return nil, notGood("something was shown twice")
		}
		p.Claims[name] = value
	}
	var bound struct {
		Audience string `json:"aud"`
		Nonce    string `json:"nonce"`
		At       int64  `json:"iat"`
		Hash     string `json:"sd_hash"`
	}
	kb, err := jwt.ParseSigned(proof, es256)
	if err != nil || kb.Headers[0].ExtraHeaders[jose.HeaderType] != "kb+jwt" || kb.Claims(p.Holder.Key.Key, &bound) != nil {
		return nil, notGood("it was not shown by whom the credential was issued to")
	}
	if at := time.Unix(bound.At, 0); bound.Audience != audience || bound.Nonce != nonce || bound.Hash != digest(raw[:end+1]) || at.After(now.Add(clockSkew)) || at.Before(now.Add(-requestLife-clockSkew)) {
		return nil, notGood("it was shown for something else")
	}
	if p.holder, err = thumbprint(p.Holder.Key); err != nil {
		return nil, err
	}
	var ok bool
	if err := g.DB().QueryRow(ctx, `SELECT EXISTS (SELECT FROM copies WHERE $1 = $4 || list AND place = $2 AND NOT revoked AND expires_at > $3)`,
		p.Status.List.URI, p.Status.List.Place, now, g.address+"/status/").Scan(&ok); err != nil {
		return nil, err
	}
	if !ok {
		return nil, notGood("the credential was revoked")
	}
	return p, nil
}

// notGood says what is wrong with something that was shown.
type notGood string

func (e notGood) Error() string { return string(e) }

// ---- What is revoked ----

const listSize = 1 << 17 // places in one list: whoever asks for it says nothing of which one they look at

// place gives n copies of an offer each a place at random.
func place(ctx context.Context, tx pgx.Tx, offer string, until time.Time, n int) (list int, places []int, err error) {
	// One at a time: the list has to be the same for all of them.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('wallet copies'))`); err != nil {
		return 0, nil, err
	}
	var used int
	if err := tx.QueryRow(ctx, `SELECT coalesce(max(list), 1), count(*) FILTER (WHERE list = (SELECT max(list) FROM copies)) FROM copies`).Scan(&list, &used); err != nil {
		return 0, nil, err
	}
	if used > listSize/2 {
		list++
	}
	for len(places) < n {
		b := make([]byte, 4)
		if _, err := rand.Read(b); err != nil {
			return 0, nil, err
		}
		at := (int(b[0])<<16 | int(b[1])<<8 | int(b[2])) % listSize
		done, err := tx.Exec(ctx, `INSERT INTO copies (list, place, offer_id, expires_at) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, list, at, offer, until)
		if err != nil {
			return 0, nil, err
		}
		if done.RowsAffected() == 1 {
			places = append(places, at)
		}
	}
	return list, places, nil
}

// statusList is a Token Status List: one bit for each credential.
func (g *block) statusList(r request) (any, error) {
	list := r.Param("list")
	rows, err := g.DB().Query(r.Context(), `SELECT place, revoked FROM copies WHERE list::text = $1`, list)
	if err != nil {
		return nil, err
	}
	bits, found := make([]byte, listSize/8), false
	var at int
	var gone bool
	if _, err := pgx.ForEachRow(rows, []any{&at, &gone}, func() error {
		found = true
		if gone {
			bits[at/8] |= 1 << (at % 8)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if !found {
		return nil, missing("list")
	}
	var packed bytes.Buffer
	z := zlib.NewWriter(&packed)
	_, _ = z.Write(bits)
	_ = z.Close()
	now := time.Now()
	token, err := g.signed(r.Context(), "statuslist+jwt", map[string]any{"iss": g.address, "sub": g.address + "/status/" + list, "iat": now.Unix(), "exp": now.Add(24 * time.Hour).Unix(), "ttl": 300,
		"status_list": map[string]any{"bits": 1, "lst": b64(packed.Bytes())}})
	if err != nil {
		return nil, err
	}
	r.W.Header().Set("Cache-Control", "public, max-age=300")
	return said(r, "application/statuslist+jwt", token)
}

// said answers a token as it is.
func said(r request, kind, token string) (any, error) {
	r.W.Header().Set("Content-Type", kind)
	_, _ = r.W.Write([]byte(token))
	return blockapi.Sent{}, nil
}
