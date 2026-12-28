package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// keeper is where what the provider says of people is kept for other services:
// two registries of the Registries block, one of people and one of the
// organizations they represent. Who reads them is decided there.
type keeper struct{ url, key, people, organizations string }

var registryCode = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func keeperFromEnv(plainHTTP bool) (keeper, error) {
	k := keeper{strings.TrimRight(os.Getenv("IDENTITY_REGISTRIES_URL"), "/"), os.Getenv("IDENTITY_RECORDS_KEY"), os.Getenv("IDENTITY_PEOPLE_REGISTRY"), os.Getenv("IDENTITY_ORGANIZATIONS_REGISTRY")}
	if k.key == "" && k.people == "" && k.organizations == "" {
		return keeper{}, nil
	}
	u, err := url.Parse(k.url)
	if err != nil || u.Host == "" || k.key == "" || !registryCode.MatchString(k.people) || k.organizations != "" && !registryCode.MatchString(k.organizations) || u.Scheme != "https" && (u.Scheme != "http" || !plainHTTP) {
		return k, errors.New("IDENTITY_RECORDS_KEY, a key with registries.data, and IDENTITY_PEOPLE_REGISTRY, the code of a registry, are set together, with IDENTITY_REGISTRIES_URL")
	}
	return k, nil
}

// The fields of the two registries.
const (
	fieldNumber        = "Number"
	fieldOrganizations = "Organizations"
)

// organization is one that a person represents, as the provider has it.
type organization struct {
	Number string `json:"Number"`
	Name   string `json:"Name"`
	NameEn string `json:"NameEn,omitempty"`
	Role   string `json:"Role,omitempty"`
	Right  string `json:"Right,omitempty"`
	Source string `json:"Source,omitempty"`
}

// recordOf is a person as their registry has them. Only what the provider said
// is in it: what it left out this time stays as it was.
func recordOf(who *evidence, at time.Time) map[string]any {
	out := map[string]any{fieldNumber: who.id, "Confirmed": at.In(mongolia).Format(time.DateOnly)}
	for field, value := range map[string]string{
		"RegisterNumber": who.register, "GeregeID": who.gerege, "CommonNumber": who.attributes[claimCommon],
		"FamilyName": who.attributes["family_name"], "Name": who.attributes["given_name"], "ClanName": who.clan,
		"FamilyNameEn": who.attributes["family_name#en"], "NameEn": who.attributes["given_name#en"],
		"Born": who.attributes["birthdate"], "Gender": who.attributes["gender"], "Nationality": who.nationality,
	} {
		if value != "" {
			out[field] = value
		}
	}
	return out
}

// keep leaves a person's record for the registry. Only the last one matters.
func (i *identity) keep(ctx context.Context, tx pgx.Tx, person string, who *evidence) error {
	if i.keeper.key == "" {
		return nil
	}
	sealed, err := i.sealJSON(recordOf(who, time.Now()), "record:"+person)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO records (person_id, sealed) VALUES ($1, $2)
		ON CONFLICT (person_id) DO UPDATE SET sealed = EXCLUDED.sealed, tries = 0, next_at = now()`, person, sealed)
	return err
}

// sendRecords writes what waits into the registries.
func (i *identity) sendRecords(ctx context.Context) error {
	rows, err := i.DB().Query(ctx, `UPDATE records SET tries = tries + 1, next_at = now() + make_interval(secs => 5 * 4 ^ tries)
		WHERE person_id IN (SELECT person_id FROM records WHERE next_at <= now() ORDER BY next_at LIMIT 20 FOR UPDATE SKIP LOCKED) RETURNING person_id::text, sealed`)
	if err != nil {
		return err
	}
	type waiting struct {
		Person string
		Sealed []byte
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[waiting])
	if err != nil {
		return err
	}
	for _, w := range list {
		var record map[string]any
		if err := i.openJSON(w.Sealed, "record:"+w.Person, &record); err != nil {
			return err
		}
		if err := i.sendRecord(ctx, record); err != nil {
			slog.WarnContext(ctx, "the Registries block did not take a person's record", "error", err)
			continue
		}
		// Unless they signed in again meanwhile.
		if _, err := i.DB().Exec(ctx, `DELETE FROM records WHERE person_id = $1 AND sealed = $2`, w.Person, w.Sealed); err != nil {
			return err
		}
	}
	_, err = i.DB().Exec(ctx, `DELETE FROM records WHERE tries >= $1`, logoutTries)
	return err
}

func (i *identity) sendRecord(ctx context.Context, record map[string]any) error {
	number, _ := record[fieldNumber].(string)
	if i.keeper.organizations != "" {
		all, err := i.provider.organizations(ctx, number)
		if err != nil {
			// The person's own record does not wait for it, and keeps the
			// organizations that it has.
			slog.WarnContext(ctx, "the provider did not say which organizations a person represents", "error", err)
		} else {
			record[fieldOrganizations] = all // none is an answer too
		}
		for _, o := range all {
			about := map[string]any{fieldNumber: o.Number, "Name": o.Name}
			if o.NameEn != "" {
				about["NameEn"] = o.NameEn
			}
			if err := i.put(ctx, i.keeper.organizations, about); err != nil {
				return fmt.Errorf("an organization: %w", err)
			}
		}
	}
	return i.put(ctx, i.keeper.people, record)
}

// put writes a record, over the one with the same number if there is one.
func (i *identity) put(ctx context.Context, registry string, record map[string]any) error {
	raw, err := json.Marshal(map[string]any{"query": map[string]any{"content": map[string]any{fieldNumber: record[fieldNumber]}}, "write": map[string]any{"content": record}})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, i.keeper.url+"/data/"+registry+"/latest/updateOrCreate", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+i.keeper.key)
	r.Header.Set("X-RegistriesBB-Basis", "sign-in")
	answer, err := i.HTTP().Do(r)
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	_, _ = io.CopyN(io.Discard, answer.Body, 64<<10)
	if answer.StatusCode/100 != 2 {
		return errors.New(answer.Status) // its words could have the person's data
	}
	return nil
}
