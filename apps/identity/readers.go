package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

// registries is the Registries block, which keeps who read what it has of whom.
type registries struct{ url, key string }

func registriesFromEnv(plainHTTP bool) (registries, error) {
	g := registries{strings.TrimRight(os.Getenv("IDENTITY_REGISTRIES_URL"), "/"), os.Getenv("IDENTITY_REGISTRIES_KEY")}
	if g == (registries{}) {
		return g, nil
	}
	u, err := url.Parse(g.url)
	if err != nil || u.Host == "" || g.key == "" || u.Scheme != "https" && (u.Scheme != "http" || !plainHTTP) {
		return g, errors.New("IDENTITY_REGISTRIES_URL (https) and IDENTITY_REGISTRIES_KEY, a key with registries.audit, are set together, or none of them")
	}
	return g, nil
}

const readersShown = 100

type myReader struct{ Who, Database, Did, At string }

var errUnanswered = errors.New("the Registries block does not answer")

// reading is a line of its answer, in GovStack's words.
type reading struct {
	ID          int64     `json:"id"`
	Institution string    `json:"readerInstitutionName"`
	Application string    `json:"readerApplicationName"`
	At          time.Time `json:"searchDateTime"`
	Database    string    `json:"databaseName"`
	Action      string    `json:"action"`
}

// readersOf is who read a person's data, the newest first. A database knows
// people by their civil number or by their common number: both are only theirs.
func (i *identity) readersOf(ctx context.Context, s *session, words map[string]string) ([]myReader, error) {
	var sealed []byte
	if err := i.DB().QueryRow(ctx, `SELECT national_sealed FROM people WHERE id = $1`, s.person).Scan(&sealed); err != nil {
		return nil, err
	}
	national, err := i.Open(sealed, "person:"+s.person)
	if err != nil {
		return nil, err
	}
	var all []reading
	for n, number := range []string{string(national), s.attributes[claimCommon]} {
		if number == "" || n > 0 && number == string(national) {
			continue
		}
		some, err := i.askRegistries(ctx, number)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errUnanswered, err)
		}
		all = append(all, some...)
	}
	slices.SortFunc(all, func(a, b reading) int { return cmp.Compare(b.ID, a.ID) })
	// One reading can be of both.
	all = slices.CompactFunc(all, func(a, b reading) bool { return a.ID == b.ID })
	out := []myReader{}
	for _, l := range all[:min(len(all), readersShown)] {
		did := "did.changed"
		switch l.Action {
		case "read", "search", "export", "download":
			did = "did.read"
		case "delete", "erase":
			did = "did.deleted"
		}
		out = append(out, myReader{Who: cmp.Or(l.Application, l.Institution, "-"), Database: l.Database, Did: words[did], At: when(l.At)})
	}
	return out, nil
}

func (i *identity) askRegistries(ctx context.Context, number string) ([]reading, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, i.registries.url+"/data/myPersonalDataUsage?"+url.Values{"userId": {number}}.Encode(), nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Authorization", "Bearer "+i.registries.key)
	answer, err := i.HTTP().Do(r)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err // without the address, which has the person's number
		}
		return nil, err
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != http.StatusOK {
		_, _ = io.CopyN(io.Discard, answer.Body, 64<<10)
		return nil, errors.New(answer.Status)
	}
	var lines []reading
	return lines, json.NewDecoder(io.LimitReader(answer.Body, 4<<20)).Decode(&lines)
}

// myMenu is the pages there are here.
func (i *identity) myMenu() []myTab {
	if i.registries.url != "" {
		return myMenu
	}
	return slices.DeleteFunc(slices.Clone(myMenu), func(t myTab) bool { return t.Page == "readers" })
}
