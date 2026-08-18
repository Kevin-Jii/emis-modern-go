-- +goose Up
DROP PROCEDURE IF EXISTS guard_store_scoped_appointment_migration;
-- +goose StatementBegin
CREATE PROCEDURE guard_store_scoped_appointment_migration()
BEGIN
  IF EXISTS (
    SELECT 1 FROM resources WHERE aesthetic_store_id IS NULL LIMIT 1
  ) THEN
    SIGNAL SQLSTATE '45000'
      SET MESSAGE_TEXT = 'assign every appointment resource to an aesthetic store before applying migration 015';
  END IF;

  IF EXISTS (
    SELECT 1
    FROM resource_work_schedules ws
    JOIN resources r ON r.project_id=ws.project_id AND r.resource_id=ws.resource_id
    WHERE ws.aesthetic_store_id IS NOT NULL AND ws.aesthetic_store_id<>r.aesthetic_store_id
    LIMIT 1
  ) THEN
    SIGNAL SQLSTATE '45000'
      SET MESSAGE_TEXT = 'resource work schedule store does not match its resource before applying migration 015';
  END IF;

  IF EXISTS (
    SELECT 1
    FROM appointments a
    LEFT JOIN appointment_resources ar
      ON ar.project_id=a.project_id AND ar.appointment_id=a.appointment_id
    WHERE ar.appointment_resource_id IS NULL
    LIMIT 1
  ) THEN
    SIGNAL SQLSTATE '45000'
      SET MESSAGE_TEXT = 'every historical appointment must have at least one resource before applying migration 015';
  END IF;

  IF EXISTS (
    SELECT 1
    FROM appointment_resources ar
    JOIN resources r ON r.project_id=ar.project_id AND r.resource_id=ar.resource_id
    GROUP BY ar.project_id, ar.appointment_id
    HAVING COUNT(DISTINCT r.aesthetic_store_id)<>1
    LIMIT 1
  ) THEN
    SIGNAL SQLSTATE '45000'
      SET MESSAGE_TEXT = 'historical appointment resources span multiple stores before applying migration 015';
  END IF;
END;
-- +goose StatementEnd
CALL guard_store_scoped_appointment_migration();
DROP PROCEDURE guard_store_scoped_appointment_migration;

ALTER TABLE appointments
  ADD COLUMN service_store_id BIGINT UNSIGNED NULL AFTER customer_id;

UPDATE appointments a
JOIN (
  SELECT ar.project_id, ar.appointment_id, MIN(r.aesthetic_store_id) AS service_store_id
  FROM appointment_resources ar
  JOIN resources r ON r.project_id=ar.project_id AND r.resource_id=ar.resource_id
  GROUP BY ar.project_id, ar.appointment_id
) scoped ON scoped.project_id=a.project_id AND scoped.appointment_id=a.appointment_id
SET a.service_store_id=scoped.service_store_id;

UPDATE resource_work_schedules ws
JOIN resources r ON r.project_id=ws.project_id AND r.resource_id=ws.resource_id
SET ws.aesthetic_store_id=r.aesthetic_store_id
WHERE ws.aesthetic_store_id IS NULL;

ALTER TABLE resource_work_schedules
  DROP FOREIGN KEY fk_work_schedules_employee,
  DROP FOREIGN KEY fk_work_schedules_shift,
  DROP FOREIGN KEY fk_work_schedules_resource_store,
  DROP FOREIGN KEY fk_work_schedules_aesthetic_store;

ALTER TABLE resources
  DROP FOREIGN KEY fk_resources_aesthetic_store;

ALTER TABLE appointments
  MODIFY COLUMN service_store_id BIGINT UNSIGNED NOT NULL,
  ADD UNIQUE KEY uk_appointments_store_scope (project_id, appointment_id, service_store_id),
  ADD KEY idx_appointments_store_schedule (project_id, service_store_id, scheduled_start, status),
  ADD CONSTRAINT fk_appointments_service_store FOREIGN KEY (project_id, service_store_id)
    REFERENCES aesthetic_stores(project_id, aesthetic_store_id) ON DELETE RESTRICT;

ALTER TABLE resources
  MODIFY COLUMN aesthetic_store_id BIGINT UNSIGNED NOT NULL;

ALTER TABLE resource_work_schedules
  MODIFY COLUMN aesthetic_store_id BIGINT UNSIGNED NOT NULL;

ALTER TABLE resources
  ADD CONSTRAINT fk_resources_aesthetic_store FOREIGN KEY (project_id, aesthetic_store_id)
    REFERENCES aesthetic_stores(project_id, aesthetic_store_id) ON DELETE RESTRICT;

