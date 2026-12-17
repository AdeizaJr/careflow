-- CareFlow: In-App Staff Notifications (Appointment bookings, Check-ins, Lab releases)

CREATE TABLE IF NOT EXISTS notifications (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id       UUID NOT NULL REFERENCES hospitals(id) ON DELETE CASCADE,
    recipient_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind              TEXT NOT NULL CHECK (kind IN ('appointment_booked', 'patient_checked_in', 'lab_released', 'info')),
    title             TEXT NOT NULL,
    body              TEXT NOT NULL DEFAULT '',
    link_path         TEXT NOT NULL DEFAULT '/app',
    read_at           TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_notifications_recipient
    ON notifications (hospital_id, recipient_user_id, read_at, created_at DESC);

ALTER TABLE notifications ENABLE ROW LEVEL SECURITY;
ALTER TABLE notifications FORCE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS notifications_staff_isolation ON notifications;
CREATE POLICY notifications_staff_isolation ON notifications
    FOR ALL
    USING (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    )
    WITH CHECK (
        current_setting('app.actor_type', true) = 'staff'
        AND hospital_id = NULLIF(current_setting('app.current_hospital_id', true), '')::uuid
    );

CREATE OR REPLACE FUNCTION create_staff_notification(
    p_hospital_id UUID,
    p_recipient_user_id UUID,
    p_kind TEXT,
    p_title TEXT,
    p_body TEXT,
    p_link_path TEXT
)
RETURNS VOID
LANGUAGE sql
SECURITY DEFINER
SET search_path = public
AS $$
    INSERT INTO notifications (hospital_id, recipient_user_id, kind, title, body, link_path)
    VALUES (p_hospital_id, p_recipient_user_id, p_kind, p_title, COALESCE(p_body, ''), COALESCE(NULLIF(p_link_path, ''), '/app'));
$$;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'app_user') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON notifications TO app_user;
        GRANT EXECUTE ON FUNCTION create_staff_notification(UUID, UUID, TEXT, TEXT, TEXT, TEXT) TO app_user;
    END IF;
END
$$;
