-- Creates a read-only PostgreSQL user for one database.
-- The user can SELECT every table, view and sequence in every schema,
-- including tables created later. It cannot INSERT, UPDATE, DELETE,
-- TRUNCATE, CREATE or ALTER anything.
--
-- Run as a superuser (or the owner of the database's tables), connected
-- to the target database:
--
--   psql -h <host> -U postgres -d <dbname> \
--        -v ro_user=data_proxy_ro -v ro_password='<strong password>' \
--        -f docs/create-readonly-user.sql
--
-- Safe to run again (e.g. after adding new schemas): it only adds grants.

\set ON_ERROR_STOP on

SELECT set_config('ro.user', :'ro_user', false),
       set_config('ro.password', :'ro_password', false);

DO $$
DECLARE
  ro   text := current_setting('ro.user');
  pw   text := current_setting('ro.password');
  s    text;
  own  text;
BEGIN
  -- 1. The login role: no superuser, no create, no replication, no RLS bypass.
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = ro) THEN
    EXECUTE format('CREATE ROLE %I LOGIN PASSWORD %L
                    NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT
                    NOREPLICATION NOBYPASSRLS', ro, pw);
  ELSE
    EXECUTE format('ALTER ROLE %I LOGIN PASSWORD %L
                    NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT
                    NOREPLICATION NOBYPASSRLS', ro, pw);
  END IF;

  -- Every session starts read-only (second layer; grants below are the real lock).
  EXECUTE format('ALTER ROLE %I SET default_transaction_read_only = on', ro);

  -- 2. May connect to this database only.
  EXECUTE format('GRANT CONNECT ON DATABASE %I TO %I', current_database(), ro);

  -- 3. Read everything in every non-system schema.
  FOR s IN
    SELECT nspname FROM pg_namespace
    WHERE nspname NOT LIKE 'pg\_%' AND nspname <> 'information_schema'
  LOOP
    EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I', s, ro);
    EXECUTE format('REVOKE CREATE ON SCHEMA %I FROM %I', s, ro);
    EXECUTE format('GRANT SELECT ON ALL TABLES IN SCHEMA %I TO %I', s, ro);
    EXECUTE format('GRANT SELECT ON ALL SEQUENCES IN SCHEMA %I TO %I', s, ro);

    -- 4. Tables created later by each current table owner are readable too.
    FOR own IN
      SELECT DISTINCT pg_get_userbyid(c.relowner)
      FROM pg_class c WHERE c.relnamespace = s::regnamespace
      UNION SELECT pg_get_userbyid(n.nspowner) FROM pg_namespace n WHERE n.nspname = s
    LOOP
      EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA %I
                      GRANT SELECT ON TABLES TO %I', own, s, ro);
      EXECUTE format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA %I
                      GRANT SELECT ON SEQUENCES TO %I', own, s, ro);
    END LOOP;
  END LOOP;
END
$$;

-- Clear the password from this session's settings.
SELECT set_config('ro.password', '', false);

-- PostgreSQL 14 and older only: every user may create tables in "public" by
-- default. Uncomment to remove that (affects all non-owner users):
-- REVOKE CREATE ON SCHEMA public FROM PUBLIC;
