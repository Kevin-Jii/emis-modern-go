-- The room-observation module owns bed inventory and current assignments.
-- Patient demographics and encounter facts remain in the existing patients
-- table. No synthetic beds or clinical assignments are seeded here.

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
  UNIQUE KEY uk_room_observation_bed_project_num (project_id, bed_num),
  UNIQUE KEY uk_room_observation_bed_project_id (bed_id, project_id),
  UNIQUE KEY uk_room_observation_bed_patient (project_id, emg_seq),
  KEY idx_room_observation_bed_list (project_id, status, bed_type, order_num, bed_id),
  CONSTRAINT fk_room_observation_bed_project
    FOREIGN KEY (project_id) REFERENCES projects(project_id) ON DELETE CASCADE,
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
