package main

import (
	"context"
	"regexp"
	"testing"
)

func TestEverybodyHasOneCommonNumber(t *testing.T) {
	if got := luhn("7992739871"); got != "3" {
		t.Errorf("the check digit is %s", got)
	}
	form := regexp.MustCompile(`^[1-9][0-9]{9}$`)
	for range 1000 {
		if n := newNumber(); !form.MatchString(n) || luhn(n[:9]) != n[9:] {
			t.Fatalf("%s is no number", n)
		}
	}
	w := newWorld(t)
	w.newJar().me()
	first := w.one(`SELECT number FROM people`)
	w.newJar().me()
	if again := w.one(`SELECT number FROM people`); again != first || !form.MatchString(first) {
		t.Errorf("%s became %s", first, again)
	}
	// Somebody who was here before there were numbers gets theirs at the next page.
	j := w.newJar()
	j.me()
	attributes := map[string]string{"name": "Сорил Иргэн"}
	w.exec(`UPDATE people SET number = NULL`)
	if err := w.i.numbered(context.Background(), w.one(`SELECT id::text FROM people`), attributes); err != nil || attributes[claimCommon] != w.one(`SELECT number FROM people`) {
		t.Errorf("%v %v", attributes, err)
	}
}
