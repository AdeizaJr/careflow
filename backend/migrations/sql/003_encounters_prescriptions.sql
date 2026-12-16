-- Phase 3: Triage Vitals, Clinical SOAP Encounters, Append-Only Addenda & Prescriptions
-- Enforces PostgreSQL RLS tenant isolation, draft clinical privacy, and signed-note immutability.

-- ---------------------------------------------------------------------------
-- 1. Encounters (Triage Vitals + Structured SOAP Clinical Note)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS encounters (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id          UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    hospital_patient_id  UUID NOT NULL REFERENCES hospital_patients(id) ON DELETE CASCADE,
    appointment_id       UUID UNIQUE REFERENCES appointments(id) ON DELETE SET NULL,
    doctor_user_id       UUID REFERENCES users(id) ON DELETE RESTRICT,
    triage_nurse_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    vitals               JSONB NOT NULL DEFAULT '{}'::jsonb,
    chief_complaint      TEXT NOT NULL DEFAULT '',
    subjective           TEXT NOT NULL DEFAULT '',
    objective            TEXT NOT NULL DEFAULT '',
    assessment           TEXT NOT NULL DEFAULT '',
    plan                 TEXT NOT NULL DEFAULT '',
    patient_summary      TEXT NOT NULL DEFAULT '',
    status               TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'signed')),
    signed_at            TIMESTAMPTZ,
    signed_by_user_id    UUID REFERENCES users(id) ON DELETE RESTRICT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_encounters_hospital_status
    ON encounters (hospital_id, status, updated_at DESC);

CREATE INDEX IF NOT EXISTS idx_encounters_patient
    ON encounters (hospital_patient_id, created_at DESC);

-- Database-level clinical immutability guard: signed encounters can NEVER be modified or deleted.
CREATE OR REPLACE FUNCTION prevent_signed_encounter_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    IF OLD.status = 'signed' THEN
        RAISE EXCEPTION 'signed clinical encounters are immutable; create an addendum instead'
            USING ERRCODE = '55000';
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_prevent_signed_encounter_update ON encounters;
CREATE TRIGGER trg_prevent_signed_encounter_update
    BEFORE UPDATE OR DELETE ON encounters
    FOR EACH ROW
    EXECUTE FUNCTION prevent_signed_encounter_mutation();

ALTER TABLE encounters ENABLE ROW LEVEL SECURITY;
ALTER TABLE encounters FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS encounters_staff_isolation ON encounters;
CREATE POLICY encounters_staff_isolation ON encounters
    FOR ALL
    USING (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    )
    WITH CHECK (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    );

-- Patients can ONLY read SIGNED encounters belonging to their own linked hospital_patients charts
DROP POLICY IF EXISTS encounters_patient_signed_read ON encounters;
CREATE POLICY encounters_patient_signed_read ON encounters
    FOR SELECT
    USING (
        current_setting('app.actor_type', true) = 'patient'
        AND status = 'signed'
        AND EXISTS (
            SELECT 1 FROM hospital_patients hp
            WHERE hp.id = encounters.hospital_patient_id
              AND hp.patient_id = NULLIF(current_setting('app.current_patient_id', true), '')::uuid
        )
    );

