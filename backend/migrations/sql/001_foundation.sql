-- Phase 0 Foundation Schema:
-- Global Identity, Multi-Tenancy, Sessions, Global Patients, Hospital-Scoped Charts (RLS), and Append-Only Audit Logs.

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- ---------------------------------------------------------------------------
-- 1. Global Identity & Opaque Sessions
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS users (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email             TEXT NOT NULL UNIQUE,
    phone             TEXT UNIQUE,
    password_hash     TEXT NOT NULL,
    full_name         TEXT NOT NULL,
    is_platform_admin BOOLEAN NOT NULL DEFAULT FALSE,
    is_active         BOOLEAN NOT NULL DEFAULT TRUE,
    mfa_enabled       BOOLEAN NOT NULL DEFAULT FALSE,
    totp_secret_enc   BYTEA,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS user_sessions (
    token_hash  BYTEA PRIMARY KEY,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    ip_address  TEXT NOT NULL DEFAULT '',
    user_agent  TEXT NOT NULL DEFAULT '',
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at  TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_user_sessions_user_id ON user_sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_user_sessions_expires_at ON user_sessions(expires_at);

-- ---------------------------------------------------------------------------
-- 2. Tenants (Hospitals / Clinics), Departments & Staff Memberships
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS hospitals (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL,
    slug        TEXT NOT NULL UNIQUE,
    address     TEXT NOT NULL DEFAULT '',
    phone       TEXT NOT NULL DEFAULT '',
    email       TEXT NOT NULL DEFAULT '',
    timezone    TEXT NOT NULL DEFAULT 'UTC',
    status      TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS departments (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (hospital_id, name)
);

CREATE INDEX IF NOT EXISTS idx_departments_hospital_id ON departments(hospital_id);

CREATE TABLE IF NOT EXISTS hospital_memberships (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id    UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role           TEXT NOT NULL CHECK (role IN (
                       'hospital_admin',
                       'receptionist',
                       'nurse',
                       'doctor',
                       'lab_tech',
                       'pharmacist'
                   )),
    department_id  UUID REFERENCES departments(id) ON DELETE SET NULL,
    license_number TEXT NOT NULL DEFAULT '',
    is_active      BOOLEAN NOT NULL DEFAULT TRUE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (hospital_id, user_id, role)
);

CREATE INDEX IF NOT EXISTS idx_hospital_memberships_user ON hospital_memberships(user_id) WHERE is_active = TRUE;
CREATE INDEX IF NOT EXISTS idx_hospital_memberships_hospital ON hospital_memberships(hospital_id) WHERE is_active = TRUE;

-- ---------------------------------------------------------------------------
-- 3. Global Patient Profile & Hospital-Scoped Patient Charts (RLS Enforced)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS patients (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id                 UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    date_of_birth           DATE,
    sex                     TEXT NOT NULL DEFAULT '' CHECK (sex IN ('', 'female', 'male', 'other', 'prefer_not_to_say')),
    blood_group             TEXT NOT NULL DEFAULT '',
    emergency_contact_name  TEXT NOT NULL DEFAULT '',
    emergency_contact_phone TEXT NOT NULL DEFAULT '',
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS hospital_patients (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id        UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    patient_id         UUID REFERENCES patients(id) ON DELETE SET NULL,
    mrn                TEXT NOT NULL,
    full_name          TEXT NOT NULL,
    date_of_birth      DATE,
    sex                TEXT NOT NULL DEFAULT '',
    phone              TEXT NOT NULL DEFAULT '',
    email              TEXT NOT NULL DEFAULT '',
    blood_group        TEXT NOT NULL DEFAULT '',
    allergies          JSONB NOT NULL DEFAULT '[]'::jsonb,
    chronic_conditions JSONB NOT NULL DEFAULT '[]'::jsonb,
    emergency_contact  JSONB NOT NULL DEFAULT '{}'::jsonb,
    claim_token_hash   BYTEA,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (hospital_id, mrn)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_hospital_patients_unique_link
    ON hospital_patients (hospital_id, patient_id)
    WHERE patient_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_hospital_patients_search
    ON hospital_patients (hospital_id, lower(full_name));

-- Enforce Row-Level Security on tenant-scoped clinical chart table
ALTER TABLE hospital_patients ENABLE ROW LEVEL SECURITY;
ALTER TABLE hospital_patients FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS staff_hospital_patients_isolation ON hospital_patients;
CREATE POLICY staff_hospital_patients_isolation ON hospital_patients
    USING (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    )
    WITH CHECK (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    );

DROP POLICY IF EXISTS patient_own_hospital_charts ON hospital_patients;
CREATE POLICY patient_own_hospital_charts ON hospital_patients
    FOR SELECT
    USING (
        current_setting('app.actor_type', true) = 'patient'
        AND patient_id = NULLIF(current_setting('app.current_patient_id', true), '')::uuid
    );

-- ---------------------------------------------------------------------------
-- 4. Immutable Append-Only Audit Log
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS audit_logs (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id   UUID REFERENCES hospitals(id) ON DELETE SET NULL,
    actor_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    actor_role    TEXT NOT NULL DEFAULT '',
    action        TEXT NOT NULL,
    resource_type TEXT NOT NULL,
    resource_id   TEXT NOT NULL DEFAULT '',
    ip_address    TEXT NOT NULL DEFAULT '',
    user_agent    TEXT NOT NULL DEFAULT '',
    metadata      JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_audit_logs_hospital_time ON audit_logs(hospital_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_actor_time ON audit_logs(actor_user_id, created_at DESC);

-- ---------------------------------------------------------------------------
-- 5. Least-Privilege Grants for Non-Superuser Runtime Role (app_user)
-- ---------------------------------------------------------------------------

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'app_user') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON
            users,
            user_sessions,
            hospitals,
            departments,
            hospital_memberships,
            patients,
            hospital_patients
        TO app_user;

        -- Audit logs are strictly append-only for the runtime API role
        REVOKE ALL ON audit_logs FROM app_user;
        GRANT SELECT, INSERT ON audit_logs TO app_user;
    END IF;
END
$$;
