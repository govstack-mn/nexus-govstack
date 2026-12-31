package main

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// terms are what a grant is limited by besides fields and records.
type terms struct {
	// Purpose is what for and by what right: a law, an order, an agreement.
	Purpose string     `json:"purpose,omitempty"`
	Until   *time.Time `json:"until,omitempty"`
	PerDay  *int       `json:"perDay,omitempty"`
}

const serviceLookup = "data-lookup"

var errTerms = problem{status: http.StatusBadRequest, code: "TERMS", message: "to look up by a number is granted with its purpose, until when, and how many times a day (perDay)"}

// whole is whether all the terms are there.
func (t *terms) whole() bool { return t.Purpose != "" && t.Until != nil && t.PerDay != nil }

// check says what terms are missing or wrong. Whoever asks by the number of a
// person or an organization that they have from elsewhere has all of them.
func (t *terms) check(services []string) error {
	t.Purpose = strings.TrimSpace(t.Purpose)
	switch {
	case len(t.Purpose) > 1000:
		return invalid("the purpose is at most 1000 bytes")
	case t.PerDay != nil && (*t.PerDay < 1 || *t.PerDay > 1_000_000):
		return invalid("perDay is between 1 and 1000000")
	case t.Until != nil && !t.Until.After(time.Now()):
		return invalid("until is a time that is still to come")
	case slices.Contains(services, serviceLookup) && !t.whole():
		return errTerms
	}
	return nil
}

// counted counts a request in the day of every grant that it is by, and refuses
// it when that is over. What is refused, or fails, is not counted.
func (g *registries) counted(r request, tx pgx.Tx, d *database, a *grant) error {
	for one := a; one != nil; one = one.within {
		if one.PerDay == nil {
			continue
		}
		var calls int
		if err := tx.QueryRow(r.Context(), `INSERT INTO grant_days AS g (database_id, subject, day, calls) VALUES ($1, $2, (now() AT TIME ZONE 'Asia/Ulaanbaatar')::date, 1)
			ON CONFLICT (database_id, subject, day) DO UPDATE SET calls = g.calls + 1 RETURNING calls`, d.ID, one.Subject).Scan(&calls); err != nil {
			return err
		}
		if calls > *one.PerDay {
			return problem{status: http.StatusTooManyRequests, code: "DAY_IS_OVER", message: "this grant is for " + strconv.Itoa(*one.PerDay) + " requests a day"}
		}
	}
	return nil
}

// lookup finds the one record that has a number: a person or an organization by
// the number that the caller has of them already. It is compared whole with the
// primary key and the unique fields, by their prints, so that a secret one does
// too. Nothing is found by a part of it, by a name, or by asking for a list.
func (g *registries) lookup(u *use) (any, error) {
	number := strings.TrimSpace(u.input.Number)
	switch {
	case number == "" || len(number) > 200:
		return nil, invalid("number is that of the one person or organization that is asked for")
	case !u.admin && u.reader == "":
		return nil, invalid(headerReader + " says which person asks: " + serviceLookup + " requires it")
	case u.basis == "":
		return nil, invalid(headerBasis + " says why, as the number of a case or an application: " + serviceLookup + " requires it")
	}
	// A role, or a grant of everything, may have it without them.
	if !u.admin && !u.grant.whole() {
		return nil, problem{status: http.StatusForbidden, code: errTerms.code, message: errTerms.message}
	}
	var fields []string
	for id, p := range u.d.fields {
		if (p.PrimaryKey || p.Unique) && p.Type == "string" {
			fields = append(fields, strconv.Itoa(id))
		}
	}
	prints := [][]byte{g.uniquePrint(number)}
	if upper := strings.ToUpper(number); upper != number {
		prints = append(prints, g.uniquePrint(upper))
	}
	var a args
	conditions := append(u.where(&a), live, `r.id IN (SELECT q.record_id FROM uniques q WHERE q.database_id = `+a.add(u.d.ID)+` AND q.what = ANY (`+a.add(fields)+`) AND q.print = ANY (`+a.add(prints)+`))`)
	found, err := g.find(u, a, conditions, "", 2, "")
	if err != nil {
		return nil, err
	}
	if len(found) > 1 {
		return nil, conflict("AMBIGUOUS", "more than one record has this number, in different fields")
	}
	return g.one(u, found)
}
