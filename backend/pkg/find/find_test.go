/*
 * Gerege Nexus
 * Copyright (c) 2026 Gerege Systems Development Team, Gerege Nomadica Foundation
 * SPDX-License-Identifier: Apache-2.0
 */

package find_test

import (
	_ "embed"
	"encoding/json"
	"strings"
	"testing"

	"github.com/govstack-mn/nexus-govstack/backend/internal/testutil"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/find"
	"github.com/govstack-mn/nexus-govstack/backend/pkg/nexus"
)

//go:embed same.json
var same []byte

// Go and SQL agree on every example, and on the spelling itself.
func TestSame(t *testing.T) {
	var examples [][3]any
	if err := json.Unmarshal(same, &examples); err != nil {
		t.Fatal(err)
	}
	ctx := nexus.WithoutWorkspace(t.Context())
	db := testutil.AppPool(t)
	for _, e := range examples {
		text, typed, want := e[0].(string), e[1].(string), e[2].(bool)
		words := find.Words(typed)
		if got := find.Match(words, text); got != want {
			t.Errorf("Go: %q in %q: %v (%q, %q)", typed, text, got, words, find.Fold(text))
		}
		var folded string
		var got bool
		if err := db.QueryRow(ctx, `SELECT `+find.SQL("$1::text")+`, `+find.Where("$1::text", "$2"), text, words).Scan(&folded, &got); err != nil {
			t.Fatal(err)
		}
		if got != want || folded != find.Fold(text) {
			t.Errorf("SQL: %q in %q: %v; folded %q, Go %q", typed, text, got, folded, find.Fold(text))
		}
	}
	var none bool
	if err := db.QueryRow(ctx, `SELECT `+find.Where("NULL::text", "$1"), find.Words("Бат")).Scan(&none); err != nil || none {
		t.Errorf("a text that is not there was found (%v)", err)
	}
	// Every capital is folded as its small letter, also where lower() does not know Cyrillic.
	const all = "абвгдеёжзийклмноөпрстуүфхцчшщъыьэюя"
	var upper string
	if err := db.QueryRow(ctx, `SELECT `+find.SQL(`$1::text COLLATE "C"`), strings.ToUpper(all)).Scan(&upper); err != nil || upper != find.Fold(all) {
		t.Errorf("capitals: %q, want %q (%v)", upper, find.Fold(all), err)
	}
}
