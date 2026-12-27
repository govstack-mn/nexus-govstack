-- +goose Up

-- The Google account a person has linked, by the print of Google's number for
-- it. The address is only to show them which one it is.
CREATE TABLE google_accounts (
    person_id uuid PRIMARY KEY REFERENCES people,
    subject_print bytea NOT NULL UNIQUE,
    email_sealed bytea NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    used_at timestamptz
);

-- What Google was asked, until it answers.
ALTER TABLE transactions ADD COLUMN google jsonb;
ALTER TABLE sessions ADD COLUMN google jsonb;

-- +goose Down
ALTER TABLE sessions DROP COLUMN google;
ALTER TABLE transactions DROP COLUMN google;
DROP TABLE google_accounts;
