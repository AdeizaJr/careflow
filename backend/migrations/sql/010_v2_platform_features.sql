-- CareFlow v2 Platform Expansion:
-- 1. Patient notifications + broader notification kinds
-- 2. Clinical SOAP templates
-- 3. Pharmacy stock & expiry inventory ledger
-- 4. HMO / insurance split-billing fields on invoices
-- 5. Staff TOTP 2FA fields on users

-- ---------------------------------------------------------------------------
-- 1. Notifications: Support patient recipients & richer clinical kinds
-- ---------------------------------------------------------------------------

ALTER TABLE notifications
    ALTER COLUMN recipient_user_id DROP NOT NULL;

ALTER TABLE notifications
    ADD COLUMN IF NOT EXISTS recipient_patient_id UUID REFERENCES patients(id) ON DELETE CASCADE;

ALTER TABLE notifications
    DROP CONSTRAINT IF EXISTS notifications_kind_check;

ALTER TABLE notifications
    ADD CONSTRAINT notifications_kind_check CHECK (
        kind IN (
            'appointment_booked',
            'patient_checked_in',
            'triage_ready',
            'lab_released',
            'pharmacy_order',
            'pharmacy_ready',
            'invoice_issued',
            'info'
        )
    );

CREATE INDEX IF NOT EXISTS idx_notifications_patient_recipient
    ON notifications (recipient_patient_id, read_at, created_at DESC)
    WHERE recipient_patient_id IS NOT NULL;

DROP POLICY IF EXISTS notifications_patient_read ON notifications;
CREATE POLICY notifications_patient_read ON notifications
    FOR ALL
    USING (
        current_setting('app.actor_type', true) = 'patient'
        AND recipient_patient_id = NULLIF(current_setting('app.current_patient_id', true), '')::uuid
    )
    WITH CHECK (
        current_setting('app.actor_type', true) = 'patient'
        AND recipient_patient_id = NULLIF(current_setting('app.current_patient_id', true), '')::uuid
    );

CREATE OR REPLACE FUNCTION create_patient_notification(
    p_hospital_id UUID,
    p_recipient_patient_id UUID,
    p_kind TEXT,
    p_title TEXT,
    p_body TEXT,
    p_link_path TEXT
)
RETURNS VOID
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
AS $$
BEGIN
    IF p_recipient_patient_id IS NULL THEN
        RETURN;
    END IF;

    PERFORM set_config('app.actor_type', 'patient', true);
    PERFORM set_config('app.current_patient_id', p_recipient_patient_id::text, true);

    INSERT INTO notifications (hospital_id, recipient_patient_id, kind, title, body, link_path)
    VALUES (
        p_hospital_id,
        p_recipient_patient_id,
        p_kind,
        p_title,
        COALESCE(p_body, ''),
        COALESCE(NULLIF(p_link_path, ''), '/app/records')
    );
END;
$$;

-- ---------------------------------------------------------------------------
-- 2. Clinical SOAP Templates (Hospital-scoped)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS clinical_templates (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id        UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    name               TEXT NOT NULL,
    subjective         TEXT NOT NULL DEFAULT '',
    objective          TEXT NOT NULL DEFAULT '',
    assessment         TEXT NOT NULL DEFAULT '',
    plan               TEXT NOT NULL DEFAULT '',
    created_by_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (hospital_id, name)
);

ALTER TABLE clinical_templates ENABLE ROW LEVEL SECURITY;
ALTER TABLE clinical_templates FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS clinical_templates_staff_isolation ON clinical_templates;
CREATE POLICY clinical_templates_staff_isolation ON clinical_templates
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
-- 3. Pharmacy Stock & Expiry Inventory Ledger
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS pharmacy_inventory (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id     UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    drug_name       TEXT NOT NULL,
    batch_number    TEXT NOT NULL DEFAULT '',
    quantity_on_hand INT NOT NULL DEFAULT 0 CHECK (quantity_on_hand >= 0),
    reorder_level   INT NOT NULL DEFAULT 10 CHECK (reorder_level >= 0),
    unit            TEXT NOT NULL DEFAULT 'tablets',
    expiry_date     DATE,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_pharmacy_inventory_hospital
    ON pharmacy_inventory (hospital_id, drug_name);

ALTER TABLE pharmacy_inventory ENABLE ROW LEVEL SECURITY;
ALTER TABLE pharmacy_inventory FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS pharmacy_inventory_staff_isolation ON pharmacy_inventory;
CREATE POLICY pharmacy_inventory_staff_isolation ON pharmacy_inventory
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
-- 4. HMO / Insurance Split-Billing Fields on Invoices
-- ---------------------------------------------------------------------------

ALTER TABLE invoices
    ADD COLUMN IF NOT EXISTS payer_type TEXT NOT NULL DEFAULT 'self_pay' CHECK (payer_type IN ('self_pay', 'hmo')),
    ADD COLUMN IF NOT EXISTS hmo_provider TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS hmo_member_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS hmo_covered_cents BIGINT NOT NULL DEFAULT 0 CHECK (hmo_covered_cents >= 0);

-- ---------------------------------------------------------------------------
-- 5. Staff TOTP 2FA Fields on Users
-- ---------------------------------------------------------------------------

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS totp_secret TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS totp_enabled BOOLEAN NOT NULL DEFAULT FALSE;

-- ---------------------------------------------------------------------------
-- 6. Grants for app_user
-- ---------------------------------------------------------------------------

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'app_user') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON clinical_templates, pharmacy_inventory TO app_user;
        GRANT EXECUTE ON FUNCTION create_patient_notification(UUID, UUID, TEXT, TEXT, TEXT, TEXT) TO app_user;
    END IF;
END
$$;
