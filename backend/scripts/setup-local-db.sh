#!/usr/bin/env bash
set -euo pipefail

DB_NAME="${POSTGRES_DB:-hospital_app}"
OWNER_USER="${POSTGRES_USER:-hospital_owner}"
OWNER_PASS="${POSTGRES_PASSWORD:-hospital_dev_owner_pw}"
APP_USER="${APP_DB_USER:-app_user}"
APP_PASS="${APP_DB_PASSWORD:-hospital_dev_app_pw}"

echo "Configuring local PostgreSQL database '${DB_NAME}'..."

sudo -u postgres psql -v ON_ERROR_STOP=1 <<EOSQL
DO \$\$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = '${OWNER_USER}') THEN
    CREATE ROLE ${OWNER_USER} LOGIN PASSWORD '${OWNER_PASS}';
  ELSE
    ALTER ROLE ${OWNER_USER} WITH LOGIN PASSWORD '${OWNER_PASS}';
  END IF;

  IF NOT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = '${APP_USER}') THEN
    CREATE ROLE ${APP_USER}
      LOGIN
      PASSWORD '${APP_PASS}'
      NOSUPERUSER
      NOCREATEDB
      NOCREATEROLE
      NOINHERIT
      NOREPLICATION
      NOBYPASSRLS;
  ELSE
    ALTER ROLE ${APP_USER}
      WITH LOGIN
      PASSWORD '${APP_PASS}'
      NOSUPERUSER
      NOCREATEDB
      NOCREATEROLE
      NOINHERIT
      NOREPLICATION
      NOBYPASSRLS;
  END IF;
END
\$\$;
EOSQL

if ! sudo -u postgres psql -tAc "SELECT 1 FROM pg_database WHERE datname = '${DB_NAME}'" | grep -q 1; then
  sudo -u postgres psql -v ON_ERROR_STOP=1 -c "CREATE DATABASE ${DB_NAME} OWNER ${OWNER_USER};"
fi

sudo -u postgres psql -v ON_ERROR_STOP=1 -d "${DB_NAME}" <<EOSQL
CREATE EXTENSION IF NOT EXISTS pgcrypto;
GRANT CONNECT ON DATABASE ${DB_NAME} TO ${APP_USER};
GRANT USAGE ON SCHEMA public TO ${APP_USER};
EOSQL

echo "Local PostgreSQL setup complete!"
echo "  Owner:    ${OWNER_USER}"
echo "  App role: ${APP_USER} (NOBYPASSRLS)"
echo "  Database: ${DB_NAME}"
