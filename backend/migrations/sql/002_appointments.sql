-- Phase 2: Appointments, Doctor Schedules, Time Off & Double-Booking Prevention (RLS Enforced)

-- ---------------------------------------------------------------------------
-- 1. Allow global patients to auto-create their own hospital chart on first booking
-- ---------------------------------------------------------------------------

DROP POLICY IF EXISTS patient_insert_own_hospital_chart ON hospital_patients;
CREATE POLICY patient_insert_own_hospital_chart ON hospital_patients
    FOR INSERT
    WITH CHECK (
        current_setting('app.actor_type', true) = 'patient'
        AND patient_id = NULLIF(current_setting('app.current_patient_id', true), '')::uuid
    );

-- ---------------------------------------------------------------------------
-- 2. Doctor Weekly Schedules
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS doctor_schedules (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id        UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    doctor_user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    department_id      UUID REFERENCES departments(id) ON DELETE SET NULL,
    day_of_week        SMALLINT NOT NULL CHECK (day_of_week BETWEEN 0 AND 6), -- 0=Sunday .. 6=Saturday
    start_time         TIME NOT NULL,
    end_time           TIME NOT NULL,
    slot_duration_mins SMALLINT NOT NULL DEFAULT 30 CHECK (slot_duration_mins BETWEEN 10 AND 120),
    is_active          BOOLEAN NOT NULL DEFAULT TRUE,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (end_time > start_time),
    UNIQUE (hospital_id, doctor_user_id, day_of_week, start_time)
);

CREATE INDEX IF NOT EXISTS idx_doctor_schedules_lookup
    ON doctor_schedules (hospital_id, doctor_user_id, day_of_week)
    WHERE is_active = TRUE;

ALTER TABLE doctor_schedules ENABLE ROW LEVEL SECURITY;
ALTER TABLE doctor_schedules FORCE ROW LEVEL SECURITY;

-- Anyone discovering open slots (patient or staff) can read active schedules
DROP POLICY IF EXISTS schedules_read_all ON doctor_schedules;
CREATE POLICY schedules_read_all ON doctor_schedules
    FOR SELECT
    USING (
        current_setting('app.actor_type', true) IN ('staff', 'patient', 'public')
        AND (
            current_setting('app.actor_type', true) <> 'staff'
            OR hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
        )
    );

-- Only staff of that hospital may create/modify/delete schedules
DROP POLICY IF EXISTS schedules_staff_write ON doctor_schedules;
CREATE POLICY schedules_staff_write ON doctor_schedules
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
-- 3. Doctor Time Off / Blocked Ranges
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS doctor_time_off (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id    UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    doctor_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    starts_at      TIMESTAMPTZ NOT NULL,
    ends_at        TIMESTAMPTZ NOT NULL,
    reason         TEXT NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (ends_at > starts_at)
);

CREATE INDEX IF NOT EXISTS idx_doctor_time_off_lookup
    ON doctor_time_off (hospital_id, doctor_user_id, starts_at, ends_at);

ALTER TABLE doctor_time_off ENABLE ROW LEVEL SECURITY;
ALTER TABLE doctor_time_off FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS time_off_read_all ON doctor_time_off;
CREATE POLICY time_off_read_all ON doctor_time_off
    FOR SELECT
    USING (
        current_setting('app.actor_type', true) IN ('staff', 'patient', 'public')
        AND (
            current_setting('app.actor_type', true) <> 'staff'
            OR hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
        )
    );

