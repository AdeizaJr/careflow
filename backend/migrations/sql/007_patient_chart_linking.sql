-- CareFlow: Automatic & Self-Service Patient Chart Linking
-- Security-definer helpers allow linking unlinked walk-in hospital_patients rows
-- to a patient's global CareFlow account without weakening FORCE ROW LEVEL SECURITY.

CREATE OR REPLACE FUNCTION lookup_patient_id_by_email(p_email TEXT)
RETURNS UUID
LANGUAGE sql
SECURITY DEFINER
SET search_path = public
AS $$
    SELECT p.id
    FROM users u
    JOIN patients p ON p.user_id = u.id
    WHERE lower(u.email) = lower(trim(p_email))
      AND u.is_active = TRUE
    LIMIT 1;
$$;

CREATE OR REPLACE FUNCTION link_patient_charts_by_email(p_patient_id UUID, p_email TEXT)
RETURNS INT
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
AS $$
DECLARE
    linked_count INT;
BEGIN
    IF p_patient_id IS NULL OR trim(COALESCE(p_email, '')) = '' THEN
        RETURN 0;
    END IF;

    UPDATE hospital_patients
    SET patient_id = p_patient_id,
        updated_at = NOW()
    WHERE patient_id IS NULL
      AND lower(trim(email)) = lower(trim(p_email));

    GET DIAGNOSTICS linked_count = ROW_COUNT;
    RETURN linked_count;
END;
$$;

CREATE OR REPLACE FUNCTION claim_hospital_patient_chart(
    p_patient_id UUID,
    p_hospital_id UUID,
    p_mrn TEXT,
    p_verify TEXT
)
RETURNS TABLE (
    chart_id UUID,
    full_name TEXT
)
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public
AS $$
DECLARE
    v_clean_verify TEXT := lower(trim(COALESCE(p_verify, '')));
BEGIN
    IF p_patient_id IS NULL OR p_hospital_id IS NULL OR trim(COALESCE(p_mrn, '')) = '' OR v_clean_verify = '' THEN
        RETURN;
    END IF;

    RETURN QUERY
    UPDATE hospital_patients hp
    SET patient_id = p_patient_id,
        updated_at = NOW()
    WHERE hp.hospital_id = p_hospital_id
      AND upper(hp.mrn) = upper(trim(p_mrn))
      AND hp.patient_id IS NULL
      AND (
          (hp.date_of_birth IS NOT NULL AND hp.date_of_birth::text = v_clean_verify)
          OR (trim(hp.phone) <> '' AND lower(trim(hp.phone)) = v_clean_verify)
          OR (trim(hp.email) <> '' AND lower(trim(hp.email)) = v_clean_verify)
      )
    RETURNING hp.id, hp.full_name;
END;
$$;

DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname = 'app_user') THEN
        GRANT EXECUTE ON FUNCTION lookup_patient_id_by_email(TEXT) TO app_user;
        GRANT EXECUTE ON FUNCTION link_patient_charts_by_email(UUID, TEXT) TO app_user;
        GRANT EXECUTE ON FUNCTION claim_hospital_patient_chart(UUID, UUID, TEXT, TEXT) TO app_user;
    END IF;
END
$$;
