-- Bed inventory remains project-scoped, and identical bed numbers may be used
-- in different clinical areas. This replaces the overly broad legacy key.
ALTER TABLE room_observation_beds
  DROP INDEX uk_room_observation_bed_project_num,
  ADD UNIQUE KEY uk_room_observation_bed_project_type_num (project_id, bed_type, bed_num);

-- Recover only bed numbers that already exist in persisted patient records.
-- This creates no patient assignment and contains no fabricated bed number.
INSERT IGNORE INTO room_observation_beds (
  project_id, bed_num, bed_place, bed_type, order_num, status, version
)
SELECT DISTINCT project_id, bed_num, bed_type, bed_type, 0, 'ACTIVE', 1
FROM (
  SELECT project_id, TRIM(COALESCE(lg_bed_nam, '')) AS bed_num, '290' AS bed_type
  FROM patients
  UNION ALL
  SELECT project_id, TRIM(COALESCE(lq_bed_nam, '')) AS bed_num, '291' AS bed_type
  FROM patients
  UNION ALL
  SELECT project_id, TRIM(COALESCE(emg_bed, '')) AS bed_num, '291' AS bed_type
  FROM patients
  UNION ALL
  SELECT project_id, TRIM(COALESCE(fss_bed_nam, '')) AS bed_num, '292' AS bed_type
  FROM patients
  UNION ALL
  SELECT project_id, TRIM(COALESCE(frlg_bed_nam, '')) AS bed_num, '293' AS bed_type
  FROM patients
) AS persisted_beds
WHERE bed_num <> '';
