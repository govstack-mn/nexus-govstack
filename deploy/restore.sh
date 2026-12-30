#!/bin/sh
# Restores a backup made by backup.sh into a new, empty database.
#
#   ADMIN_URL=postgres://postgres:…@host:5432/postgres deploy/restore.sh <file.dump> nexus_restored
#
# It never touches an existing database: the new one is checked first, then the
# API is pointed at it (docs/OPERATIONS.md). pg_dump carries neither the
# cluster's roles nor the database's own settings, so both are made here, the
# way the first migration makes them.
set -eu

file=${1:?usage: restore.sh <file.dump> <new database>}
name=${2:?usage: restore.sh <file.dump> <new database>}
: "${ADMIN_URL:?set ADMIN_URL to the URL of the postgres database, as a superuser}"
case $name in *[!a-z0-9_]* | '') echo "the database name is lower-case letters, digits and _" >&2; exit 2 ;; esac

if [ -f "$file.sha256" ]; then
	(cd "$(dirname "$file")" && sha256sum -c "$(basename "$file").sha256")
fi

# The same URL with the new database's name in place of the last path segment.
query=${ADMIN_URL#"${ADMIN_URL%%\?*}"}
base=${ADMIN_URL%%\?*}
target="${base%/*}/$name$query"

psql -v ON_ERROR_STOP=1 --no-psqlrc -q "$ADMIN_URL" <<'SQL'
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'gerege_nexus_workspace') THEN
        CREATE ROLE gerege_nexus_workspace NOLOGIN NOINHERIT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'gerege_nexus_public') THEN
        CREATE ROLE gerege_nexus_public NOLOGIN NOINHERIT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'gerege_nexus_api') THEN
        CREATE ROLE gerege_nexus_api LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION NOINHERIT;
        RAISE NOTICE 'created gerege_nexus_api with no password: ALTER ROLE gerege_nexus_api PASSWORD …';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'monitoring') THEN
        CREATE ROLE monitoring LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT;
    END IF;
END
$$;
ALTER ROLE gerege_nexus_workspace SET search_path = workspace, registry;
GRANT pg_monitor TO monitoring;
GRANT gerege_nexus_workspace, gerege_nexus_public TO gerege_nexus_api;
SQL

# Each package app keeps its schema under a role of its own (packagerunner), and
# the dump's grants and policies name them. They get no password here: the
# platform gives each its own when it next starts the package.
packages=$(pg_restore --list "$file" | sed -n 's/^[0-9]*; [0-9]* [0-9]* SCHEMA - \(nexus_pkg_[a-z0-9_]*\) .*/\1/p')
for role in $packages; do
	psql -v ON_ERROR_STOP=1 --no-psqlrc -q "$ADMIN_URL" <<SQL
DO \$\$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '$role') THEN
        CREATE ROLE $role LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOINHERIT;
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '${role}_tenant') THEN
        CREATE ROLE ${role}_tenant NOLOGIN NOBYPASSRLS;
    END IF;
END
\$\$;
ALTER ROLE $role SET search_path = $role;
GRANT ${role}_tenant, gerege_nexus_public TO $role;
SQL
done

# Fails when the database exists, which is the point.
psql -v ON_ERROR_STOP=1 --no-psqlrc -q "$ADMIN_URL" -c "CREATE DATABASE $name"
psql -v ON_ERROR_STOP=1 --no-psqlrc -q "$ADMIN_URL" <<SQL
GRANT CONNECT ON DATABASE $name TO monitoring, gerege_nexus_api;
ALTER DATABASE $name SET search_path = workspace, registry, platform;
REVOKE TEMPORARY ON DATABASE $name FROM PUBLIC;
SQL

pg_restore --exit-on-error --single-transaction --no-owner --dbname="$target" "$file"
# --no-owner left everything to whoever restores; a package's schema and what is
# in it are its own role's, which has no other right to them.
psql -v ON_ERROR_STOP=1 --no-psqlrc -q "$target" <<'SQL'
DO $$
DECLARE
    o record;
BEGIN
    FOR o IN SELECT nspname FROM pg_namespace WHERE nspname LIKE 'nexus\_pkg\_%' LOOP
        EXECUTE format('ALTER SCHEMA %I OWNER TO %I', o.nspname, o.nspname);
    END LOOP;
    -- A sequence owned by a column, an index and a row type go with their table.
    FOR o IN SELECT n.nspname, c.relname,
                    CASE c.relkind WHEN 'S' THEN 'SEQUENCE' WHEN 'v' THEN 'VIEW' WHEN 'm' THEN 'MATERIALIZED VIEW' ELSE 'TABLE' END AS kind
               FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
              WHERE n.nspname LIKE 'nexus\_pkg\_%' AND c.relkind IN ('r', 'p', 'S', 'v', 'm')
                AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid = c.oid AND c.relkind = 'S' AND d.deptype IN ('a', 'i')) LOOP
        EXECUTE format('ALTER %s %I.%I OWNER TO %I', o.kind, o.nspname, o.relname, o.nspname);
    END LOOP;
    FOR o IN SELECT n.nspname, p.oid::regprocedure AS fn
               FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace WHERE n.nspname LIKE 'nexus\_pkg\_%' LOOP
        EXECUTE format('ALTER ROUTINE %s OWNER TO %I', o.fn, o.nspname);
    END LOOP;
    FOR o IN SELECT n.nspname, t.typname
               FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace
              WHERE n.nspname LIKE 'nexus\_pkg\_%' AND t.typtype IN ('e', 'd', 'r') LOOP
        EXECUTE format('ALTER TYPE %I.%I OWNER TO %I', o.nspname, o.typname, o.nspname);
    END LOOP;
END
$$;
ANALYZE;
SQL

echo "restored into $name:"
psql -v ON_ERROR_STOP=1 --no-psqlrc -At "$target" <<'SQL'
SELECT 'schema version ' || max(version_id) FROM public.goose_db_version WHERE is_applied;
SELECT 'users ' || count(*) FROM registry.users;
SELECT 'workspaces ' || count(*) FROM registry.workspaces;
SELECT 'last audit event ' || coalesce(max(created_at)::text, 'none') FROM workspace.audit_events;
SQL
