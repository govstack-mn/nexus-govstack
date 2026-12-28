package main

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

// newNumber is thirteen digits that say nothing about the person: not where
// they are from, not when they came. The last one is Luhn's, so that a slip of
// the pen is not somebody else's number. Thirteen, because a civil number has
// twelve: the two are never the same.
func newNumber() string {
	n, err := rand.Int(rand.Reader, big.NewInt(900_000_000_000))
	if err != nil {
		panic(err) // the system has no randomness
	}
	digits := strconv.FormatInt(n.Int64()+100_000_000_000, 10)
	return digits + luhn(digits)
}

// isGiven reports whether a common number is one of ours, a foreigner's.
func isGiven(number string) bool {
	return len(number) == 13 && luhn(number[:12]) == number[12:]
}

func luhn(digits string) string {
	sum := 0
	for n := range len(digits) {
		d := int(digits[len(digits)-1-n] - '0')
		if n%2 == 0 {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return strconv.Itoa((10 - sum%10) % 10)
}

// nationalityOf keeps whether a person is a citizen of Mongolia, as the provider
// said last. When it says nothing, what was known stays.
func nationalityOf(ctx context.Context, tx pgx.Tx, person, nationality string) error {
	if nationality == "" {
		return nil
	}
	_, err := tx.Exec(ctx, `UPDATE people SET citizen = $2 WHERE id = $1 AND citizen IS DISTINCT FROM $2`, person, strings.EqualFold(nationality, "MNG"))
	return err
}

// numberOf is a person's common number. A citizen's is their civil number. A
// foreigner is given one the first time it is asked for, and keeps it. It is
// empty as long as nobody has said which of the two the person is: a number
// goes into addresses and registries, and a wrong one is hard to take back.
func (i *identity) numberOf(ctx context.Context, db querier, person string) (number string, err error) {
	var citizen *bool
	var sealed []byte
	if err := db.QueryRow(ctx, `SELECT citizen, national_sealed FROM people WHERE id = $1`, person).Scan(&citizen, &sealed); err != nil || citizen == nil {
		return "", err
	}
	if *citizen {
		plain, err := i.Open(sealed, "person:"+person)
		return string(plain), err
	}
	for range 10 {
		err = db.QueryRow(ctx, `UPDATE people SET number = COALESCE(number, $2) WHERE id = $1
			AND (number IS NOT NULL OR NOT EXISTS (SELECT FROM people WHERE number = $2)) RETURNING number`, person, newNumber()).Scan(&number)
		if !errors.Is(err, pgx.ErrNoRows) {
			return number, err
		}
	}
	return "", err
}

// numbered puts it with what was kept of a person, which can be from before the
// number was what it is now.
func (i *identity) numbered(ctx context.Context, person string, attributes map[string]string) error {
	number, err := i.numberOf(ctx, i.DB(), person)
	if err != nil {
		return err
	}
	if delete(attributes, claimCommon); number != "" {
		attributes[claimCommon] = number
	}
	return nil
}
