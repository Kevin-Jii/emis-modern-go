ALTER TABLE registration_records
  ADD COLUMN version BIGINT UNSIGNED NOT NULL DEFAULT 1 AFTER status;

ALTER TABLE dog_vaccinations
  ADD COLUMN version BIGINT UNSIGNED NOT NULL DEFAULT 1 AFTER owner_user_id;

ALTER TABLE epidemiology_surveys
  ADD COLUMN version BIGINT UNSIGNED NOT NULL DEFAULT 1 AFTER clinician_signed_at;
