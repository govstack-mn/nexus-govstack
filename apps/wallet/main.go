// Command wallet is the Wallet building block: organizations issue digital
// credentials, people keep them on their own device and show from them what
// they choose, and organizations check what was shown. README.en.md says how
// to run it.
package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blockapi"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/signin"
	"github.com/jackc/pgx/v5"
)

//go:embed migrations/*.sql
var migrations embed.FS

//go:embed web
var web embed.FS

//go:embed app
var app embed.FS

//go:embed openapi.json
var openAPI []byte

const (
	permIssue  = "wallet.issue"  // offers credentials of the types that are its own
	permVerify = "wallet.verify" // asks for credentials as the verifiers that are its own
	permAll    = "wallet.all"    // says who may issue and verify what

	eventIssued = "credential.issued"
	eventShown  = "presentation.answered"
)

func options() blocksdk.Options {
	sql, _ := fs.Sub(migrations, "migrations")
	tab, _ := fs.Sub(web, "web")
	return blocksdk.Options{
		ID:          "mn.gerege.wallet",
		Permissions: []string{permIssue, permVerify, permAll},
		Events:      []string{eventIssued, eventShown},
		Migrations:  sql,
		Shared:      blockapi.Tables(),
		OpenAPI:     openAPI,
		Web:         tab,
	}
}

type (
	request = blockapi.Request
	problem = blockapi.Problem
)

var (
	invalid  = blockapi.Invalid
	conflict = blockapi.Conflict
	missing  = blockapi.Missing
	encode   = blockapi.Encode
	hashed   = signin.Hashed
)

