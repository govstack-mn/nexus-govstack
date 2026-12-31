package main

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/blocksdk/blocktest"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/catalog"
)

func TestTheManifestIsValid(t *testing.T) {
	raw, err := os.ReadFile("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m catalog.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if err := catalog.ValidateManifest(m, "1.0.0"); err != nil {
		t.Fatal(err)
	}
	if m.ID != options().ID {
		t.Errorf("the manifest is of %s and the block is %s", m.ID, options().ID)
	}
}

const two = `[{"host":"a.example.mn","name":"A","open":true},{"host":"b.example.mn","name":"B","risk":"Nobody is asked who they are"}]`

func gate(t *testing.T) blocktest.Block {
	t.Helper()
	doors, err := readDoors(two)
	if err != nil {
		t.Fatal(err)
	}
	return blocktest.New(t, options(), func(b *blocksdk.Block) { setup(b, doors) })
}

func TestTheDocumentDescribesTheRoutes(t *testing.T) {
	if err := gate(t).CheckOpenAPI(); err != nil {
		t.Error(err)
	}
}

func TestDoorsOpenAndClose(t *testing.T) {
	b := gate(t)
	_, key := b.Key(permManage)
	is := func(host string, status int) {
		t.Helper()
		b.Do(status, "GET", "/open/"+host, "", "")
	}
	// As they were set up, until somebody changes them; one that is not there is closed.
	is("a.example.mn", 204)
	is("b.example.mn", 403)
	is("c.example.mn", 403)

	b.Do(401, "GET", "/v1/doors", "", "")
	b.Do(401, "PUT", "/v1/doors/b.example.mn", "", `{"open":true,"note":"x"}`)
	b.Do(400, "PUT", "/v1/doors/b.example.mn", key, `{"open":true}`)
	b.Do(400, "PUT", "/v1/doors/b.example.mn", key, `{"note":"x"}`)
	b.Do(404, "PUT", "/v1/doors/c.example.mn", key, `{"open":true,"note":"x"}`)
	is("b.example.mn", 403)

	b.Do(204, "PUT", "/v1/doors/b.example.mn", key, `{"open":true,"note":"A week of trials"}`)
	b.Do(204, "PUT", "/v1/doors/a.example.mn", key, `{"open":false,"note":"An attack"}`)
	is("b.example.mn", 204)
	is("a.example.mn", 403)

	var all struct{ Doors []Door }
	if err := json.Unmarshal(b.Do(200, "GET", "/v1/doors", key, "").Body.Bytes(), &all); err != nil {
		t.Fatal(err)
	}
	if len(all.Doors) != 2 || all.Doors[0].Open || all.Doors[0].Note != "An attack" || all.Doors[1].ChangedAt == nil || all.Doors[1].Risk == "" {
		t.Errorf("%+v", all.Doors)
	}
	var n int
	if err := b.DB().QueryRow(t.Context(), `SELECT count(*) FROM block_audit WHERE action IN ('door.open', 'door.close') AND detail->>'note' <> ''`).Scan(&n); err != nil || n != 2 {
		t.Errorf("%d of 2 changes are in the audit log: %v", n, err)
	}
}

func TestDoorsAreReadStrictly(t *testing.T) {
	for _, bad := range []string{``, `[]`, `[{"host":"a.mn"}]`, `[{"host":"A b","name":"x"}]`, `[{"host":"a.mn","name":"x","opened":true}]`, `[{"host":"a.mn","name":"x"},{"host":"a.mn","name":"y"}]`} {
		if _, err := readDoors(bad); err == nil {
			t.Errorf("%s is taken", bad)
		}
	}
}
