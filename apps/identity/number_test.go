package main

import (
	"context"
	"regexp"
	"strings"
	"testing"
)

func TestTheCommonNumber(t *testing.T) {
	if got := luhn("7992739871"); got != "3" {
		t.Errorf("the check digit is %s", got)
	}
	form := regexp.MustCompile(`^[1-9][0-9]{12}$`)
	for range 1000 {
		if n := newNumber(); !form.MatchString(n) || !isGiven(n) {
			t.Fatalf("%s is no number", n)
		}
	}
	w := newWorld(t)
	number := func() string {
		attributes := map[string]string{"name": "Сорил", claimCommon: "1234567897"} // as it was kept before
		if err := w.i.numbered(context.Background(), w.one(`SELECT id::text FROM people`), attributes); err != nil {
			t.Fatal(err)
		}
		return attributes[claimCommon]
	}
	signIn := func(nationality string) {
		w.provider.who = &evidence{id: person, nationality: nationality, attributes: map[string]string{"name": "Сорил Иргэн"}}
		w.newJar().me()
	}
	signIn("")
	if n := number(); n != "" {
		t.Errorf("nobody knows whose %s is", n)
	}
	signIn("UTO")
	first := number()
	signIn("UTO")
	if again := number(); again != first || !form.MatchString(first) {
		t.Errorf("a foreigner's %s became %s", first, again)
	}
	j := w.newJar()
	j.me()
	if page := j.my("/profile"); !strings.Contains(page, first) {
		t.Error("a foreigner cannot see what number they have")
	}
	signIn("MNG")
	if n := number(); n != person {
		t.Errorf("a citizen has %s", n)
	}
	signIn("")
	if n := number(); n != person {
		t.Errorf("silence made it %s", n)
	}
}