-- ---------------------------------------------------------------------------
-- 2. Encounter Addenda (Strictly Append-Only Post-Signature Corrections)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS encounter_addenda (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id    UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    encounter_id   UUID NOT NULL REFERENCES encounters(id) ON DELETE CASCADE,
    author_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    content        TEXT NOT NULL CHECK (length(trim(content)) > 0),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_encounter_addenda_encounter
    ON encounter_addenda (encounter_id, created_at ASC);

ALTER TABLE encounter_addenda ENABLE ROW LEVEL SECURITY;
ALTER TABLE encounter_addenda FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS addenda_staff_isolation ON encounter_addenda;
CREATE POLICY addenda_staff_isolation ON encounter_addenda
    FOR ALL
    USING (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    )
    WITH CHECK (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    );

DROP POLICY IF EXISTS addenda_patient_signed_read ON encounter_addenda;
CREATE POLICY addenda_patient_signed_read ON encounter_addenda
    FOR SELECT
    USING (
        current_setting('app.actor_type', true) = 'patient'
        AND EXISTS (
            SELECT 1
            FROM encounters e
            JOIN hospital_patients hp ON hp.id = e.hospital_patient_id
            WHERE e.id = encounter_addenda.encounter_id
              AND e.status = 'signed'
              AND hp.patient_id = NULLIF(current_setting('app.current_patient_id', true), '')::uuid
        )
    );

-- ---------------------------------------------------------------------------
-- 3. Structured Prescriptions (Linked to Encounter; Immutable Once Signed)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS prescriptions (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id         UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    encounter_id        UUID NOT NULL REFERENCES encounters(id) ON DELETE CASCADE,
    hospital_patient_id UUID NOT NULL REFERENCES hospital_patients(id) ON DELETE CASCADE,
    doctor_user_id      UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    drug_name           TEXT NOT NULL CHECK (length(trim(drug_name)) > 0),
    dosage              TEXT NOT NULL CHECK (length(trim(dosage)) > 0),
    frequency           TEXT NOT NULL CHECK (length(trim(frequency)) > 0),
    route               TEXT NOT NULL DEFAULT 'Oral',
    duration            TEXT NOT NULL DEFAULT '',
    quantity            TEXT NOT NULL DEFAULT '',
    instructions        TEXT NOT NULL DEFAULT '',
    fulfillment_channel TEXT NOT NULL DEFAULT 'internal_pharmacy' CHECK (fulfillment_channel IN ('internal_pharmacy', 'external_pharmacy')),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_prescriptions_encounter ON prescriptions (encounter_id, created_at ASC);
CREATE INDEX IF NOT EXISTS idx_prescriptions_patient ON prescriptions (hospital_patient_id, created_at DESC);

-- Prevent editing or deleting prescriptions once parent encounter is signed
CREATE OR REPLACE FUNCTION prevent_signed_prescription_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    enc_status TEXT;
BEGIN
    SELECT status INTO enc_status FROM encounters WHERE id = COALESCE(OLD.encounter_id, NEW.encounter_id);
    IF enc_status = 'signed' THEN
        RAISE EXCEPTION 'prescriptions on a signed encounter cannot be modified'
            USING ERRCODE = '55000';
    END IF;
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_prevent_signed_prescription_mutation ON prescriptions;
CREATE TRIGGER trg_prevent_signed_prescription_mutation
    BEFORE INSERT OR UPDATE OR DELETE ON prescriptions
    FOR EACH ROW
    EXECUTE FUNCTION prevent_signed_prescription_mutation();

ALTER TABLE prescriptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE prescriptions FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS prescriptions_staff_isolation ON prescriptions;
CREATE POLICY prescriptions_staff_isolation ON prescriptions
    FOR ALL
    USING (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    )
    WITH CHECK (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    );

DROP POLICY IF EXISTS prescriptions_patient_signed_read ON prescriptions;
CREATE POLICY prescriptions_patient_signed_read ON prescriptions
    FOR SELECT
    USING (
        current_setting('app.actor_type', true) = 'patient'
        AND EXISTS (
            SELECT 1
            FROM encounters e
            JOIN hospital_patients hp ON hp.id = e.hospital_patient_id
            WHERE e.id = prescriptions.encounter_id
              AND e.status = 'signed'
              AND hp.patient_id = NULLIF(current_setting('app.current_patient_id', true), '')::uuid
        )
    );

-- ---------------------------------------------------------------------------
-- 4. Least-Privilege Grants for app_user
-- ---------------------------------------------------------------------------

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'app_user') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON encounters, prescriptions TO app_user;
        -- Addenda are strictly append-only for app_user
        REVOKE ALL ON encounter_addenda FROM app_user;
        GRANT SELECT, INSERT ON encounter_addenda TO app_user;
    END IF;
END
$$;
