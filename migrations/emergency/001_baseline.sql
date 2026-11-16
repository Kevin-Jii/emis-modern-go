-- Emergency / 急诊 independent database baseline.
-- This baseline captures the fully evolved schema of service-owned
-- tables after historical shared-database migrations. Identifiers such
-- as project_id, user_id, department_id and role_id are stored as
-- stable external IDs and intentionally have no cross-database foreign keys.
-- Platform-owned tables and menu/permission seeds stay in the platform
-- migration directory. Configuration backfills that selected from
-- projects or patients are omitted; use cmd/split-shared-db to copy
-- existing business rows out of a shared database.

-- +goose Up

CREATE TABLE IF NOT EXISTS audit_logs (
  log_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT NULL,
  username VARCHAR(64) NULL,
  module VARCHAR(100) NOT NULL,
  action VARCHAR(100) NOT NULL,
  method VARCHAR(10) NOT NULL,
  path VARCHAR(500) NOT NULL,
  ip VARCHAR(64) NULL,
  detail JSON NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  KEY idx_audit_logs_create_time (create_time)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS patients (
  patient_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  emg_seq BIGINT NOT NULL,
  bingrenid VARCHAR(100) NOT NULL DEFAULT '',
  vst_cad VARCHAR(100) NOT NULL DEFAULT '',
  mzh VARCHAR(100) NOT NULL DEFAULT '',
  binganhao VARCHAR(100) NOT NULL DEFAULT '',
  sql_inpatient_num VARCHAR(100) NOT NULL DEFAULT '',
  cst_nam VARCHAR(100) NOT NULL DEFAULT '',
  cst_sex_cod VARCHAR(32) NOT NULL DEFAULT '',
  cst_sex_cod_name VARCHAR(32) NOT NULL DEFAULT '',
  id_nbr VARCHAR(100) NOT NULL DEFAULT '',
  phe_nbr VARCHAR(64) NOT NULL DEFAULT '',
  cst_adr VARCHAR(255) NOT NULL DEFAULT '',
  bth_dat VARCHAR(32) NOT NULL DEFAULT '',
  cst_age VARCHAR(32) NOT NULL DEFAULT '',
  cst_age_cod VARCHAR(32) NOT NULL DEFAULT '',
  cst_age_code_nam VARCHAR(32) NOT NULL DEFAULT '',
  emg_dat VARCHAR(32) NOT NULL DEFAULT '',
  emg_dep_cod VARCHAR(32) NOT NULL DEFAULT '',
  emg_dep_cod_name VARCHAR(100) NOT NULL DEFAULT '',
  emg_are_cod_name VARCHAR(100) NOT NULL DEFAULT '',
  emg_fk_code VARCHAR(32) NOT NULL DEFAULT '',
  emg_fk_cod_name VARCHAR(100) NOT NULL DEFAULT '',
  pre_dgn_cod TEXT,
  his_ys_zd TEXT,
  cst_dsp_cod VARCHAR(32) NOT NULL DEFAULT '',
  cst_dsp_cod_name VARCHAR(100) NOT NULL DEFAULT '',
  cst_dsp_cod_name_new VARCHAR(100) NOT NULL DEFAULT '',
  cst_hzqx VARCHAR(32) NOT NULL DEFAULT '',
  cst_hzqx_name VARCHAR(100) NOT NULL DEFAULT '',
  classification VARCHAR(32) NOT NULL DEFAULT '',
  classification_name VARCHAR(100) NOT NULL DEFAULT '',
  arv_chl_cod VARCHAR(32) NOT NULL DEFAULT '',
  arv_chl_cod_name VARCHAR(100) NOT NULL DEFAULT '',
  grn_chl VARCHAR(32) NOT NULL DEFAULT '',
  grn_chl_name VARCHAR(100) NOT NULL DEFAULT '',
  hl_num VARCHAR(32) NOT NULL DEFAULT '',
  ws_num VARCHAR(32) NOT NULL DEFAULT '',
  rq_date VARCHAR(32) NOT NULL DEFAULT '',
  rg_date VARCHAR(32) NOT NULL DEFAULT '',
  sql_dat VARCHAR(32) NOT NULL DEFAULT '',
  hzqx_dat VARCHAR(32) NOT NULL DEFAULT '',
  jhsj VARCHAR(32) NOT NULL DEFAULT '',
  jzsj VARCHAR(32) NOT NULL DEFAULT '',
  doc_dat VARCHAR(32) NOT NULL DEFAULT '',
  rcsj VARCHAR(32) NOT NULL DEFAULT '',
  lg_zlsj_str VARCHAR(64) NOT NULL DEFAULT '',
  lq_zlsj_str VARCHAR(64) NOT NULL DEFAULT '',
  lq_bed_nam VARCHAR(64) NOT NULL DEFAULT '',
  fss_bed_nam VARCHAR(64) NOT NULL DEFAULT '',
  lg_bed_nam VARCHAR(64) NOT NULL DEFAULT '',
  frlg_bed_nam VARCHAR(64) NOT NULL DEFAULT '',
  cy_bed VARCHAR(64) NOT NULL DEFAULT '',
  bed_num VARCHAR(64) NOT NULL DEFAULT '',
  emg_bed VARCHAR(64) NOT NULL DEFAULT '',
  pre_usr_nam VARCHAR(100) NOT NULL DEFAULT '',
  doctor_name VARCHAR(100) NOT NULL DEFAULT '',
  mod_usr_nam VARCHAR(100) NOT NULL DEFAULT '',
  shenqianr_name VARCHAR(100) NOT NULL DEFAULT '',
  shenqian_status VARCHAR(32) NOT NULL DEFAULT '',
  sz_status VARCHAR(32) NOT NULL DEFAULT '',
  no_write_ws VARCHAR(32) NOT NULL DEFAULT '',
  lssy_flag VARCHAR(32) NOT NULL DEFAULT '',
  new_emis_flag VARCHAR(32) NOT NULL DEFAULT '',
  twice_triage VARCHAR(1) NOT NULL DEFAULT '0',
  state VARCHAR(32) NOT NULL DEFAULT '',
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  version BIGINT NOT NULL DEFAULT 1,
  signed_by_user_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; no foreign key',
  signed_at DATETIME NULL,
  deleted_by_user_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform user identifier; no foreign key',
  deleted_at DATETIME NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_patients_project_emg_seq (project_id, emg_seq),
  KEY idx_patients_project_emg_date (project_id, emg_dat),
  KEY idx_patients_project_name (project_id, cst_nam),
  KEY idx_patients_project_card (project_id, vst_cad),
  KEY idx_patients_project_department (project_id, department_id),
  KEY idx_patients_project_owner (project_id, owner_user_id),
  KEY idx_patients_project_twice_triage (project_id, twice_triage, emg_dat),
  KEY idx_patients_project_active (project_id, deleted_at, emg_dat),
  CONSTRAINT chk_patients_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS registration_records (
  registration_id BIGINT NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  registration_type VARCHAR(32) NOT NULL,
  patient_name VARCHAR(120) NOT NULL,
  identity_number VARCHAR(32) NOT NULL DEFAULT '',
  visit_card VARCHAR(64) NOT NULL DEFAULT '',
  medical_record_no VARCHAR(64) NOT NULL DEFAULT '',
  sex_code VARCHAR(16) NOT NULL DEFAULT '',
  birth_date DATE NULL,
  age VARCHAR(16) NOT NULL DEFAULT '',
  age_unit VARCHAR(16) NOT NULL DEFAULT '',
  phone VARCHAR(32) NOT NULL DEFAULT '',
  current_address VARCHAR(500) NOT NULL DEFAULT '',
  household_address VARCHAR(500) NOT NULL DEFAULT '',
  registered_at DATETIME NOT NULL,
  registered_by_user_id BIGINT NOT NULL DEFAULT 0,
  registered_by_name VARCHAR(120) NOT NULL DEFAULT '',
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  remark VARCHAR(1000) NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (registration_id),
  KEY idx_registration_project_type_time (project_id, registration_type, registered_at),
  KEY idx_registration_project_type_name (project_id, registration_type, patient_name),
  KEY idx_registration_project_department (project_id, department_id),
  KEY idx_registration_project_owner (project_id, owner_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS general_registration_details (
  registration_id BIGINT NOT NULL,
  emergency_sequence BIGINT NOT NULL DEFAULT 0,
  patient_source_id VARCHAR(64) NOT NULL DEFAULT '',
  temperature VARCHAR(16) NOT NULL DEFAULT '',
  pulse VARCHAR(16) NOT NULL DEFAULT '',
  respiratory_rate VARCHAR(16) NOT NULL DEFAULT '',
  systolic_pressure VARCHAR(16) NOT NULL DEFAULT '',
  diastolic_pressure VARCHAR(16) NOT NULL DEFAULT '',
  oxygen_saturation VARCHAR(16) NOT NULL DEFAULT '',
  symptoms VARCHAR(1000) NOT NULL DEFAULT '',
  destination_code VARCHAR(32) NOT NULL DEFAULT '',
  PRIMARY KEY (registration_id),
  CONSTRAINT fk_general_registration FOREIGN KEY (registration_id) REFERENCES registration_records(registration_id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS dog_injury_details (
  registration_id BIGINT NOT NULL,
  work_date DATE NOT NULL,
  hurt_date DATE NOT NULL,
  hurt_site VARCHAR(500) NOT NULL DEFAULT '',
  hurt_animal_code VARCHAR(32) NOT NULL,
  hurt_animal_other VARCHAR(120) NOT NULL DEFAULT '',
  hurt_location VARCHAR(255) NOT NULL DEFAULT '',
  profession_code VARCHAR(32) NOT NULL DEFAULT '',
  hurt_count_code VARCHAR(32) NOT NULL,
  exposure_grade VARCHAR(16) NOT NULL DEFAULT '',
  wound_treatment_code VARCHAR(32) NOT NULL,
  vaccine_required TINYINT(1) NOT NULL DEFAULT 0,
  immunoglobulin_needed TINYINT(1) NOT NULL DEFAULT 0,
  antiserum_needed TINYINT(1) NOT NULL DEFAULT 0,
  treatment_count VARCHAR(16) NOT NULL DEFAULT '',
  worker_name VARCHAR(120) NOT NULL,
  PRIMARY KEY (registration_id),
  KEY idx_dog_injury_work_date (work_date),
  CONSTRAINT fk_dog_injury_registration FOREIGN KEY (registration_id) REFERENCES registration_records(registration_id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS dog_vaccinations (
  vaccination_id BIGINT NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  dog_injury_id BIGINT NOT NULL,
  vaccination_date DATE NOT NULL,
  vaccine_type VARCHAR(16) NOT NULL,
  vaccine_batch_number VARCHAR(120) NOT NULL,
  nurse_name VARCHAR(120) NOT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (vaccination_id),
  KEY idx_dog_vaccination_project_date (project_id, vaccination_date),
  KEY idx_dog_vaccination_injury (dog_injury_id),
  KEY idx_dog_vaccination_project_batch (project_id, vaccine_batch_number),
  CONSTRAINT fk_dog_vaccination_injury FOREIGN KEY (dog_injury_id) REFERENCES registration_records(registration_id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS fever_registration_details (
  registration_id BIGINT NOT NULL,
  temperature VARCHAR(16) NOT NULL DEFAULT '',
  respiratory_symptoms VARCHAR(1000) NOT NULL,
  gastrointestinal_symptoms VARCHAR(1000) NOT NULL,
  other_symptoms VARCHAR(1000) NOT NULL,
  other_symptom_description VARCHAR(500) NOT NULL DEFAULT '',
  body_pain TINYINT(1) NOT NULL DEFAULT 0,
  similar_symptom_exposure TINYINT(1) NOT NULL DEFAULT 0,
  similar_case_contact TINYINT(1) NOT NULL DEFAULT 0,
  recent_travel_abroad TINYINT(1) NOT NULL DEFAULT 0,
  poultry_contact TINYINT(1) NOT NULL DEFAULT 0,
  suspected_infectious TINYINT(1) NOT NULL DEFAULT 0,
  visit_type VARCHAR(16) NOT NULL,
  from_risk_area TINYINT(1) NOT NULL DEFAULT 0,
  health_code_color VARCHAR(16) NOT NULL DEFAULT '',
  triage_destination VARCHAR(32) NOT NULL,
  other_triage_destination VARCHAR(255) NOT NULL DEFAULT '',
  precheck_employee_no VARCHAR(64) NOT NULL,
  precheck_employee_name VARCHAR(120) NOT NULL DEFAULT '',
  PRIMARY KEY (registration_id),
  KEY idx_fever_visit_type (visit_type),
  KEY idx_fever_triage_destination (triage_destination),
  CONSTRAINT fk_fever_registration FOREIGN KEY (registration_id) REFERENCES registration_records(registration_id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS infectious_registration_details (
  registration_id BIGINT NOT NULL,
  temperature VARCHAR(16) NOT NULL DEFAULT '',
  respiratory_symptoms VARCHAR(1000) NOT NULL,
  gastrointestinal_symptoms VARCHAR(1000) NOT NULL,
  other_symptoms VARCHAR(1000) NOT NULL,
  other_symptom_description VARCHAR(500) NOT NULL DEFAULT '',
  body_pain TINYINT(1) NOT NULL DEFAULT 0,
  similar_symptom_exposure TINYINT(1) NOT NULL DEFAULT 0,
  similar_case_contact TINYINT(1) NOT NULL DEFAULT 0,
  recent_travel_abroad TINYINT(1) NOT NULL DEFAULT 0,
  poultry_contact TINYINT(1) NOT NULL DEFAULT 0,
  suspected_infectious TINYINT(1) NOT NULL DEFAULT 0,
  triage_destination VARCHAR(32) NOT NULL,
  other_triage_destination VARCHAR(255) NOT NULL DEFAULT '',
  precheck_employee_no VARCHAR(64) NOT NULL,
  precheck_employee_name VARCHAR(120) NOT NULL DEFAULT '',
  occupation VARCHAR(120) NOT NULL DEFAULT '',
  workplace VARCHAR(255) NOT NULL DEFAULT '',
  vector_bite_exposure TINYINT(1) NOT NULL DEFAULT 0,
  mask_worn TINYINT(1) NOT NULL DEFAULT 0,
  PRIMARY KEY (registration_id),
  KEY idx_infectious_triage_destination (triage_destination),
  CONSTRAINT fk_infectious_registration FOREIGN KEY (registration_id) REFERENCES registration_records(registration_id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS epidemiology_surveys (
  fever_registration_id BIGINT NOT NULL,
  patient_name VARCHAR(120) NOT NULL DEFAULT '',
  temperature VARCHAR(16) NOT NULL DEFAULT '',
  phone VARCHAR(32) NOT NULL DEFAULT '',
  current_address VARCHAR(500) NOT NULL DEFAULT '',
  household_address VARCHAR(500) NOT NULL DEFAULT '',
  domestic_risk_travel TINYINT(1) NOT NULL DEFAULT 0,
  overseas_travel TINYINT(1) NOT NULL DEFAULT 0,
  risk_area_contact TINYINT(1) NOT NULL DEFAULT 0,
  infected_person_contact TINYINT(1) NOT NULL DEFAULT 0,
  cluster_case TINYINT(1) NOT NULL DEFAULT 0,
  cohabitant_case TINYINT(1) NOT NULL DEFAULT 0,
  cold_chain_food_worker TINYINT(1) NOT NULL DEFAULT 0,
  observation_site_worker TINYINT(1) NOT NULL DEFAULT 0,
  covid_care_worker TINYINT(1) NOT NULL DEFAULT 0,
  border_contact_worker TINYINT(1) NOT NULL DEFAULT 0,
  community_health_monitoring TINYINT(1) NOT NULL DEFAULT 0,
  recent_covid_symptoms VARCHAR(1000) NOT NULL DEFAULT '',
  patient_signature VARCHAR(120) NOT NULL DEFAULT '',
  patient_signed_at DATETIME NULL,
  clinician_signature VARCHAR(120) NOT NULL DEFAULT '',
  clinician_signed_at DATETIME NULL,
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (fever_registration_id),
  CONSTRAINT fk_epidemiology_fever FOREIGN KEY (fever_registration_id) REFERENCES registration_records(registration_id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS triage_timeout_rules (
  rule_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  triage_level_code VARCHAR(16) NOT NULL,
  triage_level_name VARCHAR(50) NOT NULL,
  timeout_minutes INT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status CHAR(1) NOT NULL DEFAULT '0',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_triage_timeout_project_level (project_id, triage_level_code),
  KEY idx_triage_timeout_project_status (project_id, status),
  KEY idx_triage_timeout_department (project_id, department_id),
  KEY idx_triage_timeout_owner (project_id, owner_user_id),
  CONSTRAINT chk_triage_timeout_minutes CHECK (timeout_minutes IS NULL OR timeout_minutes BETWEEN 1 AND 1440)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS mass_casualty_events (
  event_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  occurred_at DATETIME NOT NULL,
  event_type_code VARCHAR(64) NOT NULL,
  location VARCHAR(255) NOT NULL,
  content TEXT NULL,
  batch_count INT NOT NULL DEFAULT 0,
  people_count INT NOT NULL DEFAULT 0,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_mass_casualty_event_project (event_id, project_id),
  KEY idx_mass_casualty_project_time (project_id, occurred_at, event_id),
  KEY idx_mass_casualty_project_status (project_id, status),
  KEY idx_mass_casualty_department (project_id, department_id),
  KEY idx_mass_casualty_owner (project_id, owner_user_id),
  CONSTRAINT chk_mass_casualty_counts CHECK (batch_count >= 0 AND people_count >= 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS mass_casualty_coordinations (
  coordination_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  event_id BIGINT NOT NULL,
  participant_type_codes VARCHAR(500) NOT NULL DEFAULT '',
  participant_names TEXT NULL,
  existing_issues TEXT NULL,
  improvement_suggestions TEXT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  KEY idx_mass_coordination_event (project_id, event_id, create_time, coordination_id),
  KEY idx_mass_coordination_event_project (event_id, project_id),
  KEY idx_mass_coordination_department (project_id, department_id),
  KEY idx_mass_coordination_owner (project_id, owner_user_id),
  CONSTRAINT fk_mass_coordination_event FOREIGN KEY (event_id, project_id) REFERENCES mass_casualty_events(event_id, project_id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS mass_casualty_members (
  member_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  event_id BIGINT NOT NULL,
  external_patient_id VARCHAR(100) NOT NULL DEFAULT '',
  external_encounter_id VARCHAR(100) NOT NULL,
  visit_card VARCHAR(100) NOT NULL DEFAULT '',
  patient_name VARCHAR(150) NOT NULL,
  sex_code VARCHAR(32) NOT NULL DEFAULT '',
  age_value VARCHAR(32) NOT NULL DEFAULT '',
  age_unit_code VARCHAR(32) NOT NULL DEFAULT '',
  phone VARCHAR(50) NOT NULL DEFAULT '',
  family_address VARCHAR(500) NOT NULL DEFAULT '',
  preliminary_diagnosis VARCHAR(1000) NOT NULL DEFAULT '',
  principal_name VARCHAR(200) NOT NULL DEFAULT '',
  destination_code VARCHAR(100) NOT NULL DEFAULT '',
  destination_name VARCHAR(200) NOT NULL DEFAULT '',
  triage_level_code VARCHAR(64) NOT NULL DEFAULT '',
  triage_level_name VARCHAR(100) NOT NULL DEFAULT '',
  department_code VARCHAR(100) NOT NULL DEFAULT '',
  department_name VARCHAR(200) NOT NULL DEFAULT '',
  bed_number VARCHAR(100) NOT NULL DEFAULT '',
  triage_nurse_name VARCHAR(150) NOT NULL DEFAULT '',
  responsible_doctor_name VARCHAR(150) NOT NULL DEFAULT '',
  remark VARCHAR(1000) NOT NULL DEFAULT '',
  triaged_at DATETIME NOT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  active_member TINYINT GENERATED ALWAYS AS (CASE WHEN status = 'ACTIVE' THEN 1 ELSE NULL END) STORED,
  UNIQUE KEY uk_mass_member_project (member_id, project_id),
  UNIQUE KEY uk_mass_member_encounter (project_id, external_encounter_id, active_member),
  KEY idx_mass_member_event (project_id, event_id, status, triaged_at, member_id),
  KEY idx_mass_member_statistics (project_id, status, triaged_at, event_id),
  KEY idx_mass_member_department (project_id, department_id),
  KEY idx_mass_member_owner (project_id, owner_user_id),
  CONSTRAINT fk_mass_member_event FOREIGN KEY (event_id, project_id) REFERENCES mass_casualty_events(event_id, project_id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS equipment_devices (
  device_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  device_type_code VARCHAR(100) NOT NULL,
  device_no VARCHAR(100) NOT NULL,
  order_num INT NOT NULL DEFAULT 1,
  device_state VARCHAR(20) NOT NULL DEFAULT 'AVAILABLE',
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  active_device TINYINT GENERATED ALWAYS AS (
    CASE WHEN status = 'ACTIVE' THEN 1 ELSE NULL END
  ) STORED,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_equipment_device_project (device_id, project_id),
  UNIQUE KEY uk_equipment_device_number (project_id, device_type_code, device_no, active_device),
  KEY idx_equipment_device_state (project_id, status, device_state, order_num),
  KEY idx_equipment_device_department (project_id, department_id),
  KEY idx_equipment_device_owner (project_id, owner_user_id),
  CONSTRAINT chk_equipment_device_order CHECK (order_num > 0),
  CONSTRAINT chk_equipment_device_state CHECK (device_state IN ('AVAILABLE', 'LOANED', 'REPAIRING'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS equipment_loans (
  loan_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  device_id BIGINT NOT NULL,
  borrower_name VARCHAR(150) NOT NULL,
  borrower_phone VARCHAR(50) NOT NULL DEFAULT '',
  lent_at DATETIME NOT NULL,
  lender_user_id BIGINT NOT NULL,
  lender_name VARCHAR(150) NOT NULL,
  returned_at DATETIME NULL,
  receiver_user_id BIGINT NULL,
  receiver_name VARCHAR(150) NULL,
  loan_state VARCHAR(20) NOT NULL DEFAULT 'BORROWED',
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  active_loan TINYINT GENERATED ALWAYS AS (
    CASE WHEN status = 'ACTIVE' AND loan_state = 'BORROWED' THEN 1 ELSE NULL END
  ) STORED,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_equipment_loan_active (project_id, device_id, active_loan),
  KEY idx_equipment_loan_project_time (project_id, lent_at, loan_id),
  KEY idx_equipment_loan_state (project_id, status, loan_state),
  KEY idx_equipment_loan_department (project_id, department_id),
  KEY idx_equipment_loan_owner (project_id, owner_user_id),
  CONSTRAINT fk_equipment_loan_device FOREIGN KEY (device_id, project_id) REFERENCES equipment_devices(device_id, project_id) ON DELETE CASCADE,
  CONSTRAINT chk_equipment_loan_state CHECK (loan_state IN ('BORROWED', 'RETURNED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS equipment_repairs (
  repair_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  device_id BIGINT NOT NULL,
  sent_at DATETIME NOT NULL,
  sender_user_id BIGINT NOT NULL,
  sender_name VARCHAR(150) NOT NULL,
  completed_at DATETIME NULL,
  confirmer_user_id BIGINT NULL,
  confirmer_name VARCHAR(150) NULL,
  repair_state VARCHAR(20) NOT NULL DEFAULT 'IN_PROGRESS',
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  active_repair TINYINT GENERATED ALWAYS AS (
    CASE WHEN status = 'ACTIVE' AND repair_state = 'IN_PROGRESS' THEN 1 ELSE NULL END
  ) STORED,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_equipment_repair_active (project_id, device_id, active_repair),
  KEY idx_equipment_repair_project_time (project_id, sent_at, repair_id),
  KEY idx_equipment_repair_state (project_id, status, repair_state),
  KEY idx_equipment_repair_department (project_id, department_id),
  KEY idx_equipment_repair_owner (project_id, owner_user_id),
  CONSTRAINT fk_equipment_repair_device FOREIGN KEY (device_id, project_id) REFERENCES equipment_devices(device_id, project_id) ON DELETE CASCADE,
  CONSTRAINT chk_equipment_repair_state CHECK (repair_state IN ('IN_PROGRESS', 'COMPLETED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS nurse_workstation_records (
  record_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  record_type VARCHAR(40) NOT NULL,
  emg_seq BIGINT NOT NULL DEFAULT 0,
  patient_id BIGINT NOT NULL DEFAULT 0,
  visit_card VARCHAR(100) NOT NULL DEFAULT '',
  patient_name VARCHAR(150) NOT NULL DEFAULT '',
  business_no VARCHAR(100) NOT NULL DEFAULT '',
  occurred_at DATETIME NOT NULL,
  record_state VARCHAR(30) NOT NULL DEFAULT 'ACTIVE',
  fields JSON NOT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_nurse_record_project (record_id, project_id),
  KEY idx_nurse_record_resource_time (project_id, record_type, status, occurred_at, record_id),
  KEY idx_nurse_record_patient (project_id, emg_seq, record_type, status),
  KEY idx_nurse_record_visit_card (project_id, visit_card, record_type, status),
  KEY idx_nurse_record_business_no (project_id, record_type, business_no),
  KEY idx_nurse_record_department (project_id, department_id),
  KEY idx_nurse_record_owner (project_id, owner_user_id),
  CONSTRAINT chk_nurse_record_resource CHECK (record_type IN (
    'orders', 'executions', 'charges', 'shifts', 'shift-templates',
    'inspections', 'consultations', 'handovers', 'documents', 'advice-groups',
    'nursing-condition', 'nursing-handover', 'nursing-drug',
    'nursing-admission-assessment', 'nursing-system-assessment'
  )),
  CONSTRAINT chk_nurse_record_state CHECK (record_state IN (
    'ACTIVE', 'PENDING', 'EXECUTED', 'SPLIT', 'STOPPED', 'CHARGED',
    'VERIFIED', 'COMPLETED', 'CANCELLED'
  ))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS document_templates (
  template_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  code VARCHAR(100) NOT NULL,
  name VARCHAR(200) NOT NULL,
  description VARCHAR(1000) NULL,
  template_type VARCHAR(100) NOT NULL DEFAULT '',
  department_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform department identifier; no foreign key',
  department_name VARCHAR(200) NOT NULL DEFAULT '',
  sort_order INT NOT NULL DEFAULT 0,
  enabled TINYINT(1) NOT NULL DEFAULT 1,
  protected_fields_json JSON NULL,
  version BIGINT NOT NULL DEFAULT 1,
  status VARCHAR(20) NOT NULL DEFAULT 'DRAFT',
  paper_size VARCHAR(20) NOT NULL DEFAULT 'A4',
  orientation VARCHAR(20) NOT NULL DEFAULT 'PORTRAIT',
  margins_json JSON NOT NULL,
  header_html MEDIUMTEXT NULL,
  footer_html MEDIUMTEXT NULL,
  body_html MEDIUMTEXT NOT NULL,
  print_css MEDIUMTEXT NOT NULL,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  update_time DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  UNIQUE KEY uk_document_templates_project_code (project_id, code),
  UNIQUE KEY uk_document_templates_id_project (template_id, project_id),
  KEY idx_document_templates_project_status (project_id, status, template_id),
  KEY idx_document_templates_project_maintenance (project_id, enabled, template_type, department_id, sort_order, template_id),
  CONSTRAINT chk_document_template_status CHECK (status IN ('DRAFT', 'PUBLISHED', 'ARCHIVED')),
  CONSTRAINT chk_document_template_orientation CHECK (orientation IN ('PORTRAIT', 'LANDSCAPE'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS document_template_permissions (
  project_id BIGINT NOT NULL,
  template_id BIGINT NOT NULL,
  role_id BIGINT NOT NULL,
  permission_mask VARCHAR(64) NOT NULL,
  create_time DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  PRIMARY KEY (project_id, template_id, role_id),
  KEY idx_document_template_permissions_role (project_id, role_id),
  CONSTRAINT fk_document_template_permissions_template FOREIGN KEY (template_id, project_id) REFERENCES document_templates(template_id, project_id) ON DELETE CASCADE,
  CONSTRAINT chk_document_template_permission_mask CHECK (permission_mask REGEXP '^[01]{4,64}$')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS documents (
  document_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  template_id BIGINT NOT NULL,
  template_version BIGINT NOT NULL,
  title VARCHAR(300) NOT NULL,
  patient_id BIGINT NOT NULL DEFAULT 0,
  patient_name VARCHAR(150) NOT NULL DEFAULT '',
  visit_no VARCHAR(100) NOT NULL DEFAULT '',
  content_html MEDIUMTEXT NOT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'DRAFT',
  version BIGINT NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  update_time DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  UNIQUE KEY uk_documents_id_project (document_id, project_id),
  KEY idx_documents_project_updated (project_id, update_time, document_id),
  KEY idx_documents_project_template (project_id, template_id, status),
  KEY idx_documents_project_patient (project_id, patient_id, visit_no),
  CONSTRAINT fk_documents_template FOREIGN KEY (template_id, project_id) REFERENCES document_templates(template_id, project_id) ON DELETE RESTRICT,
  CONSTRAINT chk_document_status CHECK (status IN ('DRAFT', 'FINAL', 'VOID'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS document_render_jobs (
  job_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  document_id BIGINT NOT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'QUEUED',
  error_code VARCHAR(64) NULL,
  error_message VARCHAR(500) NULL,
  content_type VARCHAR(100) NULL,
  file_name VARCHAR(255) NULL,
  output_blob MEDIUMBLOB NULL,
  requested_by BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  update_time DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  completed_at DATETIME(6) NULL,
  KEY idx_document_render_jobs_project_created (project_id, create_time, job_id),
  CONSTRAINT fk_document_render_jobs_document FOREIGN KEY (document_id, project_id) REFERENCES documents(document_id, project_id) ON DELETE CASCADE,
  CONSTRAINT chk_document_render_job_status CHECK (status IN ('QUEUED', 'COMPLETED', 'FAILED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS gradeform_records (
  record_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  form_type VARCHAR(24) NOT NULL,
  emg_seq BIGINT NOT NULL,
  fields JSON NOT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_gradeform_record_project (record_id, project_id),
  KEY idx_gradeform_patient_type (project_id, emg_seq, form_type, status, record_id),
  KEY idx_gradeform_department (project_id, department_id, status),
  KEY idx_gradeform_owner (project_id, owner_user_id, status),
  CONSTRAINT fk_gradeform_patient FOREIGN KEY (project_id, emg_seq) REFERENCES patients(project_id, emg_seq) ON DELETE RESTRICT,
  CONSTRAINT chk_gradeform_type CHECK (form_type IN ('braden', 'rating', 'sys-assess')),
  CONSTRAINT chk_gradeform_status CHECK (status IN ('ACTIVE', 'DELETED')),
  CONSTRAINT chk_gradeform_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS base_data_models (
  model_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  model_code VARCHAR(64) NOT NULL,
  model_name VARCHAR(150) NOT NULL,
  approval_mode VARCHAR(16) NOT NULL DEFAULT 'NONE',
  approval_dependency VARCHAR(128) NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_base_data_models_code (project_id, model_code),
  UNIQUE KEY uk_base_data_models_project (model_id, project_id),
  KEY idx_base_data_models_status (project_id, status, model_code),
  CONSTRAINT chk_base_data_model_code CHECK (model_code REGEXP '^[A-Za-z][A-Za-z0-9_]{0,63}$'),
  CONSTRAINT chk_base_data_model_approval CHECK (approval_mode IN ('NONE', 'EXTERNAL')),
  CONSTRAINT chk_base_data_model_status CHECK (status IN ('ACTIVE', 'DISABLED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS base_data_model_fields (
  field_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  model_id BIGINT NOT NULL,
  field_code VARCHAR(64) NOT NULL,
  field_name VARCHAR(150) NOT NULL,
  data_type VARCHAR(16) NOT NULL DEFAULT 'string',
  is_required TINYINT(1) NOT NULL DEFAULT 0,
  is_writable TINYINT(1) NOT NULL DEFAULT 1,
  is_list_visible TINYINT(1) NOT NULL DEFAULT 1,
  list_condition_type CHAR(1) NULL,
  dictionary_code VARCHAR(100) NULL,
  display_order INT NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_base_data_model_fields_code (project_id, model_id, field_code),
  KEY idx_base_data_model_fields_order (project_id, model_id, display_order, field_id),
  CONSTRAINT fk_base_data_model_fields_model FOREIGN KEY (model_id, project_id)
    REFERENCES base_data_models(model_id, project_id) ON DELETE CASCADE,
  CONSTRAINT chk_base_data_field_code CHECK (field_code REGEXP '^[A-Za-z][A-Za-z0-9_]{0,63}$'),
  CONSTRAINT chk_base_data_field_type CHECK (data_type IN ('string', 'number', 'integer', 'boolean', 'date', 'datetime', 'json')),
  CONSTRAINT chk_base_data_condition_type CHECK (list_condition_type IS NULL OR list_condition_type IN ('1', '2', '3'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS base_data_records (
  record_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  model_id BIGINT NOT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  data_json JSON NOT NULL,
  approval_state VARCHAR(16) NULL,
  status VARCHAR(16) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_base_data_records_project (record_id, project_id, model_id),
  KEY idx_base_data_records_list (project_id, model_id, status, record_id),
  KEY idx_base_data_records_department (project_id, model_id, department_id),
  KEY idx_base_data_records_owner (project_id, model_id, owner_user_id),
  CONSTRAINT fk_base_data_records_model FOREIGN KEY (model_id, project_id)
    REFERENCES base_data_models(model_id, project_id),
  CONSTRAINT chk_base_data_record_status CHECK (status IN ('ACTIVE', 'DELETED')),
  CONSTRAINT chk_base_data_record_approval CHECK (approval_state IS NULL OR approval_state IN ('0', '1', '2', '3', '4', '6'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS personnel_staff_profiles (
  staff_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  user_id BIGINT NOT NULL COMMENT 'External platform user identifier; no foreign key',
  employee_no VARCHAR(64) NOT NULL DEFAULT '',
  department_name VARCHAR(200) NOT NULL DEFAULT '',
  role_keys VARCHAR(500) NOT NULL DEFAULT '',
  display_name VARCHAR(100) NOT NULL DEFAULT '',
  sex VARCHAR(16) NOT NULL DEFAULT '',
  phone VARCHAR(32) NOT NULL DEFAULT '',
  position_name VARCHAR(100) NOT NULL DEFAULT '',
  identity_number VARCHAR(100) NOT NULL DEFAULT '',
  hierarchy_name VARCHAR(100) NOT NULL DEFAULT '',
  education_name VARCHAR(100) NOT NULL DEFAULT '',
  employment_date DATE NULL,
  emergency_date DATE NULL,
  work_history TEXT NULL,
  sort_num INT NOT NULL DEFAULT 1,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  active_profile TINYINT GENERATED ALWAYS AS (
    CASE WHEN status = 'ACTIVE' THEN 1 ELSE NULL END
  ) STORED,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_personnel_staff_project (staff_id, project_id),
  UNIQUE KEY uk_personnel_staff_active (project_id, user_id, active_profile),
  KEY idx_personnel_staff_order (project_id, status, sort_num, staff_id),
  KEY idx_personnel_staff_department (project_id, department_id),
  KEY idx_personnel_staff_employee (project_id, employee_no),
  KEY idx_personnel_staff_owner (project_id, owner_user_id),
  CONSTRAINT chk_personnel_staff_sort CHECK (sort_num > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS personnel_shifts (
  shift_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  shift_name VARCHAR(100) NOT NULL,
  start_time TIME NOT NULL,
  end_time TIME NOT NULL,
  foreground_color VARCHAR(16) NOT NULL DEFAULT '#000000',
  background_color VARCHAR(16) NOT NULL DEFAULT '#FFFFFF',
  font_size INT NOT NULL DEFAULT 14,
  is_bold TINYINT(1) NOT NULL DEFAULT 0,
  use_flag TINYINT(1) NOT NULL DEFAULT 1,
  sort_num INT NOT NULL DEFAULT 1,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  active_shift TINYINT GENERATED ALWAYS AS (
    CASE WHEN status = 'ACTIVE' THEN 1 ELSE NULL END
  ) STORED,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_personnel_shift_project (shift_id, project_id),
  UNIQUE KEY uk_personnel_shift_name (project_id, shift_name, active_shift),
  KEY idx_personnel_shift_order (project_id, status, use_flag, sort_num, shift_id),
  CONSTRAINT chk_personnel_shift_flag CHECK (use_flag IN (0, 1)),
  CONSTRAINT chk_personnel_shift_sort CHECK (sort_num > 0),
  CONSTRAINT chk_personnel_shift_font_size CHECK (font_size BETWEEN 8 AND 72)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS personnel_week_schedules (
  schedule_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  user_id BIGINT NOT NULL,
  work_date DATE NOT NULL,
  shift_id BIGINT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_personnel_schedule_project (schedule_id, project_id),
  UNIQUE KEY uk_personnel_schedule_day (project_id, user_id, work_date),
  KEY idx_personnel_schedule_week (project_id, status, work_date, user_id),
  KEY idx_personnel_schedule_shift (project_id, shift_id, work_date),
  KEY idx_personnel_schedule_department (project_id, department_id),
  KEY idx_personnel_schedule_owner (project_id, owner_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS personnel_handovers (
  handover_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  handover_kind VARCHAR(20) NOT NULL,
  shift_id BIGINT NULL,
  outgoing_employee_nos VARCHAR(1000) NOT NULL DEFAULT '',
  outgoing_names VARCHAR(1000) NOT NULL DEFAULT '',
  successor_employee_nos VARCHAR(1000) NOT NULL DEFAULT '',
  successor_names VARCHAR(1000) NOT NULL DEFAULT '',
  summary_text TEXT NULL,
  announcements TEXT NULL,
  details JSON NOT NULL,
  affirmed_at DATETIME NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_personnel_handover_project (handover_id, project_id),
  KEY idx_personnel_handover_time (project_id, handover_kind, status, create_time, handover_id),
  KEY idx_personnel_handover_department (project_id, department_id),
  KEY idx_personnel_handover_owner (project_id, owner_user_id),
  CONSTRAINT chk_personnel_handover_kind CHECK (handover_kind IN ('NURSE', 'DOCTOR'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS personnel_morning_meetings (
  meeting_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  meeting_date DATE NOT NULL,
  source_reference VARCHAR(128) NOT NULL,
  emg_seq BIGINT NOT NULL DEFAULT 0,
  visit_card VARCHAR(100) NOT NULL DEFAULT '',
  bed_number VARCHAR(64) NOT NULL DEFAULT '',
  bed_place VARCHAR(64) NOT NULL DEFAULT '',
  patient_name VARCHAR(150) NOT NULL,
  patient_sex VARCHAR(32) NOT NULL DEFAULT '',
  patient_age VARCHAR(32) NOT NULL DEFAULT '',
  admission_time VARCHAR(32) NOT NULL DEFAULT '',
  rescue_time VARCHAR(32) NOT NULL DEFAULT '',
  diagnosis TEXT NULL,
  chief_complaint TEXT NULL,
  special_items TEXT NULL,
  condition_change TEXT NULL,
  emergency_measures TEXT NULL,
  nursing_content TEXT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  active_meeting TINYINT GENERATED ALWAYS AS (
    CASE WHEN status = 'ACTIVE' THEN 1 ELSE NULL END
  ) STORED,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_personnel_meeting_project (meeting_id, project_id),
  UNIQUE KEY uk_personnel_meeting_source (project_id, meeting_date, source_reference, active_meeting),
  KEY idx_personnel_meeting_date (project_id, status, meeting_date, meeting_id),
  KEY idx_personnel_meeting_patient (project_id, status, patient_name),
  KEY idx_personnel_meeting_department (project_id, department_id),
  KEY idx_personnel_meeting_owner (project_id, owner_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS quality_indicator_reports (
  report_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  report_code VARCHAR(64) NOT NULL,
  report_name VARCHAR(150) NOT NULL,
  chart_type VARCHAR(16) NOT NULL DEFAULT '1',
  table_enabled TINYINT(1) NOT NULL DEFAULT 1,
  export_enabled TINYINT(1) NOT NULL DEFAULT 1,
  pagination_enabled TINYINT(1) NOT NULL DEFAULT 1,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_quality_report_project_code (project_id, report_code),
  UNIQUE KEY uk_quality_report_project_id (report_id, project_id),
  KEY idx_quality_report_project_status (project_id, status),
  CONSTRAINT chk_quality_report_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS quality_indicator_rules (
  indicator_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  report_id BIGINT NOT NULL,
  indicator_code VARCHAR(64) NOT NULL,
  indicator_name VARCHAR(150) NOT NULL,
  description VARCHAR(1000) NOT NULL DEFAULT '',
  source_table VARCHAR(64) NOT NULL,
  event_field VARCHAR(64) NOT NULL DEFAULT '',
  numerator_rule VARCHAR(64) NOT NULL DEFAULT '',
  denominator_rule VARCHAR(64) NOT NULL DEFAULT '',
  metric_type VARCHAR(20) NOT NULL,
  unit VARCHAR(32) NOT NULL DEFAULT '',
  threshold_minutes INT NULL,
  configuration_status VARCHAR(20) NOT NULL DEFAULT 'UNCONFIGURED',
  unconfigured_reason VARCHAR(1000) NOT NULL DEFAULT '',
  display_order INT NOT NULL DEFAULT 0,
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_quality_rule_project_code (project_id, report_id, indicator_code),
  KEY idx_quality_rule_report_order (project_id, report_id, display_order, indicator_id),
  CONSTRAINT fk_quality_rule_report FOREIGN KEY (report_id, project_id) REFERENCES quality_indicator_reports(report_id, project_id) ON DELETE CASCADE,
  CONSTRAINT chk_quality_rule_metric CHECK (metric_type IN ('COUNT', 'RATE')),
  CONSTRAINT chk_quality_rule_status CHECK (configuration_status IN ('CONFIGURED', 'UNCONFIGURED', 'DISABLED')),
  CONSTRAINT chk_quality_rule_threshold CHECK (threshold_minutes IS NULL OR threshold_minutes BETWEEN 1 AND 1440),
  CONSTRAINT chk_quality_rule_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS registration_edit_details (
  project_id BIGINT NOT NULL,
  emg_seq BIGINT NOT NULL,
  fields JSON NOT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (project_id, emg_seq),
  KEY idx_registration_edit_department (project_id, department_id),
  KEY idx_registration_edit_owner (project_id, owner_user_id),
  CONSTRAINT fk_registration_edit_patient FOREIGN KEY (project_id, emg_seq)
    REFERENCES patients(project_id, emg_seq) ON DELETE CASCADE,
  CONSTRAINT chk_registration_edit_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS registration_outcomes (
  sql_seq BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  emg_seq BIGINT NOT NULL,
  outcome_at DATETIME NOT NULL,
  status_code VARCHAR(32) NOT NULL DEFAULT '',
  department_code VARCHAR(100) NOT NULL DEFAULT '',
  bed_number VARCHAR(100) NOT NULL DEFAULT '',
  inpatient_number VARCHAR(100) NOT NULL DEFAULT '',
  description VARCHAR(500) NOT NULL DEFAULT '',
  nurse_user_id BIGINT NOT NULL DEFAULT 0,
  nurse_name VARCHAR(120) NOT NULL DEFAULT '',
  outcome_remark VARCHAR(1000) NOT NULL DEFAULT '',
  remark VARCHAR(1000) NOT NULL DEFAULT '',
  fields JSON NOT NULL,
  source_key VARCHAR(100) NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_registration_outcome_source (project_id, emg_seq, source_key),
  KEY idx_registration_outcome_patient (project_id, emg_seq, status, outcome_at, sql_seq),
  KEY idx_registration_outcome_department (project_id, department_id, status),
  KEY idx_registration_outcome_owner (project_id, owner_user_id, status),
  CONSTRAINT fk_registration_outcome_patient FOREIGN KEY (project_id, emg_seq)
    REFERENCES patients(project_id, emg_seq) ON DELETE CASCADE,
  CONSTRAINT chk_registration_outcome_status CHECK (status IN ('ACTIVE', 'DELETED')),
  CONSTRAINT chk_registration_outcome_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS room_observation_beds (
  bed_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  bed_num VARCHAR(64) NOT NULL,
  bed_place VARCHAR(150) NOT NULL DEFAULT '',
  bed_type VARCHAR(16) NOT NULL,
  order_num INT NOT NULL DEFAULT 0,
  emg_seq BIGINT NULL,
  assigned_at DATETIME NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_room_observation_bed_project_type_num (project_id, bed_type, bed_num),
  UNIQUE KEY uk_room_observation_bed_project_id (bed_id, project_id),
  UNIQUE KEY uk_room_observation_bed_patient (project_id, emg_seq),
  KEY idx_room_observation_bed_list (project_id, status, bed_type, order_num, bed_id),
  CONSTRAINT fk_room_observation_bed_patient
    FOREIGN KEY (project_id, emg_seq) REFERENCES patients(project_id, emg_seq) ON DELETE RESTRICT,
  CONSTRAINT chk_room_observation_bed_type CHECK (bed_type IN ('290', '291', '292', '293')),
  CONSTRAINT chk_room_observation_bed_status CHECK (status IN ('ACTIVE', 'DELETED')),
  CONSTRAINT chk_room_observation_bed_version CHECK (version > 0),
  CONSTRAINT chk_room_observation_bed_assignment CHECK (
    (emg_seq IS NULL AND assigned_at IS NULL) OR
    (emg_seq IS NOT NULL AND assigned_at IS NOT NULL)
  )
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS consultation_registrations (
  registration_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  emg_seq BIGINT NOT NULL,
  consultation_sequence VARCHAR(64) NOT NULL,
  consultant_employee_no VARCHAR(64) NOT NULL,
  diagnosis TEXT NOT NULL,
  topic TEXT NOT NULL,
  consultation_department_code VARCHAR(64) NOT NULL DEFAULT '',
  consultation_department_name VARCHAR(150) NOT NULL DEFAULT '',
  notified_at DATETIME NULL,
  source_system VARCHAR(20) NOT NULL,
  source_reference VARCHAR(128) NOT NULL DEFAULT '',
  sign_state VARCHAR(20) NOT NULL DEFAULT 'PENDING',
  signed_at DATETIME NULL,
  signed_by_user_id BIGINT NULL,
  signed_employee_no VARCHAR(64) NOT NULL DEFAULT '',
  signed_department_code VARCHAR(64) NOT NULL DEFAULT '',
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_consultation_registration_sequence (project_id, consultation_sequence),
  KEY idx_consultation_registration_queue (project_id, consultant_employee_no, status, sign_state, notified_at),
  KEY idx_consultation_registration_patient (project_id, emg_seq),
  KEY idx_consultation_registration_signer (signed_by_user_id),
  CONSTRAINT fk_consultation_registration_patient FOREIGN KEY (project_id, emg_seq) REFERENCES patients(project_id, emg_seq) ON DELETE RESTRICT,
  CONSTRAINT chk_consultation_registration_source CHECK (source_system IN ('EMIS', 'JINYUN')),
  CONSTRAINT chk_consultation_registration_sign_state CHECK (sign_state IN ('PENDING', 'SIGNED')),
  CONSTRAINT chk_consultation_registration_status CHECK (status IN ('ACTIVE', 'DELETED')),
  CONSTRAINT chk_consultation_registration_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS pre_triage_form_parameters (
  parameter_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  parameter_type VARCHAR(16) NOT NULL DEFAULT '1',
  param_code VARCHAR(80) NOT NULL,
  info VARCHAR(150) NOT NULL,
  is_required TINYINT(1) NOT NULL DEFAULT 0,
  is_show TINYINT(1) NOT NULL DEFAULT 1,
  is_alert TINYINT(1) NOT NULL DEFAULT 0,
  display_order INT NOT NULL DEFAULT 0,
  status VARCHAR(16) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_pre_triage_form_parameter (project_id, parameter_type, param_code),
  KEY idx_pre_triage_form_parameter_list (project_id, parameter_type, status, display_order),
  CONSTRAINT chk_pre_triage_form_parameter_code CHECK (param_code REGEXP '^[A-Za-z][A-Za-z0-9_]{0,79}$'),
  CONSTRAINT chk_pre_triage_form_parameter_status CHECK (status IN ('ACTIVE', 'DISABLED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS patient_health_education_items (
  item_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  item_no VARCHAR(64) NOT NULL,
  parent_no VARCHAR(64) NOT NULL DEFAULT '00100',
  item_name VARCHAR(255) NOT NULL,
  spell_code VARCHAR(100) NOT NULL DEFAULT '',
  enable_state TINYINT NOT NULL DEFAULT 1,
  show_order INT NOT NULL DEFAULT 0,
  content VARCHAR(4000) NOT NULL DEFAULT '',
  remark VARCHAR(2000) NOT NULL DEFAULT '',
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_patient_health_education_item (project_id, item_no),
  KEY idx_patient_health_education_parent (project_id, parent_no, enable_state, show_order, item_no),
  KEY idx_patient_health_education_item_department (project_id, department_id),
  KEY idx_patient_health_education_item_owner (project_id, owner_user_id),
  CONSTRAINT chk_patient_health_education_item_state CHECK (enable_state IN (0, 1, 3)),
  CONSTRAINT chk_patient_health_education_item_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS patient_health_education_records (
  education_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  emg_seq BIGINT NOT NULL,
  education_at DATETIME NOT NULL,
  education_content VARCHAR(2000) NOT NULL,
  education_item VARCHAR(2000) NOT NULL DEFAULT '',
  education_object VARCHAR(500) NOT NULL,
  education_timing VARCHAR(500) NOT NULL,
  education_method VARCHAR(500) NOT NULL,
  education_result VARCHAR(500) NOT NULL,
  remark VARCHAR(2000) NOT NULL DEFAULT '',
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_patient_health_education_project (education_id, project_id),
  KEY idx_patient_health_education_patient (project_id, emg_seq, status, education_at, education_id),
  KEY idx_patient_health_education_department (project_id, department_id, status),
  KEY idx_patient_health_education_owner (project_id, owner_user_id, status),
  CONSTRAINT fk_patient_health_education_patient
    FOREIGN KEY (project_id, emg_seq) REFERENCES patients(project_id, emg_seq) ON DELETE RESTRICT,
  CONSTRAINT chk_patient_health_education_status CHECK (status IN ('ACTIVE', 'DELETED')),
  CONSTRAINT chk_patient_health_education_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS patient_print_jobs (
  print_job_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  emg_seq BIGINT NOT NULL,
  print_type VARCHAR(32) NOT NULL,
  payload JSON NOT NULL,
  requested_by_user_id BIGINT NOT NULL,
  status VARCHAR(20) NOT NULL DEFAULT 'READY',
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_patient_print_job_project (print_job_id, project_id),
  KEY idx_patient_print_job_patient (project_id, emg_seq, print_type, create_time),
  KEY idx_patient_print_job_requester (requested_by_user_id, create_time),
  CONSTRAINT fk_patient_print_job_patient
    FOREIGN KEY (project_id, emg_seq) REFERENCES patients(project_id, emg_seq) ON DELETE RESTRICT,
  CONSTRAINT chk_patient_print_job_type CHECK (print_type IN ('WRISTBAND', 'MEDICAL_ORDER')),
  CONSTRAINT chk_patient_print_job_status CHECK (status IN ('READY', 'PRINTED', 'FAILED', 'CANCELLED')),
  CONSTRAINT chk_patient_print_job_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS medications (
  medication_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  drug_code VARCHAR(100) NOT NULL,
  drug_name VARCHAR(200) NOT NULL,
  generic_name VARCHAR(200) NULL,
  pinyin_code VARCHAR(100) NULL,
  specification VARCHAR(150) NULL,
  dosage_form VARCHAR(100) NULL,
  unit VARCHAR(50) NULL,
  manufacturer VARCHAR(255) NULL,
  approval_number VARCHAR(150) NULL,
  category VARCHAR(100) NULL,
  system_code VARCHAR(100) NOT NULL DEFAULT '',
  system_name VARCHAR(150) NOT NULL DEFAULT '',
  dose_unit VARCHAR(50) NOT NULL DEFAULT '',
  package_unit VARCHAR(50) NOT NULL DEFAULT '',
  conversion_ratio DECIMAL(14,4) NOT NULL DEFAULT 1,
  default_dosage DECIMAL(14,4) NOT NULL DEFAULT 0,
  default_route_code VARCHAR(100) NOT NULL DEFAULT '',
  default_route_name VARCHAR(150) NOT NULL DEFAULT '',
  default_frequency_code VARCHAR(100) NOT NULL DEFAULT '',
  default_frequency_name VARCHAR(150) NOT NULL DEFAULT '',
  price DECIMAL(14,4) NOT NULL DEFAULT 0,
  inventory_quantity DECIMAL(14,4) NOT NULL DEFAULT 0,
  skin_test_required TINYINT(1) NOT NULL DEFAULT 0,
  warning_flag INT NOT NULL DEFAULT 0,
  status CHAR(1) NOT NULL DEFAULT '0',
  remark VARCHAR(500) NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_medications_project_code (project_id, drug_code),
  KEY idx_medications_project_name (project_id, drug_name),
  KEY idx_medications_project_generic_name (project_id, generic_name),
  KEY idx_medications_project_pinyin (project_id, pinyin_code),
  KEY idx_medications_project_status (project_id, status, medication_id),
  KEY idx_medications_order_entry (project_id, status, system_code, drug_name),
  CONSTRAINT chk_medications_status CHECK (status IN ('0', '1'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS doctor_order_catalog_items (
  catalog_item_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  item_kind VARCHAR(16) NOT NULL,
  item_code VARCHAR(100) NOT NULL,
  item_name VARCHAR(200) NOT NULL,
  pinyin_code VARCHAR(100) NOT NULL DEFAULT '',
  system_code VARCHAR(100) NOT NULL DEFAULT '',
  system_name VARCHAR(150) NOT NULL DEFAULT '',
  specification VARCHAR(150) NOT NULL DEFAULT '',
  dosage_form VARCHAR(100) NOT NULL DEFAULT '',
  dosage_unit VARCHAR(50) NOT NULL DEFAULT '',
  quantity_unit VARCHAR(50) NOT NULL DEFAULT '',
  conversion_ratio DECIMAL(14,4) NOT NULL DEFAULT 1,
  default_dosage DECIMAL(14,4) NOT NULL DEFAULT 0,
  default_route_code VARCHAR(100) NOT NULL DEFAULT '',
  default_route_name VARCHAR(150) NOT NULL DEFAULT '',
  default_frequency_code VARCHAR(100) NOT NULL DEFAULT '',
  default_frequency_name VARCHAR(150) NOT NULL DEFAULT '',
  price DECIMAL(14,4) NOT NULL DEFAULT 0,
  skin_test_required TINYINT(1) NOT NULL DEFAULT 0,
  warning_flag INT NOT NULL DEFAULT 0,
  status CHAR(1) NOT NULL DEFAULT '0',
  remark VARCHAR(500) NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_doctor_order_catalog_code (project_id, item_kind, item_code),
  KEY idx_doctor_order_catalog_search (project_id, item_kind, status, system_code, item_name),
  CONSTRAINT chk_doctor_order_catalog_kind CHECK (item_kind IN ('SERVICE', 'TEXT')),
  CONSTRAINT chk_doctor_order_catalog_status CHECK (status IN ('0', '1'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS emergency_coordination_records (
  record_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  record_kind VARCHAR(32) NOT NULL,
  record_code VARCHAR(80) NOT NULL,
  emg_seq BIGINT NOT NULL,
  title VARCHAR(200) NOT NULL,
  status VARCHAR(32) NOT NULL,
  priority INT NOT NULL DEFAULT 3,
  current_node VARCHAR(100) NOT NULL DEFAULT '',
  location VARCHAR(150) NOT NULL DEFAULT '',
  assigned_user_id BIGINT NULL,
  department_id BIGINT NOT NULL DEFAULT 0,
  owner_user_id BIGINT NOT NULL DEFAULT 0,
  due_at DATETIME NULL,
  occurred_at DATETIME NOT NULL,
  closed_at DATETIME NULL,
  details JSON NOT NULL,
  version BIGINT NOT NULL DEFAULT 1,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_emergency_coordination_code (project_id, record_kind, record_code),
  UNIQUE KEY uk_emergency_coordination_record_project (record_id, project_id),
  KEY idx_emergency_coordination_patient (project_id, emg_seq, record_kind, status),
  KEY idx_emergency_coordination_worklist (project_id, record_kind, status, priority, due_at, record_id),
  KEY idx_emergency_coordination_scope (project_id, department_id, owner_user_id),
  KEY idx_emergency_coordination_assignee (project_id, assigned_user_id, status),
  CONSTRAINT fk_emergency_coordination_patient FOREIGN KEY (project_id, emg_seq) REFERENCES patients(project_id, emg_seq) ON DELETE RESTRICT,
  CONSTRAINT chk_emergency_coordination_kind CHECK (record_kind IN (
    'PATIENT_FLOW', 'TRIAGE_QUEUE', 'GREEN_PATHWAY', 'CRITICAL_VALUE', 'RESUSCITATION', 'DISPOSITION'
  )),
  CONSTRAINT chk_emergency_coordination_priority CHECK (priority BETWEEN 1 AND 5),
  CONSTRAINT chk_emergency_coordination_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS emergency_coordination_events (
  event_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  record_id BIGINT NOT NULL,
  event_type VARCHAR(64) NOT NULL,
  from_status VARCHAR(32) NOT NULL DEFAULT '',
  to_status VARCHAR(32) NOT NULL DEFAULT '',
  node VARCHAR(100) NOT NULL DEFAULT '',
  note VARCHAR(2000) NOT NULL DEFAULT '',
  details JSON NOT NULL,
  actor_user_id BIGINT NOT NULL,
  actor_name VARCHAR(100) NOT NULL DEFAULT '',
  event_at DATETIME NOT NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  KEY idx_emergency_coordination_event_timeline (project_id, record_id, event_at, event_id),
  KEY idx_emergency_coordination_event_actor (project_id, actor_user_id, event_at),
  CONSTRAINT fk_emergency_coordination_event_record FOREIGN KEY (record_id, project_id)
    REFERENCES emergency_coordination_records(record_id, project_id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS timeline_definitions (
  timeline_id BIGINT PRIMARY KEY AUTO_INCREMENT,
  project_id BIGINT NOT NULL,
  timeline_code VARCHAR(64) NOT NULL,
  timeline_name VARCHAR(120) NOT NULL,
  description VARCHAR(500) NOT NULL DEFAULT '',
  status VARCHAR(20) NOT NULL DEFAULT 'DRAFT',
  definition_json JSON NOT NULL,
  version BIGINT NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  update_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  UNIQUE KEY uk_timeline_definition_code (project_id, timeline_code),
  UNIQUE KEY uk_timeline_definition_project (timeline_id, project_id),
  KEY idx_timeline_definition_status (project_id, status, update_time, timeline_id),
  CONSTRAINT chk_timeline_definition_status CHECK (status IN ('DRAFT', 'PUBLISHED', 'DISABLED')),
  CONSTRAINT chk_timeline_definition_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- +goose Down

DROP TABLE IF EXISTS timeline_definitions;
DROP TABLE IF EXISTS emergency_coordination_events;
DROP TABLE IF EXISTS emergency_coordination_records;
DROP TABLE IF EXISTS doctor_order_catalog_items;
DROP TABLE IF EXISTS medications;
DROP TABLE IF EXISTS patient_print_jobs;
DROP TABLE IF EXISTS patient_health_education_records;
DROP TABLE IF EXISTS patient_health_education_items;
DROP TABLE IF EXISTS pre_triage_form_parameters;
DROP TABLE IF EXISTS consultation_registrations;
DROP TABLE IF EXISTS room_observation_beds;
DROP TABLE IF EXISTS registration_outcomes;
DROP TABLE IF EXISTS registration_edit_details;
DROP TABLE IF EXISTS quality_indicator_rules;
DROP TABLE IF EXISTS quality_indicator_reports;
DROP TABLE IF EXISTS personnel_morning_meetings;
DROP TABLE IF EXISTS personnel_handovers;
DROP TABLE IF EXISTS personnel_week_schedules;
DROP TABLE IF EXISTS personnel_shifts;
DROP TABLE IF EXISTS personnel_staff_profiles;
DROP TABLE IF EXISTS base_data_records;
DROP TABLE IF EXISTS base_data_model_fields;
DROP TABLE IF EXISTS base_data_models;
DROP TABLE IF EXISTS gradeform_records;
DROP TABLE IF EXISTS document_render_jobs;
DROP TABLE IF EXISTS documents;
DROP TABLE IF EXISTS document_template_permissions;
DROP TABLE IF EXISTS document_templates;
DROP TABLE IF EXISTS nurse_workstation_records;
DROP TABLE IF EXISTS equipment_repairs;
DROP TABLE IF EXISTS equipment_loans;
DROP TABLE IF EXISTS equipment_devices;
DROP TABLE IF EXISTS mass_casualty_members;
DROP TABLE IF EXISTS mass_casualty_coordinations;
DROP TABLE IF EXISTS mass_casualty_events;
DROP TABLE IF EXISTS triage_timeout_rules;
DROP TABLE IF EXISTS epidemiology_surveys;
DROP TABLE IF EXISTS infectious_registration_details;
DROP TABLE IF EXISTS fever_registration_details;
DROP TABLE IF EXISTS dog_vaccinations;
DROP TABLE IF EXISTS dog_injury_details;
DROP TABLE IF EXISTS general_registration_details;
DROP TABLE IF EXISTS registration_records;
DROP TABLE IF EXISTS patients;
DROP TABLE IF EXISTS audit_logs;
