-- CareFlow: Self-service Password Reset Tokens & Hospital Staff Invitations

-- ---------------------------------------------------------------------------
-- 1. Password Reset Tokens (SHA-256 hashed tokens, 30-min TTL)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS password_reset_tokens (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_password_reset_tokens_user
    ON password_reset_tokens (user_id, created_at DESC);

-- ---------------------------------------------------------------------------
-- 2. Staff Invitations (Hospital-scoped onboarding links)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS staff_invitations (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id        UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    email              TEXT NOT NULL,
    full_name          TEXT NOT NULL,
    role               TEXT NOT NULL CHECK (role IN ('hospital_admin', 'receptionist', 'nurse', 'doctor', 'lab_tech', 'pharmacist')),
    department_id      UUID REFERENCES departments(id) ON DELETE SET NULL,
    license_number     TEXT NOT NULL DEFAULT '',
    token_hash         TEXT NOT NULL UNIQUE,
    invited_by_user_id UUID NOT NULL REFERENCES users(id),
    expires_at         TIMESTAMPTZ NOT NULL,
    accepted_at        TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_staff_invitations_hospital
    ON staff_invitations (hospital_id, created_at DESC);

ALTER TABLE staff_invitations ENABLE ROW LEVEL SECURITY;
ALTER TABLE staff_invitations FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS staff_invitations_staff_isolation ON staff_invitations;
CREATE POLICY staff_invitations_staff_isolation ON staff_invitations
    FOR ALL
    USING (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    )
    WITH CHECK (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    );

-- ---------------------------------------------------------------------------
-- 3. Security-Definer Helpers for Public Token Lookup / Acceptance
-- ---------------------------------------------------------------------------

CREATE OR REPLACE FUNCTION lookup_staff_invite_by_token_hash(p_token_hash TEXT)
RETURNS TABLE (
    id             UUID,
    hospital_id    UUID,
    hospital_name  TEXT,
    email          TEXT,
    full_name      TEXT,
    role           TEXT,
    department_id  UUID,
    license_number TEXT,
    expires_at     TIMESTAMPTZ
)
LANGUAGE sql
SECURITY DEFINER
SET search_path = public
AS $$
    SELECT
        si.id, si.hospital_id, h.name, si.email, si.full_name,
        si.role, si.department_id, si.license_number, si.expires_at
    FROM staff_invitations si
    JOIN hospitals h ON h.id = si.hospital_id
    WHERE si.token_hash = p_token_hash
      AND si.accepted_at IS NULL
      AND si.expires_at > NOW()
    LIMIT 1;
$$;

CREATE OR REPLACE FUNCTION accept_staff_invite_by_token_hash(p_token_hash TEXT)
RETURNS TABLE (
    id             UUID,
    hospital_id    UUID,
    email          TEXT,
    full_name      TEXT,
    role           TEXT,
    department_id  UUID,
    license_number TEXT
)
LANGUAGE sql
SECURITY DEFINER
SET search_path = public
AS $$
    UPDATE staff_invitations
    SET accepted_at = NOW()
    WHERE token_hash = p_token_hash
      AND accepted_at IS NULL
      AND expires_at > NOW()
    RETURNING id, hospital_id, email, full_name, role, department_id, license_number;
$$;

-- ---------------------------------------------------------------------------
-- 4. Least-Privilege Grants for app_user
-- ---------------------------------------------------------------------------

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'app_user') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON password_reset_tokens, staff_invitations TO app_user;
        GRANT EXECUTE ON FUNCTION lookup_staff_invite_by_token_hash(TEXT) TO app_user;
        GRANT EXECUTE ON FUNCTION accept_staff_invite_by_token_hash(TEXT) TO app_user;
    END IF;
END
$$;
