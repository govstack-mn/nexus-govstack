-- +goose Up

-- A citizen's common number is their civil number, which is only kept sealed.
-- NULL until the provider has said whether the person is a citizen.
ALTER TABLE people ADD COLUMN citizen boolean;
-- Only foreigners are given a number, of thirteen digits. Those of ten were
-- given to everybody for a few hours and are taken back.
UPDATE people SET number = NULL;

-- +goose Down
ALTER TABLE people DROP COLUMN citizen;
