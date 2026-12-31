-- +goose Up

CREATE TABLE sites (
    key text PRIMARY KEY,
    settings jsonb NOT NULL,
    touched bigint DEFAULT 1 NOT NULL, -- goes up with everything that a visitor could see change
    created_at timestamptz DEFAULT now() NOT NULL
);

-- A picture or a document. It is served from here, never from a folder.
CREATE TABLE files (
    id uuid DEFAULT gen_random_uuid() PRIMARY KEY,
    site text NOT NULL REFERENCES sites (key) ON DELETE CASCADE,
    name text NOT NULL,
    kind text NOT NULL,
    size bigint NOT NULL,
    width int DEFAULT 0 NOT NULL,
    height int DEFAULT 0 NOT NULL,
    alt jsonb DEFAULT '{}' NOT NULL,
    content bytea NOT NULL,
    added_by text NOT NULL,
    added_at timestamptz DEFAULT now() NOT NULL
);
CREATE INDEX files_site ON files (site, added_at DESC);
-- The same picture, smaller.
CREATE TABLE file_sizes (
    file_id uuid NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    width int NOT NULL,
    kind text NOT NULL,
    content bytea NOT NULL,
    PRIMARY KEY (file_id, width)
);

-- The draft is what editors see, published what visitors do.
CREATE TABLE pages (
    id uuid DEFAULT uuidv7() PRIMARY KEY,
    site text NOT NULL REFERENCES sites (key) ON DELETE CASCADE,
    parent uuid REFERENCES pages (id),
    kind text NOT NULL CHECK (kind IN ('page', 'news')),
    slug text NOT NULL,
    place int DEFAULT 0 NOT NULL,
    state text DEFAULT 'draft' NOT NULL CHECK (state IN ('draft', 'review', 'published')),
    comment text DEFAULT '' NOT NULL, -- why it was returned
    version int DEFAULT 1 NOT NULL,
    draft jsonb NOT NULL,
    published jsonb,
    published_at timestamptz,
    publish_on timestamptz,
    words jsonb DEFAULT '{}' NOT NULL, -- of published, by language, for the search
    updated_by text NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    deleted_at timestamptz
);
CREATE UNIQUE INDEX pages_address ON pages (site, coalesce(parent, '00000000-0000-0000-0000-000000000000'), slug) WHERE deleted_at IS NULL;
CREATE INDEX pages_due ON pages (publish_on) WHERE publish_on IS NOT NULL;

-- What a page was, each time it was saved or published. A version stays as it is.
CREATE TABLE versions (
    page_id uuid NOT NULL REFERENCES pages (id) ON DELETE CASCADE,
    version int NOT NULL,
    action text NOT NULL,
    content jsonb NOT NULL,
    by_whom text NOT NULL,
    at timestamptz DEFAULT now() NOT NULL,
    PRIMARY KEY (page_id, version)
);
-- +goose StatementBegin
CREATE FUNCTION versions_stay() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'a version stays as it is';
END $$;
-- +goose StatementEnd
CREATE TRIGGER versions_stay BEFORE UPDATE ON versions FOR EACH ROW EXECUTE FUNCTION versions_stay();

-- Where a page was before it moved: links to it go on working.
CREATE TABLE moved (
    site text NOT NULL REFERENCES sites (key) ON DELETE CASCADE,
    path text NOT NULL,
    page_id uuid NOT NULL REFERENCES pages (id) ON DELETE CASCADE,
    PRIMARY KEY (site, path)
);

-- One piece of content that several pages and sites have.
CREATE TABLE shared (
    key text PRIMARY KEY,
    site text NOT NULL REFERENCES sites (key) ON DELETE CASCADE, -- whose editors change it
    name text NOT NULL,
    part jsonb NOT NULL,
    updated_by text NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL
);

-- A kind of content that this block did not come with.
CREATE TABLE kinds (
    key text PRIMARY KEY,
    name text NOT NULL,
    fields jsonb NOT NULL,
    template text NOT NULL
);

CREATE TABLE staff (
    id uuid DEFAULT uuidv7() PRIMARY KEY,
    site text NOT NULL REFERENCES sites (key) ON DELETE CASCADE,
    person text NOT NULL, -- the e-mail address at the platform
    role text NOT NULL CHECK (role IN ('reader', 'editor', 'publisher', 'manager')),
    section uuid REFERENCES pages (id) ON DELETE CASCADE -- only this page and what is under it
);
CREATE UNIQUE INDEX staff_one ON staff (site, person, coalesce(section, '00000000-0000-0000-0000-000000000000'));

-- What visitors sent with a form, sealed.
CREATE TABLE answers (
    id uuid DEFAULT uuidv7() PRIMARY KEY,
    site text NOT NULL REFERENCES sites (key) ON DELETE CASCADE,
    page_id uuid NOT NULL REFERENCES pages (id) ON DELETE CASCADE,
    form text NOT NULL,
    data bytea NOT NULL,
    at timestamptz DEFAULT now() NOT NULL
);
CREATE INDEX answers_site ON answers (site, at DESC);

-- +goose Down
DROP TABLE answers, staff, kinds, shared, moved, versions, pages, file_sizes, files, sites;
DROP FUNCTION versions_stay;
