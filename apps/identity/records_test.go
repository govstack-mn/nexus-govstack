package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWhatTheProviderSaysIsKeptInTheRegistries(t *testing.T) {
	t.Setenv("INTEGRATION_ALLOW_PRIVATE_TARGETS", "1")
	w := newWorld(t)
	w.provider.who = &evidence{id: person, register: "АБ12345678", clan: "Боржигон", gerege: "42", nationality: "MNG",
		attributes: map[string]string{"name": "Сорил Иргэн", "given_name": "Иргэн", "family_name": "Сорил", "birthdate": "1990-05-17"}}
	waiting := func() (n int) {
		if err := w.i.DB().QueryRow(context.Background(), `SELECT count(*) FROM records`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	w.newJar().me()
	if waiting() != 0 {
		t.Fatal("kept without a registry to keep it in")
	}
	got := map[string]map[string]any{}
	down := true
	registry := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if down {
			rw.WriteHeader(503)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/data/people/latest/read" {
			if r.Header.Get("X-RegistriesBB-EncryptionKey") != "a-secret" || !strings.Contains(string(raw), person) {
				t.Errorf("asked with %s", raw)
			}
			if got["/data/people/latest/updateOrCreate"] == nil {
				rw.WriteHeader(404)
				return
			}
			_ = json.NewEncoder(rw).Encode(map[string]any{"content": got["/data/people/latest/updateOrCreate"]})
			return
		}
		var body struct {
			Query, Write struct{ Content map[string]any }
		}
		if err := json.Unmarshal(raw, &body); err != nil || r.Header.Get("Authorization") != "Bearer a-key" || body.Query.Content["Number"] != body.Write.Content["Number"] || len(body.Query.Content) != 1 {
			t.Errorf("sent %s", raw)
		}
		if (r.Header.Get("X-RegistriesBB-EncryptionKey") != "") != strings.HasPrefix(r.URL.Path, "/data/people/") {
			t.Errorf("the key of one registry is not for %s", r.URL.Path)
		}
		got[r.URL.Path] = body.Write.Content
	}))
	defer registry.Close()
	w.i.keeper = keeper{registry.URL, "a-key", "people", "organizations", "a-secret"}
	j := w.newJar()
	j.me()
	send := func() {
		if _, err := w.i.DB().Exec(context.Background(), `UPDATE records SET next_at = now()`); err != nil {
			t.Fatal(err)
		}
		if err := w.i.sendRecords(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	send()
	if waiting() != 1 {
		t.Fatal("it does not wait for a registry that is down")
	}
	down = false
	send()
	if waiting() != 0 {
		t.Error("what the registry has is still here")
	}
	who := got["/data/people/latest/updateOrCreate"]
	for field, want := range map[string]string{"Number": person, "RegisterNumber": "АБ12345678", "GeregeID": "42", "CommonNumber": person, "FamilyName": "Сорил", "Name": "Иргэн", "ClanName": "Боржигон", "Born": "1990-05-17", "Nationality": "MNG"} {
		if who[field] != want {
			t.Errorf("%s is %v", field, who[field])
		}
	}
	if _, there := who["Gender"]; there {
		t.Error("what the provider left out would be wiped")
	}
	of, _ := who["Organizations"].([]any)
	if len(of) != 1 || got["/data/organizations/latest/updateOrCreate"]["Number"] != "9000001" {
		t.Errorf("the organizations are %v and %v", of, got["/data/organizations/latest/updateOrCreate"])
	}
	page := j.my("/profile")
	for _, want := range []string{texts["mn"]["keptHere"], person, "АБ12345678", "Боржигон", "Сорил Иргэн", "Монгол Улс", "42", "Жишээ Софт ХХК", "9000001", "Захирал", "Админ", "Улсын бүртгэл"} {
		if !strings.Contains(page, want) {
			t.Errorf("the profile does not show %s", want)
		}
	}
	down = true
	if page := j.my("/profile"); !strings.Contains(page, texts["mn"]["profileDown"]) || !strings.Contains(page, "Сорил Иргэн") {
		t.Error("without the registry the page has to say so")
	}
	down = false
	if _, err := w.i.DB().Exec(context.Background(), `UPDATE sessions SET level = $1`, levelLow); err != nil {
		t.Fatal(err)
	}
	if page := j.my("/profile"); strings.Contains(page, person) || strings.Contains(page, "АБ12345678") || !strings.Contains(page, texts["mn"]["profilePartly"]) {
		t.Error("a weaker sign-in sees everything")
	}
}