func none(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

type config struct {
	address string // at which people and other wallets reach the block
	name    string // what the page calls itself
	logo    string
	trial   bool // the page says that nothing on it is real yet

	issuer, clientID, clientSecret string // where people sign in
}

func configFromEnv(env func(string) string) (config, error) {
	c := config{address: strings.TrimRight(env("WALLET_ADDRESS"), "/"), name: env("WALLET_NAME"), logo: env("WALLET_LOGO"), trial: env("WALLET_TRIAL") == "true",
		issuer: strings.TrimRight(env("WALLET_SIGNIN_ISSUER"), "/"), clientID: env("WALLET_SIGNIN_CLIENT_ID"), clientSecret: env("WALLET_SIGNIN_CLIENT_SECRET")}
	if c.name == "" {
		c.name = "Цахим хэтэвч"
	}
	if !signin.WebAddress(c.address) {
		return c, errors.New("WALLET_ADDRESS is the https address at which people reach the block")
	}
	if c.issuer != "" && (!signin.WebAddress(c.issuer) || c.clientID == "" || c.clientSecret == "") {
		return c, errors.New("WALLET_SIGNIN_ISSUER is an https address and needs WALLET_SIGNIN_CLIENT_ID and WALLET_SIGNIN_CLIENT_SECRET")
	}
	return c, nil
}

type block struct {
	blockapi.API
	config
	people *signin.Site
}

func main() {
	c, err := configFromEnv(os.Getenv)
	if err != nil {
		slog.Error("wallet cannot start", "error", err)
		os.Exit(1)
	}
	blocksdk.Main(options(), func(b *blocksdk.Block) { setup(b, c) })
}

// placeAt is a place on the page that somebody comes back to after signing in.
var placeAt = regexp.MustCompile(`^(get|lost)$`)

func setup(b *blocksdk.Block, c config) *block {
	g := &block{API: blockapi.API{Block: b, PersonHeader: "X-Wallet-Person"}, config: c}
	g.people = &signin.Site{API: g.API, Address: c.address, Home: "/app", Name: "wallet", Header: "X-Wallet-Page", Scope: "openid profile", Claims: []string{"name", "given_name", "family_name", "birthdate"},
		Places: placeAt, Issuer: c.issuer, ClientID: c.clientID, ClientSecret: c.clientSecret}
	r := b.Router

	// Who may issue and ask for what.
	r.Get("/v1/types", g.Route(permAll, g.listTypes))
	r.Put("/v1/types/{key}", g.Route(permAll, g.saveType))
	r.Get("/v1/verifiers", g.Route(permAll, g.listVerifiers))
	r.Put("/v1/verifiers/{key}", g.Route(permAll, g.saveVerifier))
	r.Get("/v1/report", g.Route(permAll, g.report))
	// An organization's system.
	r.Post("/v1/offers", g.Route(permIssue, g.offer))
	r.Get("/v1/offers/{id}", g.Route(permIssue, g.showOffer))
	r.Post("/v1/offers/{id}/revoke", g.Route(permIssue, g.revokeOffer))
	r.Post("/v1/requests", g.Route(permVerify, g.ask))
	r.Get("/v1/requests/{id}", g.Route(permVerify, g.answerOf))

	// OpenID for Verifiable Credential Issuance 1.0, for any wallet.
	g.public("GET", "/.well-known/openid-credential-issuer", g.issuerMetadata)
	g.public("GET", "/.well-known/oauth-authorization-server", g.serverMetadata)
	g.public("GET", "/.well-known/jwt-vc-issuer", g.issuerKeys)
	g.public("GET", "/.well-known/wallet-trust", g.trust)
	g.public("GET", "/types/{key}", g.typeMetadata)
	g.public("GET", "/offers/{id}", g.fetchOffer)
	g.public("POST", "/token", g.token)
	g.public("POST", "/nonce", g.nonce)
	g.public("POST", "/credential", g.credential)
	g.public("GET", "/status/{list}", g.statusList)
	// OpenID for Verifiable Presentations 1.0.
	g.public("GET", "/requests/{id}", g.requestObject)
	g.public("POST", "/requests/{id}", g.requestObject)
	g.public("POST", "/responses/{id}", g.respond)

	files, _ := fs.Sub(app, "app")
	r.Get("/app", signin.Page(files, "app.html", c.name, c.logo, c.trial))
	r.Get("/app/files/{file}", signin.Files(files, "/app/files/"))
	r.Get("/app/sign-in", g.people.Open(g.people.Start))
	r.Get("/app/callback", g.people.Open(g.people.Finish))
	r.Post("/app/sign-out", g.people.Personal(func(q request, _ *signin.Person) (any, error) { return g.people.Out(q) }))
	r.Get("/app/me", g.people.Open(g.me))
	r.Post("/app/get/{key}", g.people.Personal(g.getOwn))
	r.Post("/app/lost", g.people.Personal(g.lost))
	r.Post("/app/try/{key}", g.people.Open(g.try))
	r.Get("/app/tried/{id}", g.people.Open(g.tried))

	b.Every("sessions", time.Hour, g.people.Sweep)
	b.Every("forget", 10*time.Minute, g.forget)
	return g
}

// public is an address of the standards: any wallet may use it, from any page.
func (g *block) public(method, path string, h blockapi.Handler) {
	serve := g.people.Open(h)
	open := func(w http.ResponseWriter) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
	}
	g.Router.MethodFunc(method, path, func(w http.ResponseWriter, r *http.Request) { open(w); serve(w, r) })
	if method == http.MethodPost {
		g.Router.Options(path, func(w http.ResponseWriter, _ *http.Request) {
			open(w)
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
			w.WriteHeader(http.StatusNoContent)
		})
	}
}

// refused is an error as OAuth 2.0 writes it.
func refused(status int, code, about string) (any, error) {
	return blockapi.Status{Code: status, Body: map[string]string{"error": code, "error_description": about}}, nil
}

// forget deletes what nobody needs any more.
func (g *block) forget(ctx context.Context) error {
	for _, sql := range []string{
		`DELETE FROM nonces WHERE expires_at < now()`,
		`UPDATE offers SET claims = NULL, token = NULL WHERE expires_at < now() - interval '10 minutes' AND (claims IS NOT NULL OR token IS NOT NULL)`,
		`DELETE FROM offers o WHERE fetched_at IS NULL AND expires_at < now() - interval '7 days'`,
		`DELETE FROM copies WHERE expires_at < now() - interval '1 day'`,
		`DELETE FROM offers o WHERE fetched_at < now() - interval '1 day' AND NOT EXISTS (SELECT FROM copies c WHERE c.offer_id = o.id)`,
		`UPDATE requests SET result = NULL WHERE result IS NOT NULL AND answered_at < now() - interval '1 hour'`,
		`DELETE FROM requests WHERE created_at < now() - interval '30 days'`,
	} {
		if _, err := g.DB().Exec(ctx, sql); err != nil {
			return err
		}
	}
	return nil
}
