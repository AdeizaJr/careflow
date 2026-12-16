-- CareFlow Phase 5 / v2: Billing, Service Catalog, Invoices & Payment Receipts
-- Strictly enforces multi-tenant hospital isolation via FORCE ROW LEVEL SECURITY.

-- ---------------------------------------------------------------------------
-- 1. Service Catalog (Hospital-scoped standard prices)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS service_catalog (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id      UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    code             TEXT NOT NULL DEFAULT '',
    name             TEXT NOT NULL,
    category         TEXT NOT NULL CHECK (category IN ('consultation', 'lab', 'pharmacy', 'procedure', 'other')),
    unit_price_cents BIGINT NOT NULL CHECK (unit_price_cents >= 0),
    currency         TEXT NOT NULL DEFAULT 'NGN',
    is_active        BOOLEAN NOT NULL DEFAULT TRUE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (hospital_id, name)
);

CREATE INDEX IF NOT EXISTS idx_service_catalog_hospital
    ON service_catalog (hospital_id, category, is_active);

ALTER TABLE service_catalog ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_catalog FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS service_catalog_staff_isolation ON service_catalog;
CREATE POLICY service_catalog_staff_isolation ON service_catalog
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
-- 2. Invoices (Hospital-scoped patient bills tied to visits/encounters)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS invoices (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id         UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    hospital_patient_id UUID NOT NULL REFERENCES hospital_patients(id) ON DELETE CASCADE,
    encounter_id        UUID REFERENCES encounters(id) ON DELETE SET NULL,
    appointment_id      UUID REFERENCES appointments(id) ON DELETE SET NULL,
    invoice_number      TEXT NOT NULL,
    status              TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'issued', 'partially_paid', 'paid', 'void')),
    currency            TEXT NOT NULL DEFAULT 'NGN',
    subtotal_cents      BIGINT NOT NULL DEFAULT 0 CHECK (subtotal_cents >= 0),
    discount_cents      BIGINT NOT NULL DEFAULT 0 CHECK (discount_cents >= 0),
    total_cents         BIGINT NOT NULL DEFAULT 0 CHECK (total_cents >= 0),
    paid_cents          BIGINT NOT NULL DEFAULT 0 CHECK (paid_cents >= 0),
    notes               TEXT NOT NULL DEFAULT '',
    issued_at           TIMESTAMPTZ,
    voided_at           TIMESTAMPTZ,
    created_by_user_id  UUID NOT NULL REFERENCES users(id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (hospital_id, invoice_number)
);

CREATE INDEX IF NOT EXISTS idx_invoices_hospital_status
    ON invoices (hospital_id, status, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_invoices_patient
    ON invoices (hospital_id, hospital_patient_id, created_at DESC);

ALTER TABLE invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoices FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS invoices_staff_isolation ON invoices;
CREATE POLICY invoices_staff_isolation ON invoices
    FOR ALL
    USING (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    )
    WITH CHECK (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    );

DROP POLICY IF EXISTS invoices_patient_read ON invoices;
CREATE POLICY invoices_patient_read ON invoices
    FOR SELECT
    USING (
        current_setting('app.actor_type', true) = 'patient'
        AND status IN ('issued', 'partially_paid', 'paid')
        AND EXISTS (
            SELECT 1
            FROM hospital_patients hp
            WHERE hp.id = invoices.hospital_patient_id
              AND hp.patient_id = NULLIF(current_setting('app.current_patient_id', true), '')::uuid
        )
    );

-- ---------------------------------------------------------------------------
-- 3. Invoice Line Items
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS invoice_items (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id        UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    invoice_id         UUID NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    service_catalog_id UUID REFERENCES service_catalog(id) ON DELETE SET NULL,
    category           TEXT NOT NULL CHECK (category IN ('consultation', 'lab', 'pharmacy', 'procedure', 'other')),
    description        TEXT NOT NULL,
    quantity           INT NOT NULL DEFAULT 1 CHECK (quantity > 0),
    unit_price_cents   BIGINT NOT NULL CHECK (unit_price_cents >= 0),
    line_total_cents   BIGINT NOT NULL CHECK (line_total_cents >= 0),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_invoice_items_invoice
    ON invoice_items (invoice_id);

ALTER TABLE invoice_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoice_items FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS invoice_items_staff_isolation ON invoice_items;
CREATE POLICY invoice_items_staff_isolation ON invoice_items
    FOR ALL
    USING (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    )
    WITH CHECK (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    );

DROP POLICY IF EXISTS invoice_items_patient_read ON invoice_items;
CREATE POLICY invoice_items_patient_read ON invoice_items
    FOR SELECT
    USING (
        current_setting('app.actor_type', true) = 'patient'
        AND EXISTS (
            SELECT 1
            FROM invoices inv
            JOIN hospital_patients hp ON hp.id = inv.hospital_patient_id
            WHERE inv.id = invoice_items.invoice_id
              AND inv.status IN ('issued', 'partially_paid', 'paid')
              AND hp.patient_id = NULLIF(current_setting('app.current_patient_id', true), '')::uuid
        )
    );

-- ---------------------------------------------------------------------------
-- 4. Payments (Append-only payment & receipt records)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS payments (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id         UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    invoice_id          UUID NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    receipt_number      TEXT NOT NULL,
    amount_cents        BIGINT NOT NULL CHECK (amount_cents > 0),
    method              TEXT NOT NULL CHECK (method IN ('cash', 'card', 'transfer', 'hmo', 'other')),
    reference           TEXT NOT NULL DEFAULT '',
    notes               TEXT NOT NULL DEFAULT '',
    received_by_user_id UUID NOT NULL REFERENCES users(id),
    paid_at             TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (hospital_id, receipt_number)
);

CREATE INDEX IF NOT EXISTS idx_payments_invoice
    ON payments (invoice_id, paid_at DESC);

ALTER TABLE payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE payments FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS payments_staff_isolation ON payments;
CREATE POLICY payments_staff_isolation ON payments
    FOR ALL
    USING (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    )
    WITH CHECK (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    );

DROP POLICY IF EXISTS payments_patient_read ON payments;
CREATE POLICY payments_patient_read ON payments
    FOR SELECT
    USING (
        current_setting('app.actor_type', true) = 'patient'
        AND EXISTS (
            SELECT 1
            FROM invoices inv
            JOIN hospital_patients hp ON hp.id = inv.hospital_patient_id
            WHERE inv.id = payments.invoice_id
              AND inv.status IN ('issued', 'partially_paid', 'paid')
              AND hp.patient_id = NULLIF(current_setting('app.current_patient_id', true), '')::uuid
        )
    );

-- ---------------------------------------------------------------------------
-- 5. Least-Privilege Grants for app_user
-- ---------------------------------------------------------------------------

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'app_user') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON service_catalog, invoices, invoice_items, payments TO app_user;
    END IF;
END
$$;
