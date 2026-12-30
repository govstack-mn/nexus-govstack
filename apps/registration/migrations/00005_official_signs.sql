-- +goose Up

-- An official can sign what they approve, on their phone, as a party does. Who
-- it is and what they said is kept until the phone has answered.
ALTER TABLE signings ADD COLUMN official bytea; -- sealed; null is a party's

-- +goose Down
ALTER TABLE signings DROP COLUMN official;
