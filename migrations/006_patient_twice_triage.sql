ALTER TABLE patients
  ADD COLUMN twice_triage VARCHAR(1) NOT NULL DEFAULT '0' AFTER new_emis_flag,
  ADD KEY idx_patients_project_twice_triage (project_id, twice_triage, emg_dat);
