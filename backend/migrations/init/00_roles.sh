#!/bin/sh
set -eu

# Create the restricted non-superuser application role that CANNOT bypass RLS.
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<-EOSQL
  DO \$\$
  BEGIN
    IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = '${APP_DB_USER:-app_user}') THEN
      CREATE ROLE ${APP_DB_USER:-app_user}
        LOGIN
        PASSWORD '${APP_DB_PASSWORD:-hospital_dev_app_pw}'
        NOSUPERUSER
        NOCREATEDB
        NOCREATEROLE
        NOINHERIT
        NOREPLICATION
        NOBYPASSRLS;
    END IF;
  END
  \$\$;

  GRANT CONNECT ON DATABASE ${POSTGRES_DB:-hospital_app} TO ${APP_DB_USER:-app_user};
  GRANT USAGE ON SCHEMA public TO ${APP_DB_USER:-app_user};
EOSQL
