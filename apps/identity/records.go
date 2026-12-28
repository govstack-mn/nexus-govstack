package main

import (
	"bytes"
	"cmp"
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
// secret opens the fields that the registry of people keeps encrypted.
type keeper struct{ url, key, people, organizations, secret string }

var registryCode = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func keeperFromEnv(plainHTTP bool) (keeper, error) {
	k := keeper{strings.TrimRight(os.Getenv("IDENTITY_REGISTRIES_URL"), "/"), os.Getenv("IDENTITY_RECORDS_KEY"), os.Getenv("IDENTITY_PEOPLE_REGISTRY"), os.Getenv("IDENTITY_ORGANIZATIONS_REGISTRY"), os.Getenv("IDENTITY_PEOPLE_SECRET")}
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
	return i.askKeeper(ctx, registry, "updateOrCreate", "sign-in",
		map[string]any{"query": map[string]any{"content": map[string]any{fieldNumber: record[fieldNumber]}}, "write": map[string]any{"content": record}}, nil)
}

var errNoRecord = errors.New("the registry has no such record")

// askKeeper asks one of the two registries, and says why.
func (i *identity) askKeeper(ctx context.Context, registry, service, basis string, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, i.keeper.url+"/data/"+registry+"/latest/"+service, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+i.keeper.key)
	r.Header.Set("X-RegistriesBB-Basis", basis)
	if i.keeper.secret != "" && registry == i.keeper.people { // another registry refuses a key that is not its own
		r.Header.Set("X-RegistriesBB-EncryptionKey", i.keeper.secret)
	}
	answer, err := i.HTTP().Do(r)
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	if out == nil || answer.StatusCode != http.StatusOK {
		_, _ = io.CopyN(io.Discard, answer.Body, 64<<10)
	}
	switch {
	case answer.StatusCode == http.StatusNotFound:
		return errNoRecord
	case answer.StatusCode/100 != 2:
		return errors.New(answer.Status) // its words could have the person's data
	case out == nil:
		return nil
	}
	return json.NewDecoder(io.LimitReader(answer.Body, 1<<20)).Decode(out)
}

// record is a person as the registry has them.
type record struct {
	Number, CommonNumber, RegisterNumber, GeregeID   string
	FamilyName, Name, ClanName, FamilyNameEn, NameEn string
	Born, Gender, Nationality, Confirmed             string
	Organizations                                    []organization
}

// recordFor reads a person's own record, for their page.
func (i *identity) recordFor(ctx context.Context, person string) (*record, error) {
	var sealed []byte
	if err := i.DB().QueryRow(ctx, `SELECT national_sealed FROM people WHERE id = $1`, person).Scan(&sealed); err != nil {
		return nil, err
	}
	national, err := i.Open(sealed, "person:"+person)
	if err != nil {
		return nil, err
	}
	var out struct{ Content record }
	err = i.askKeeper(ctx, i.keeper.people, "read", "own-profile",
		map[string]any{"query": map[string]any{"content": map[string]any{fieldNumber: string(national)}}}, &out)
	if err != nil && !errors.Is(err, errNoRecord) {
		err = fmt.Errorf("%w: %w", errUnanswered, err)
	}
	return &out.Content, err
}

// facts are all that is kept of a person, in the order of the page.
func (r *record) facts(words map[string]string) (all []myFact) {
	common := r.CommonNumber
	if common == r.Number {
		common = "" // a citizen's are one
	}
	for _, f := range []myFact{
		{"name", strings.TrimSpace(r.FamilyName + " " + r.Name)}, {"clan_name", r.ClanName}, {"family_name", r.FamilyName}, {"given_name", r.Name},
		{"name_en", strings.TrimSpace(r.FamilyNameEn + " " + r.NameEn)}, {"birthdate", r.Born}, {"gender", r.Gender}, {"nationality", r.Nationality},
		{"individual_id", r.Number}, {claimCommon, common}, {"register_number", r.RegisterNumber}, {"gerege_id", r.GeregeID}, {"confirmed", r.Confirmed},
	} {
		if f.Value != "" {
			f.Value = cmp.Or(words[f.Name+"."+f.Value], f.Value)
			all = append(all, f)
		}
	}
	return all
}
