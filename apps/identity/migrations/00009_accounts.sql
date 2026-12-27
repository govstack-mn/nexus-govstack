-- +goose Up

-- Accounts at Google, Apple, Facebook and X that people sign in with: more than
-- one a person, each one person's. label is the address, or the name where the
-- provider gives no address it has checked.
ALTER TABLE google_accounts RENAME TO accounts;
ALTER TABLE accounts RENAME COLUMN email_sealed TO label_sealed;
ALTER TABLE accounts ADD COLUMN id uuid DEFAULT gen_random_uuid() NOT NULL, ADD COLUMN provider text DEFAULT 'google' NOT NULL;
ALTER TABLE accounts ALTER COLUMN provider DROP DEFAULT;
ALTER TABLE accounts DROP CONSTRAINT google_accounts_pkey;
ALTER TABLE accounts ADD PRIMARY KEY (id);
CREATE INDEX accounts_person ON accounts (person_id);

ALTER TABLE transactions RENAME COLUMN google TO account;
ALTER TABLE sessions RENAME COLUMN google TO account;

-- An account that nobody has linked yet waits here (encrypted) for its person's
-- e-ID, and goes with the transaction. An attempt has its own copy: what is
-- linked is what the phone named.
ALTER TABLE transactions ADD COLUMN linking bytea;
ALTER TABLE attempts ADD COLUMN linking bytea;

-- +goose Down
ALTER TABLE attempts DROP COLUMN linking;
ALTER TABLE transactions DROP COLUMN linking;
ALTER TABLE sessions RENAME COLUMN account TO google;
ALTER TABLE transactions RENAME COLUMN account TO google;
DELETE FROM accounts a WHERE provider <> 'google' OR EXISTS (SELECT FROM accounts b WHERE b.person_id = a.person_id AND b.provider = 'google' AND b.id < a.id);
DROP INDEX accounts_person;
ALTER TABLE accounts DROP CONSTRAINT accounts_pkey;
ALTER TABLE accounts DROP COLUMN provider, DROP COLUMN id;
ALTER TABLE accounts RENAME COLUMN label_sealed TO email_sealed;
ALTER TABLE accounts RENAME TO google_accounts;
ALTER TABLE google_accounts ADD CONSTRAINT google_accounts_pkey PRIMARY KEY (person_id);