DROP POLICY IF EXISTS time_off_staff_write ON doctor_time_off;
CREATE POLICY time_off_staff_write ON doctor_time_off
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
-- 4. Appointments (With Partial Unique Index Preventing Double-Booking)
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS appointments (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id         UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    hospital_patient_id UUID NOT NULL REFERENCES hospital_patients(id) ON DELETE CASCADE,
    doctor_user_id      UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    department_id       UUID REFERENCES departments(id) ON DELETE SET NULL,
    scheduled_start     TIMESTAMPTZ NOT NULL,
    scheduled_end       TIMESTAMPTZ NOT NULL,
    status              TEXT NOT NULL DEFAULT 'scheduled' CHECK (status IN (
                            'scheduled',
                            'checked_in',
                            'in_progress',
                            'completed',
                            'cancelled',
                            'no_show'
                        )),
    reason_for_visit    TEXT NOT NULL DEFAULT '',
    booked_by_user_id   UUID NOT NULL REFERENCES users(id),
    cancelled_reason    TEXT NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (scheduled_end > scheduled_start)
);

-- Hard database guard: zero double-booking on active doctor time slots
CREATE UNIQUE INDEX IF NOT EXISTS idx_appointments_unique_active_slot
    ON appointments (hospital_id, doctor_user_id, scheduled_start)
    WHERE status IN ('scheduled', 'checked_in', 'in_progress');

CREATE INDEX IF NOT EXISTS idx_appointments_hospital_date
    ON appointments (hospital_id, scheduled_start ASC);

CREATE INDEX IF NOT EXISTS idx_appointments_patient
    ON appointments (hospital_patient_id, scheduled_start DESC);

ALTER TABLE appointments ENABLE ROW LEVEL SECURITY;
ALTER TABLE appointments FORCE ROW LEVEL SECURITY;

-- Staff: full access strictly to their active hospital
DROP POLICY IF EXISTS appointments_staff_isolation ON appointments;
CREATE POLICY appointments_staff_isolation ON appointments
    FOR ALL
    USING (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    )
    WITH CHECK (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    );

-- Patient: read/book/cancel strictly for their own linked hospital_patients charts
DROP POLICY IF EXISTS appointments_patient_own ON appointments;
CREATE POLICY appointments_patient_own ON appointments
    FOR ALL
    USING (
        current_setting('app.actor_type', true) = 'patient'
        AND EXISTS (
            SELECT 1 FROM hospital_patients hp
            WHERE hp.id = appointments.hospital_patient_id
              AND hp.patient_id = NULLIF(current_setting('app.current_patient_id', true), '')::uuid
        )
    )
    WITH CHECK (
        current_setting('app.actor_type', true) = 'patient'
        AND EXISTS (
            SELECT 1 FROM hospital_patients hp
            WHERE hp.id = appointments.hospital_patient_id
              AND hp.patient_id = NULLIF(current_setting('app.current_patient_id', true), '')::uuid
        )
    );

-- Helper SECURITY DEFINER function to return ONLY booked slot start/end times for a doctor on a date
-- without ever exposing any patient identity or PHI across tenants/patients!
CREATE OR REPLACE FUNCTION get_doctor_booked_slots(
    p_hospital_id UUID,
    p_doctor_user_id UUID,
    p_range_start TIMESTAMPTZ,
    p_range_end TIMESTAMPTZ
)
RETURNS TABLE (scheduled_start TIMESTAMPTZ, scheduled_end TIMESTAMPTZ)
LANGUAGE sql
SECURITY DEFINER
SET search_path = public
AS $$
    SELECT a.scheduled_start, a.scheduled_end
    FROM appointments a
    WHERE a.hospital_id = p_hospital_id
      AND a.doctor_user_id = p_doctor_user_id
      AND a.status IN ('scheduled', 'checked_in', 'in_progress')
      AND a.scheduled_start < p_range_end
      AND a.scheduled_end > p_range_start;
$$;

-- ---------------------------------------------------------------------------
-- 5. Least-Privilege Grants for Non-Superuser Runtime Role (app_user)
-- ---------------------------------------------------------------------------

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'app_user') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON
            doctor_schedules,
            doctor_time_off,
            appointments
        TO app_user;

        GRANT EXECUTE ON FUNCTION get_doctor_booked_slots(UUID, UUID, TIMESTAMPTZ, TIMESTAMPTZ) TO app_user;
    END IF;
END
$$;
