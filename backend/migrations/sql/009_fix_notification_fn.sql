-- Fix create_staff_notification to set local RLS session context inside SECURITY DEFINER
-- because FORCE ROW LEVEL SECURITY applies even to the table owner (careflow_owner).

CREATE OR REPLACE FUNCTION create_staff_notification(
    p_hospital_id UUID,
    p_recipient_user_id UUID,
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
    PERFORM set_config('app.actor_type', 'staff', true);
    PERFORM set_config('app.current_hospital_id', p_hospital_id::text, true);

    INSERT INTO notifications (hospital_id, recipient_user_id, kind, title, body, link_path)
    VALUES (
        p_hospital_id,
        p_recipient_user_id,
        p_kind,
        p_title,
        COALESCE(p_body, ''),
        COALESCE(NULLIF(p_link_path, ''), '/app')
    );
END;
$$;
