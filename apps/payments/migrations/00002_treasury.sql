-- +goose Up
-- The treasury's account that a biller's money goes to. '' is PAYMENTS_ACCOUNT.
-- The treasury sets it, never the biller.
ALTER TABLE billers ADD COLUMN account text DEFAULT '' NOT NULL;

-- A person may have a QR code and a card's page open for one bill.
DROP INDEX payments_one_way;
CREATE UNIQUE INDEX payments_one_way ON payments (bill_id, channel) WHERE state IN ('making', 'waiting') AND bank_id IS NULL;

-- What the treasury says came into its accounts: the only word that is money.
CREATE TABLE treasury_entries (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    account text NOT NULL,
    reference text NOT NULL, -- the treasury's own, of one entry
    end_to_end text DEFAULT '' NOT NULL, -- the paying bank's or the acquirer's
    amount bigint NOT NULL CHECK (amount > 0),
    remittance text DEFAULT '' NOT NULL, -- what the payer wrote
    booked_at timestamptz NOT NULL,
    said_at timestamptz DEFAULT now() NOT NULL,
    payment_id uuid UNIQUE REFERENCES payments,
    -- Why a person has to look at it; '' is that nobody has to, or not yet.
    problem text DEFAULT '' NOT NULL CHECK (problem IN ('', 'no-number', 'no-bill', 'amount', 'account')),
    next_at timestamptz DEFAULT now(), -- when it is held against the bills next
    UNIQUE (account, reference),
    CHECK (payment_id IS NULL OR problem = '')
);
CREATE INDEX treasury_entries_next ON treasury_entries (next_at) WHERE next_at IS NOT NULL;
CREATE INDEX treasury_entries_booked ON treasury_entries (booked_at);
CREATE INDEX treasury_entries_end ON treasury_entries (end_to_end) WHERE end_to_end <> '';

-- +goose Down
DROP TABLE treasury_entries;
DROP INDEX payments_one_way;
CREATE UNIQUE INDEX payments_one_way ON payments (bill_id) WHERE state IN ('making', 'waiting') AND bank_id IS NULL;
ALTER TABLE billers DROP COLUMN account;
