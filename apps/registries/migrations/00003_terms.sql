-- +goose Up

-- On what terms somebody may use a database: what for, until when, and how
-- many times a day. The release before does not know them: it would let in
-- after the time is over, but it has no data-lookup, so none by a number.
ALTER TABLE grants ADD COLUMN purpose text DEFAULT '' NOT NULL;
ALTER TABLE grants ADD COLUMN until timestamptz;
ALTER TABLE grants ADD COLUMN per_day integer CHECK (per_day > 0);

CREATE TABLE grant_days (
    database_id bigint NOT NULL REFERENCES databases ON DELETE CASCADE,
    subject text NOT NULL,
    day date NOT NULL,
    calls integer NOT NULL,
    PRIMARY KEY (database_id, subject, day)
);

-- +goose Down
DROP TABLE grant_days;
ALTER TABLE grants DROP COLUMN purpose, DROP COLUMN until, DROP COLUMN per_day;
