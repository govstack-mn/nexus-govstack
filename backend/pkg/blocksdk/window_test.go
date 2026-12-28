package blocksdk

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/appsdk"
)

// signed believes tokens of the form x.{claims}.y.
type signed struct{}

func (signed) Verify(_ context.Context, token string) (appsdk.Caller, error) {
	if nonceOf(token) == "" {
		return appsdk.Caller{}, errors.New("no")
	}
	return appsdk.Caller{UserID: "u1", WorkspaceID: "w1", Roles: []string{"admin"}}, nil
}

func windowBlock(t *testing.T, platform string) *Block {
	t.Helper()
	t.Setenv("INTEGRATION_ALLOW_PRIVATE_TARGETS", "1")
	t.Setenv("ENVIRONMENT", "test")
	b := testBlock(t)
	t.Setenv(EnvAddress, "https://block.example.mn")
	var err error
	if b.window, err = windowFromEnv(platform); err != nil {
		t.Fatal(err)
	}
	b.people, b.host = signed{}, platform
	b.routes()
	return b
}

func with(b *Block, method, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	b.Router.ServeHTTP(rec, req)
	return rec
}

func cookieOf(t *testing.T, rec *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == name && c.MaxAge >= 0 {
			if !c.HttpOnly || !c.Secure {
				t.Errorf("%+v", c)
			}
			return c
		}
	}
	t.Fatalf("no cookie %s: %d %s", name, rec.Code, rec.Body)
	return nil
}

func TestPeopleSignInAtThePlatformInAWindow(t *testing.T) {
	var nonce, challenge string
	platform := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if r.URL.Path != "/oauth2/token" || r.FormValue("code") != "good" || r.FormValue("client_id") != "app_test" ||
			r.FormValue("redirect_uri") != "https://block.example.mn/callback" || base64.RawURLEncoding.EncodeToString(sum[:]) != challenge {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		claims, _ := json.Marshal(map[string]string{"nonce": nonce})
		Answer(w, http.StatusOK, map[string]string{"id_token": "x." + base64.RawURLEncoding.EncodeToString(claims) + ".y"})
	}))
	defer platform.Close()
	b := windowBlock(t, platform.URL)

	want(t, with(b, "POST", "/session"), http.StatusUnauthorized)
	begin := func(next string) (*http.Cookie, string) {
		rec := want(t, with(b, "GET", "/sign-in?next="+url.QueryEscape(next)), http.StatusSeeOther)
		to, err := url.Parse(rec.Header().Get("Location"))
		if err != nil || !strings.HasPrefix(to.String(), platform.URL+"/oauth2/auth?") {
			t.Fatal(to, err)
		}
		nonce, challenge = to.Query().Get("nonce"), to.Query().Get("code_challenge")
		return cookieOf(t, rec, cookieBegun), to.Query().Get("state")
	}
	c, state := begin("/web/?a=1#b")
	rec := want(t, with(b, "GET", "/callback?code=good&state="+state, c), http.StatusSeeOther)
	if to := rec.Header().Get("Location"); to != "/web/?a=1#b" {
		t.Error(to)
	}
	token := cookieOf(t, rec, "__Host-"+cookieToken)
	if token.SameSite != http.SameSiteStrictMode {
		t.Error("another site's request would carry it")
	}
	got := decode[map[string]string](t, want(t, with(b, "POST", "/session", token), http.StatusOK))["token"]
	want(t, call(b, "GET", "/admin/keys", got, ""), http.StatusOK)
	want(t, with(b, "GET", "/admin/keys", token), http.StatusUnauthorized) // the cookie alone opens nothing

	// Without its beginning, with another's, or refused by the platform, nobody is in.
	want(t, with(b, "GET", "/callback?code=good&state="+state), http.StatusForbidden)
	want(t, with(b, "GET", "/callback?code=good&state=other", c), http.StatusForbidden)
	want(t, with(b, "GET", "/callback?error=access_denied&state="+state, c), http.StatusForbidden)
	want(t, with(b, "GET", "/callback?code=bad&state="+state, c), http.StatusForbidden)
	c, state = begin("/")
	nonce = "of another"
	want(t, with(b, "GET", "/callback?code=good&state="+state, c), http.StatusForbidden)

	// It never leads to another site, and nobody frames it.
	for _, next := range []string{"https://evil.example", "//evil.example", `/\evil.example`, "evil", ""} {
		if ownPath(next) != "/" {
			t.Errorf("%q leads away", next)
		}
	}
	page := want(t, with(b, "GET", "/"), http.StatusOK)
	if !strings.Contains(page.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Error("it can be framed")
	}
	if config := with(b, "GET", "/config.json").Body.String(); !strings.Contains(config, `"/sign-in.js"`) {
		t.Error(config)
	}
	if script := with(b, "GET", "/sign-in.js").Body.String(); !strings.Contains(script, `hostOrigin: "`+platform.URL+`"`) {
		t.Error("the script does not name the platform")
	}
	if err := b.CheckOpenAPI(); err == nil || strings.Contains(err.Error(), "sign-in") || strings.Contains(err.Error(), "session") {
		t.Error(err)
	}
}

func TestAWindowNeedsItsAddressAndThePlatform(t *testing.T) {
	for address, platform := range map[string]string{"block.example.mn": "https://nexus.example.mn", "http://block.example.mn": "https://nexus.example.mn",
		"https://block.example.mn/path": "https://nexus.example.mn", "https://block.example.mn": ""} {
		t.Setenv(EnvAddress, address)
		if _, err := windowFromEnv(platform); err == nil {
			t.Errorf("%s with %q is taken", address, platform)
		}
	}
}
