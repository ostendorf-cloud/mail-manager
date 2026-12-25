-- SPDX-License-Identifier: Elastic-2.0
--
-- Runs after roles.sql when Compose creates the volume of PostgreSQL: the owner of the schema owns
-- the database, so `migrate` may create objects in it.
ALTER DATABASE mail_manager OWNER TO mail_manager_owner;