ALTER TABLE resource_work_schedules
  ADD CONSTRAINT fk_work_schedules_aesthetic_store FOREIGN KEY (project_id, aesthetic_store_id)
    REFERENCES aesthetic_stores(project_id, aesthetic_store_id) ON DELETE RESTRICT,
  ADD CONSTRAINT fk_work_schedules_resource_store
    FOREIGN KEY (project_id, resource_id, aesthetic_store_id)
    REFERENCES resources(project_id, resource_id, aesthetic_store_id)
    ON DELETE RESTRICT,
  ADD CONSTRAINT fk_work_schedules_shift
    FOREIGN KEY (project_id, shift_definition_id, aesthetic_store_id)
    REFERENCES shift_definitions(project_id, shift_definition_id, aesthetic_store_id)
    ON DELETE RESTRICT,
  ADD CONSTRAINT fk_work_schedules_employee
    FOREIGN KEY (project_id, employee_schedule_id, aesthetic_store_id, shift_definition_id)
    REFERENCES employee_schedules(
      project_id, employee_schedule_id, aesthetic_store_id, shift_definition_id
    ) ON DELETE RESTRICT;

ALTER TABLE appointment_resources
  ADD COLUMN service_store_id BIGINT UNSIGNED NULL AFTER appointment_id;

UPDATE appointment_resources ar
JOIN appointments a ON a.project_id=ar.project_id AND a.appointment_id=ar.appointment_id
SET ar.service_store_id=a.service_store_id;

ALTER TABLE appointment_resources
  MODIFY COLUMN service_store_id BIGINT UNSIGNED NOT NULL,
  ADD KEY idx_appointment_resources_store (project_id, service_store_id, reservation_status),
  ADD CONSTRAINT fk_appointment_resources_appointment_store
    FOREIGN KEY (project_id, appointment_id, service_store_id)
    REFERENCES appointments(project_id, appointment_id, service_store_id) ON DELETE CASCADE,
  ADD CONSTRAINT fk_appointment_resources_resource_store
    FOREIGN KEY (project_id, resource_id, service_store_id)
    REFERENCES resources(project_id, resource_id, aesthetic_store_id) ON DELETE RESTRICT;

-- +goose Down
ALTER TABLE appointment_resources
  DROP FOREIGN KEY fk_appointment_resources_resource_store,
  DROP FOREIGN KEY fk_appointment_resources_appointment_store,
  DROP INDEX idx_appointment_resources_store,
  DROP COLUMN service_store_id;

ALTER TABLE resource_work_schedules
  DROP FOREIGN KEY fk_work_schedules_employee,
  DROP FOREIGN KEY fk_work_schedules_shift,
  DROP FOREIGN KEY fk_work_schedules_resource_store,
  DROP FOREIGN KEY fk_work_schedules_aesthetic_store;

ALTER TABLE resources
  DROP FOREIGN KEY fk_resources_aesthetic_store;

ALTER TABLE resource_work_schedules
  MODIFY COLUMN aesthetic_store_id BIGINT UNSIGNED NULL;

ALTER TABLE resources
  MODIFY COLUMN aesthetic_store_id BIGINT UNSIGNED NULL;

ALTER TABLE resources
  ADD CONSTRAINT fk_resources_aesthetic_store FOREIGN KEY (project_id, aesthetic_store_id)
    REFERENCES aesthetic_stores(project_id, aesthetic_store_id) ON DELETE RESTRICT;

ALTER TABLE resource_work_schedules
  ADD CONSTRAINT fk_work_schedules_aesthetic_store FOREIGN KEY (project_id, aesthetic_store_id)
    REFERENCES aesthetic_stores(project_id, aesthetic_store_id) ON DELETE RESTRICT,
  ADD CONSTRAINT fk_work_schedules_resource_store
    FOREIGN KEY (project_id, resource_id, aesthetic_store_id)
    REFERENCES resources(project_id, resource_id, aesthetic_store_id)
    ON DELETE RESTRICT,
  ADD CONSTRAINT fk_work_schedules_shift
    FOREIGN KEY (project_id, shift_definition_id, aesthetic_store_id)
    REFERENCES shift_definitions(project_id, shift_definition_id, aesthetic_store_id)
    ON DELETE RESTRICT,
  ADD CONSTRAINT fk_work_schedules_employee
    FOREIGN KEY (project_id, employee_schedule_id, aesthetic_store_id, shift_definition_id)
    REFERENCES employee_schedules(
      project_id, employee_schedule_id, aesthetic_store_id, shift_definition_id
    ) ON DELETE RESTRICT;

ALTER TABLE appointments
  DROP FOREIGN KEY fk_appointments_service_store,
  DROP INDEX idx_appointments_store_schedule,
  DROP INDEX uk_appointments_store_scope,
  DROP COLUMN service_store_id;
