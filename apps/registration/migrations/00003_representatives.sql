-- +goose Up

-- Whoever acted for the applicant of an application, as fingerprints: an official
-- decides nothing that they had a hand in, also after the mandate is over.
ALTER TABLE applications ADD COLUMN representatives bytea[] DEFAULT '{}' NOT NULL;

-- +goose Down
ALTER TABLE applications DROP COLUMN representatives;
