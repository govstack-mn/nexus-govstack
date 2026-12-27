/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package blocksdk

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/govstack-mn/nexus-govstack/backend/internal/platform/netguard"
)

// selfSigned is a certificate as X-Road makes for its own use, in two files.
func selfSigned(t *testing.T, name string) (cert, key string, pair tls.Certificate) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	about := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, NotBefore: time.Now().Add(-time.Minute),
		NotAfter: time.Now().Add(time.Hour), DNSNames: []string{name}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}}
	der, err := x509.CreateCertificate(rand.Reader, about, about, k.Public(), k)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	cert, key = filepath.Join(t.TempDir(), name+".crt"), filepath.Join(t.TempDir(), name+".key")
	for path, b := range map[string]*pem.Block{cert: {Type: "CERTIFICATE", Bytes: der}, key: {Type: "PRIVATE KEY", Bytes: raw}} {
		if err := os.WriteFile(path, pem.EncodeToMemory(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if pair, err = tls.LoadX509KeyPair(cert, key); err != nil {
		t.Fatal(err)
	}
	return cert, key, pair
}

const (
	hospital = "MN/GOV/1001/clinic"
	stranger = "MN/GOV/2002/other"
)

// through is a request as the security server passes it on.
func through(b *Block, member string, more ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", "/things", nil)
	r.Header.Set(headerRoadClient, member)
	for n := 0; n < len(more); n += 2 {
		r.Header.Set(more[n], more[n+1])
	}
	rec := httptest.NewRecorder()
	b.FromMediator().ServeHTTP(rec, r)
	return rec
}

func TestAMemberIsWhoTheMediatorSays(t *testing.T) {
	b := testBlock(t)
	ctx := context.Background()
	want(t, through(b, hospital), 403)
	c, err := b.AddMember(ctx, "test", "The hospital", hospital, "read")
	if err != nil {
		t.Fatal(err)
	}
	if got := decode[map[string]string](t, want(t, through(b, hospital), 200)); got["client"] != "The hospital" {
		t.Errorf("came as %v", got)
	}
	want(t, through(b, stranger), 403)

	// The key of another system that comes along does not make it that one.
	_, key := keyFor(t, b, "read")
	want(t, through(b, stranger, "Authorization", "Bearer "+key), 403)

	// On the ordinary port the header is only something that somebody wrote.
	r := httptest.NewRequest("GET", "/things", nil)
	r.Header.Set(headerRoadClient, hospital)
	r.Header.Set(headerMediator, hospital)
	rec := httptest.NewRecorder()
	b.Router.ServeHTTP(rec, r)
	want(t, rec, 401)

	for _, bad := range []string{"", "MN/GOV/1001", "MN/GOV/1001/clinic/more", "MN//1001/clinic", "MN/GOV/1001/a%2Fb", "MN/GOV/1001/%zz", "MN/GOV/1001/a%0Ab"} {
		want(t, through(b, bad), 400)
	}

	// One subsystem is one client, and may be registered again once it was revoked.
	if _, err := b.AddMember(ctx, "test", "Again", hospital, "read"); err == nil {
		t.Error("the same member was registered twice")
	}
	if found, err := b.revokeClient(ctx, "test", c.ID, ""); err != nil || !found {
		t.Fatal(found, err)
	}
	want(t, through(b, hospital), 403)
	if _, err := b.AddMember(ctx, "test", "Again", hospital, PermWebhooks); err != nil {
		t.Fatal(err)
	}
	want(t, through(b, hospital), 403) // without the permission
}

// TestTwoBlocksThroughASecurityServer sends a call the whole way: the block of
// one organization, a stand-in for X-Road, the block of another.
func TestTwoBlocksThroughASecurityServer(t *testing.T) {
	t.Setenv(netguard.AllowPrivateEnv, "1")
	roadCert, _, road := selfSigned(t, "ss.example.mn")
	providerCert, providerKey, _ := selfSigned(t, "registries.example.mn")
	consumerCert, consumerKey, _ := selfSigned(t, "clinic.example.mn")
	_, _, impostor := selfSigned(t, "ss.example.mn")

	t.Setenv(EnvMediatorPeer, roadCert)
	t.Setenv(EnvMediatorCert, providerCert)
	t.Setenv(EnvMediatorKey, providerKey)
	t.Setenv(EnvMediatorPort, "8443")
	provider := testBlock(t)
	if _, err := provider.AddMember(context.Background(), "test", "The hospital", hospital, "read"); err != nil {
		t.Fatal(err)
	}
	door := httptest.NewUnstartedServer(provider.FromMediator())
	door.TLS = provider.mediator.tlsForPeer()
	door.StartTLS()
	defer door.Close()

	pool := x509.NewCertPool()
	pool.AddCert(provider.mediator.own.Leaf)
	onward := func(certs ...tls.Certificate) *http.Client {
		return &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: pool, Certificates: certs}}}
	}
	for name, c := range map[string]*http.Client{"no certificate": onward(), "another's certificate": onward(impostor)} {
		if res, err := c.Get(door.URL + "/things"); err == nil {
			_ = res.Body.Close()
			t.Errorf("%s was let in", name)
		}
	}

	// X-Road takes only the certificates it was given, and passes the call on.
	clinic, err := os.ReadFile(consumerCert)
	if err != nil {
		t.Fatal(err)
	}
	known := x509.NewCertPool()
	known.AppendCertsFromPEM(clinic)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, ok := strings.CutPrefix(r.URL.Path, "/r1/MN/GOV/3003/registries/things")
		if !ok {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		req, _ := http.NewRequestWithContext(r.Context(), r.Method, door.URL+path, nil)
		req.Header = r.Header.Clone()
		res, err := onward(road).Do(req)
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = res.Body.Close() }()
		w.WriteHeader(res.StatusCode)
		_, _ = io.Copy(w, res.Body)
	}))
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{road}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: known}
	server.StartTLS()
	defer server.Close()

	t.Setenv(EnvMediatorCert, consumerCert)
	t.Setenv(EnvMediatorKey, consumerKey)
	t.Setenv(EnvMediatorPort, "")
	t.Setenv(EnvMediatorURL, server.URL)
	consumer := testBlock(t)
	ask := func(member string) (int, string) {
		req, _ := http.NewRequest("GET", server.URL+"/r1/MN/GOV/3003/registries/things/things", nil)
		req.Header.Set(headerRoadClient, member)
		res, err := consumer.HTTP().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(body)
	}
	if code, body := ask(hospital); code != 200 || !strings.Contains(body, "The hospital") {
		t.Errorf("answered %d %s", code, body)
	}
	if code, _ := ask(stranger); code != 403 {
		t.Errorf("a stranger was answered %d", code)
	}
	// Another address neither sees the block's certificate nor is trusted by this one.
	if res, err := consumer.HTTP().Get(door.URL); err == nil {
		_ = res.Body.Close()
		t.Error("the security server's certificate opened another address")
	}
}

func TestTheMediatorIsSetWhole(t *testing.T) {
	cert, key, _ := selfSigned(t, "ss.example.mn")
	for name, env := range map[string][5]string{
		"a port alone":      {"", "", "", "8443", ""},
		"no key":            {cert, cert, "", "8443", ""},
		"neither direction": {cert, cert, key, "", ""},
		"plain HTTP":        {cert, cert, key, "", "http://ss.example.mn"},
		"a path":            {cert, cert, key, "", "https://ss.example.mn/r1"},
		"not a certificate": {key, cert, key, "8443", ""},
	} {
		for n, v := range []string{EnvMediatorPeer, EnvMediatorCert, EnvMediatorKey, EnvMediatorPort, EnvMediatorURL} {
			t.Setenv(v, env[n])
		}
		if _, err := mediatorFromEnv(); err == nil {
			t.Errorf("%s was taken", name)
		}
	}
}
