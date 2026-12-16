-- Phase 4: Lab Orders, Structured Lab Results, Pharmacy Orders & Dispensing Items
-- Enforces strict PostgreSQL Row-Level Security (RLS) tenant isolation and
-- guarantees unverified/unreleased lab results remain hidden from patients.

-- ---------------------------------------------------------------------------
-- 1. Lab Orders
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS lab_orders (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id            UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    encounter_id           UUID NOT NULL REFERENCES encounters(id) ON DELETE CASCADE,
    hospital_patient_id    UUID NOT NULL REFERENCES hospital_patients(id) ON DELETE CASCADE,
    ordered_by_user_id     UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    test_name              TEXT NOT NULL CHECK (length(trim(test_name)) > 0),
    test_code              TEXT NOT NULL DEFAULT '',
    priority               TEXT NOT NULL DEFAULT 'routine' CHECK (priority IN ('routine', 'urgent')),
    clinical_notes         TEXT NOT NULL DEFAULT '',
    status                 TEXT NOT NULL DEFAULT 'ordered' CHECK (status IN ('ordered', 'sample_collected', 'in_progress', 'completed', 'cancelled')),
    assigned_tech_user_id  UUID REFERENCES users(id) ON DELETE SET NULL,
    released_to_patient_at TIMESTAMPTZ,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_lab_orders_queue
    ON lab_orders (hospital_id, status, priority, created_at ASC);

CREATE INDEX IF NOT EXISTS idx_lab_orders_encounter
    ON lab_orders (encounter_id, created_at ASC);

CREATE INDEX IF NOT EXISTS idx_lab_orders_patient
    ON lab_orders (hospital_patient_id, created_at DESC);

ALTER TABLE lab_orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE lab_orders FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS lab_orders_staff_isolation ON lab_orders;
CREATE POLICY lab_orders_staff_isolation ON lab_orders
    FOR ALL
    USING (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    )
    WITH CHECK (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    );

-- Patients can read their own lab orders once the encounter is signed or the lab order is released
DROP POLICY IF EXISTS lab_orders_patient_read ON lab_orders;
CREATE POLICY lab_orders_patient_read ON lab_orders
    FOR SELECT
    USING (
        current_setting('app.actor_type', true) = 'patient'
        AND EXISTS (
            SELECT 1
            FROM encounters e
            JOIN hospital_patients hp ON hp.id = e.hospital_patient_id
            WHERE e.id = lab_orders.encounter_id
              AND (e.status = 'signed' OR lab_orders.released_to_patient_at IS NOT NULL)
              AND hp.patient_id = NULLIF(current_setting('app.current_patient_id', true), '')::uuid
        )
    );

-- ---------------------------------------------------------------------------
-- 2. Lab Results (Multi-parameter structured results per lab order)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS lab_results (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id         UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    lab_order_id        UUID NOT NULL REFERENCES lab_orders(id) ON DELETE CASCADE,
    parameter_name      TEXT NOT NULL CHECK (length(trim(parameter_name)) > 0),
    result_value        TEXT NOT NULL CHECK (length(trim(result_value)) > 0),
    unit                TEXT NOT NULL DEFAULT '',
    reference_range     TEXT NOT NULL DEFAULT '',
    flag                TEXT NOT NULL DEFAULT 'normal' CHECK (flag IN ('normal', 'abnormal', 'critical')),
    technician_notes    TEXT NOT NULL DEFAULT '',
    recorded_by_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_lab_results_order
    ON lab_results (lab_order_id, created_at ASC);

ALTER TABLE lab_results ENABLE ROW LEVEL SECURITY;
ALTER TABLE lab_results FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS lab_results_staff_isolation ON lab_results;
CREATE POLICY lab_results_staff_isolation ON lab_results
    FOR ALL
    USING (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    )
    WITH CHECK (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    );

-- Patients can ONLY read lab results once the parent lab order is completed AND explicitly released
DROP POLICY IF EXISTS lab_results_patient_released_read ON lab_results;
CREATE POLICY lab_results_patient_released_read ON lab_results
    FOR SELECT
    USING (
        current_setting('app.actor_type', true) = 'patient'
        AND EXISTS (
            SELECT 1
            FROM lab_orders lo
            JOIN hospital_patients hp ON hp.id = lo.hospital_patient_id
            WHERE lo.id = lab_results.lab_order_id
              AND lo.status = 'completed'
              AND lo.released_to_patient_at IS NOT NULL
              AND hp.patient_id = NULLIF(current_setting('app.current_patient_id', true), '')::uuid
        )
    );

-- ---------------------------------------------------------------------------
-- 3. Pharmacy Orders (Auto-created on Encounter Sign for internal prescriptions)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS pharmacy_orders (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id         UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    encounter_id        UUID NOT NULL UNIQUE REFERENCES encounters(id) ON DELETE CASCADE,
    hospital_patient_id UUID NOT NULL REFERENCES hospital_patients(id) ON DELETE CASCADE,
    status              TEXT NOT NULL DEFAULT 'ordered' CHECK (status IN ('ordered', 'preparing', 'ready', 'dispensed', 'cancelled')),
    pharmacist_user_id  UUID REFERENCES users(id) ON DELETE SET NULL,
    dispensed_at        TIMESTAMPTZ,
    notes               TEXT NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_pharmacy_orders_queue
    ON pharmacy_orders (hospital_id, status, created_at ASC);

CREATE INDEX IF NOT EXISTS idx_pharmacy_orders_patient
    ON pharmacy_orders (hospital_patient_id, created_at DESC);

ALTER TABLE pharmacy_orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE pharmacy_orders FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS pharmacy_orders_staff_isolation ON pharmacy_orders;
CREATE POLICY pharmacy_orders_staff_isolation ON pharmacy_orders
    FOR ALL
    USING (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    )
    WITH CHECK (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    );

DROP POLICY IF EXISTS pharmacy_orders_patient_read ON pharmacy_orders;
CREATE POLICY pharmacy_orders_patient_read ON pharmacy_orders
    FOR SELECT
    USING (
        current_setting('app.actor_type', true) = 'patient'
        AND EXISTS (
            SELECT 1
            FROM hospital_patients hp
            WHERE hp.id = pharmacy_orders.hospital_patient_id
              AND hp.patient_id = NULLIF(current_setting('app.current_patient_id', true), '')::uuid
        )
    );

-- ---------------------------------------------------------------------------
-- 4. Pharmacy Order Items (Item-level dispensing & counseling)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS pharmacy_order_items (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id        UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    pharmacy_order_id  UUID NOT NULL REFERENCES pharmacy_orders(id) ON DELETE CASCADE,
    prescription_id    UUID NOT NULL UNIQUE REFERENCES prescriptions(id) ON DELETE CASCADE,
    dispensed_quantity TEXT NOT NULL DEFAULT '',
    status             TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'dispensed', 'unavailable')),
    counseling_notes   TEXT NOT NULL DEFAULT '',
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_pharmacy_order_items_order
    ON pharmacy_order_items (pharmacy_order_id);

ALTER TABLE pharmacy_order_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE pharmacy_order_items FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS pharmacy_order_items_staff_isolation ON pharmacy_order_items;
CREATE POLICY pharmacy_order_items_staff_isolation ON pharmacy_order_items
    FOR ALL
    USING (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    )
    WITH CHECK (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    );

DROP POLICY IF EXISTS pharmacy_order_items_patient_read ON pharmacy_order_items;
CREATE POLICY pharmacy_order_items_patient_read ON pharmacy_order_items
    FOR SELECT
    USING (
        current_setting('app.actor_type', true) = 'patient'
        AND EXISTS (
            SELECT 1
            FROM pharmacy_orders po
            JOIN hospital_patients hp ON hp.id = po.hospital_patient_id
            WHERE po.id = pharmacy_order_items.pharmacy_order_id
              AND hp.patient_id = NULLIF(current_setting('app.current_patient_id', true), '')::uuid
        )
    );

-- ---------------------------------------------------------------------------
-- 5. Least-Privilege Grants for app_user
-- ---------------------------------------------------------------------------

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'app_user') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON lab_orders, lab_results, pharmacy_orders, pharmacy_order_items TO app_user;
    END IF;
END
$$;
