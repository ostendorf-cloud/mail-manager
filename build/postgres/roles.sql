-- SPDX-License-Identifier: Elastic-2.0
--
-- For local use only: the two roles of the database, with passwords that every checkout knows.
-- Compose runs this when it creates the volume of PostgreSQL, and the tests run it on the server
-- they use. An operator creates the roles with passwords of their own: see "Database roles" in
-- the documentation.

-- The owner of the schema runs `migrate`. It bypasses the row-level policies, because the three
-- functions of the background work run with its rights and look across all people.
-- The role of `serve` owns nothing and the policies bind it.
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'mail_manager_owner') THEN
        CREATE ROLE mail_manager_owner LOGIN PASSWORD 'mail_manager_owner' NOSUPERUSER BYPASSRLS;
    END IF;
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'mail_manager_app') THEN
        CREATE ROLE mail_manager_app LOGIN PASSWORD 'mail_manager_app' NOSUPERUSER NOBYPASSRLS;
    END IF;
END
$$;
