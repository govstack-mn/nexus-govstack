package main

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// newNumber is ten digits that say nothing about the person: not where they are
// from, not when they came. The last one is Luhn's, so that a slip of the pen
// is not somebody else's number. Ten, because a civil number has twelve.
func newNumber() string {
	n, err := rand.Int(rand.Reader, big.NewInt(900_000_000))
	if err != nil {
		panic(err) // the system has no randomness
	}
	digits := strconv.FormatInt(n.Int64()+100_000_000, 10)
	return digits + luhn(digits)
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

// numberOf is a person's common number, which they get the first time it is
// asked for and keep. It is given to everybody alike, citizens or not: it does
// not come from the provider.
func (i *identity) numberOf(ctx context.Context, db querier, person string) (number string, err error) {
	for range 10 {
		err = db.QueryRow(ctx, `UPDATE people SET number = COALESCE(number, $2) WHERE id = $1
			AND (number IS NOT NULL OR NOT EXISTS (SELECT FROM people WHERE number = $2)) RETURNING number`, person, newNumber()).Scan(&number)
		if !errors.Is(err, pgx.ErrNoRows) {
			return number, err
		}
	}
	return "", err
}

// numbered adds it to what was kept of a person before there were such numbers.
func (i *identity) numbered(ctx context.Context, person string, attributes map[string]string) (err error) {
	if attributes[claimCommon] == "" {
		attributes[claimCommon], err = i.numberOf(ctx, i.DB(), person)
	}
	return err
}
