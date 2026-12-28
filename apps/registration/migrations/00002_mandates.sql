-- +goose Up

-- Somebody applies for another: a parent or a guardian for a child, whoever leads
-- an organisation for it, or whoever the person gave a power of attorney.
CREATE TABLE mandates (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    client text NOT NULL, -- of which portal the two are people
    holder bytea NOT NULL, -- fingerprints, as applications.applicant
    person bytea NOT NULL,
    kind text NOT NULL CHECK (kind IN ('parent', 'guardian', 'organisation', 'representative')),
    given boolean NOT NULL, -- by the person themselves, who can take it back
    sealed bytea NOT NULL, -- both numbers and names, and by what right
    services text[], -- NULL is every service
    until timestamptz,
    created_by text NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    CHECK (holder <> person)
);
CREATE INDEX mandates_holder ON mandates (client, holder);
CREATE INDEX mandates_person ON mandates (client, person);

-- +goose Down
DROP TABLE mandates;
