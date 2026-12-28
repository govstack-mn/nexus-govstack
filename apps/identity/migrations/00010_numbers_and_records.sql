-- +goose Up

-- The number that the platform gives everybody, citizens or not. A person gets
-- it when it is first asked for.
ALTER TABLE people ADD COLUMN number text UNIQUE;

-- What the provider said of a person at their last sign-in (encrypted), until
-- the people registry has it.
CREATE TABLE records (
    person_id uuid PRIMARY KEY REFERENCES people,
    sealed bytea NOT NULL,
    tries integer DEFAULT 0 NOT NULL,
    next_at timestamptz DEFAULT now() NOT NULL
);

-- +goose Down
DROP TABLE records;
ALTER TABLE people DROP COLUMN number;
