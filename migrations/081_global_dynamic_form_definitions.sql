SET @dynamic_form_sql = (
  SELECT IF(
    COUNT(*)=0,
    'SELECT 1',
    CONCAT(
      'ALTER TABLE first_aid_dynamic_form_records ',
      GROUP_CONCAT(DISTINCT CONCAT('DROP FOREIGN KEY `', constraint_name, '`') SEPARATOR ', ')
    )
  )
  FROM information_schema.key_column_usage
  WHERE constraint_schema=DATABASE()
    AND table_name='first_aid_dynamic_form_records'
    AND referenced_table_name='first_aid_dynamic_forms'
);
PREPARE dynamic_form_statement FROM @dynamic_form_sql;
EXECUTE dynamic_form_statement;
DEALLOCATE PREPARE dynamic_form_statement;

DROP TABLE IF EXISTS dynamic_form_global_survivors_081;

CREATE TABLE dynamic_form_global_survivors_081 (
  form_code VARCHAR(64) NOT NULL,
  form_id VARCHAR(64) NOT NULL,
  project_id BIGINT NOT NULL,
  PRIMARY KEY (form_code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO dynamic_form_global_survivors_081(form_code, form_id, project_id)
SELECT candidate.form_code, candidate.form_id, candidate.project_id
FROM first_aid_dynamic_forms candidate
WHERE NOT EXISTS (
  SELECT 1
  FROM first_aid_dynamic_forms newer
  WHERE newer.form_code=candidate.form_code
    AND (
      newer.update_time>candidate.update_time
      OR (newer.update_time=candidate.update_time AND newer.version>candidate.version)
      OR (newer.update_time=candidate.update_time AND newer.version=candidate.version AND newer.project_id>candidate.project_id)
      OR (newer.update_time=candidate.update_time AND newer.version=candidate.version AND newer.project_id=candidate.project_id AND newer.form_id>candidate.form_id)
    )
);

UPDATE first_aid_dynamic_form_records record
JOIN first_aid_dynamic_forms source
  ON source.project_id=record.project_id AND source.form_id=record.form_id
JOIN dynamic_form_global_survivors_081 survivor
  ON survivor.form_code=source.form_code
SET record.form_id=survivor.form_id,
    record.form_code=survivor.form_code;

DELETE definition
FROM first_aid_dynamic_forms definition
JOIN dynamic_form_global_survivors_081 survivor
  ON survivor.form_code=definition.form_code
WHERE definition.form_id<>survivor.form_id
   OR definition.project_id<>survivor.project_id;

SET @dynamic_form_sql = IF(
  EXISTS(
    SELECT 1
    FROM information_schema.key_column_usage
    WHERE constraint_schema=DATABASE()
      AND table_name='first_aid_dynamic_forms'
      AND constraint_name='PRIMARY'
      AND column_name='project_id'
  ),
  'ALTER TABLE first_aid_dynamic_forms DROP PRIMARY KEY',
  'SELECT 1'
);
PREPARE dynamic_form_statement FROM @dynamic_form_sql;
EXECUTE dynamic_form_statement;
DEALLOCATE PREPARE dynamic_form_statement;

SET @dynamic_form_sql = IF(
  EXISTS(
    SELECT 1
    FROM information_schema.statistics
    WHERE table_schema=DATABASE()
      AND table_name='first_aid_dynamic_forms'
      AND index_name='uk_first_aid_form_project_code'
  ),
  'ALTER TABLE first_aid_dynamic_forms DROP INDEX uk_first_aid_form_project_code',
  'SELECT 1'
);
PREPARE dynamic_form_statement FROM @dynamic_form_sql;
EXECUTE dynamic_form_statement;
DEALLOCATE PREPARE dynamic_form_statement;

SET @dynamic_form_sql = IF(
  EXISTS(
    SELECT 1
    FROM information_schema.statistics
    WHERE table_schema=DATABASE()
      AND table_name='first_aid_dynamic_forms'
      AND index_name='idx_first_aid_form_owner_project'
  ),
  'SELECT 1',
  'ALTER TABLE first_aid_dynamic_forms ADD KEY idx_first_aid_form_owner_project (project_id)'
);
PREPARE dynamic_form_statement FROM @dynamic_form_sql;
EXECUTE dynamic_form_statement;
DEALLOCATE PREPARE dynamic_form_statement;

SET @dynamic_form_sql = IF(
  EXISTS(
    SELECT 1
    FROM information_schema.statistics
    WHERE table_schema=DATABASE()
      AND table_name='first_aid_dynamic_forms'
      AND index_name='idx_first_aid_form_project_status'
  ),
  'ALTER TABLE first_aid_dynamic_forms DROP INDEX idx_first_aid_form_project_status',
  'SELECT 1'
);
PREPARE dynamic_form_statement FROM @dynamic_form_sql;
EXECUTE dynamic_form_statement;
DEALLOCATE PREPARE dynamic_form_statement;

SET @dynamic_form_sql = IF(
  EXISTS(
    SELECT 1
    FROM information_schema.table_constraints
    WHERE constraint_schema=DATABASE()
      AND table_name='first_aid_dynamic_forms'
      AND constraint_type='PRIMARY KEY'
  ),
  'SELECT 1',
  'ALTER TABLE first_aid_dynamic_forms ADD PRIMARY KEY (form_id)'
);
PREPARE dynamic_form_statement FROM @dynamic_form_sql;
EXECUTE dynamic_form_statement;
DEALLOCATE PREPARE dynamic_form_statement;

SET @dynamic_form_sql = IF(
  EXISTS(
    SELECT 1
    FROM information_schema.statistics
    WHERE table_schema=DATABASE()
      AND table_name='first_aid_dynamic_forms'
      AND index_name='uk_first_aid_form_code'
  ),
  'SELECT 1',
  'ALTER TABLE first_aid_dynamic_forms ADD UNIQUE KEY uk_first_aid_form_code (form_code)'
);
PREPARE dynamic_form_statement FROM @dynamic_form_sql;
EXECUTE dynamic_form_statement;
DEALLOCATE PREPARE dynamic_form_statement;

SET @dynamic_form_sql = IF(
  EXISTS(
    SELECT 1
    FROM information_schema.statistics
    WHERE table_schema=DATABASE()
      AND table_name='first_aid_dynamic_forms'
      AND index_name='idx_first_aid_form_status'
  ),
  'SELECT 1',
  'ALTER TABLE first_aid_dynamic_forms ADD KEY idx_first_aid_form_status (status, update_time)'
);
PREPARE dynamic_form_statement FROM @dynamic_form_sql;
EXECUTE dynamic_form_statement;
DEALLOCATE PREPARE dynamic_form_statement;

SET @dynamic_form_sql = IF(
  EXISTS(
    SELECT 1
    FROM information_schema.statistics
    WHERE table_schema=DATABASE()
      AND table_name='first_aid_dynamic_form_records'
      AND index_name='idx_first_aid_record_global_form'
  ),
  'SELECT 1',
  'ALTER TABLE first_aid_dynamic_form_records ADD KEY idx_first_aid_record_global_form (form_id, status, update_time)'
);
PREPARE dynamic_form_statement FROM @dynamic_form_sql;
EXECUTE dynamic_form_statement;
DEALLOCATE PREPARE dynamic_form_statement;

SET @dynamic_form_sql = IF(
  EXISTS(
    SELECT 1
    FROM information_schema.table_constraints
    WHERE constraint_schema=DATABASE()
      AND table_name='first_aid_dynamic_form_records'
      AND constraint_name='fk_first_aid_record_global_form'
  ),
  'SELECT 1',
  'ALTER TABLE first_aid_dynamic_form_records ADD CONSTRAINT fk_first_aid_record_global_form FOREIGN KEY (form_id) REFERENCES first_aid_dynamic_forms(form_id) ON DELETE RESTRICT'
);
PREPARE dynamic_form_statement FROM @dynamic_form_sql;
EXECUTE dynamic_form_statement;
DEALLOCATE PREPARE dynamic_form_statement;

DROP TABLE dynamic_form_global_survivors_081;
