-- +goose Up
ALTER TABLE aesthetic_stores
  DROP CHECK chk_aesthetic_stores_external_id,
  DROP INDEX uk_aesthetic_stores_external_store,
  MODIFY COLUMN external_store_id BIGINT NULL COMMENT 'Deprecated platform store projection; use aesthetic_store_platform_mappings';

CREATE TABLE aesthetic_store_platform_mappings (
  platform_store_mapping_id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  project_id BIGINT NOT NULL COMMENT 'External platform project identifier; intentionally no foreign key',
  aesthetic_store_id BIGINT UNSIGNED NOT NULL,
  platform_store_id BIGINT NOT NULL COMMENT 'External platform store identifier; intentionally no cross-service foreign key',
  platform_org_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform organization identifier; intentionally no cross-service foreign key',
  platform_department_id BIGINT NOT NULL DEFAULT 0 COMMENT 'External platform department identifier; intentionally no cross-service foreign key',
  status VARCHAR(24) NOT NULL DEFAULT 'ACTIVE',
  version BIGINT UNSIGNED NOT NULL DEFAULT 1,
  created_by BIGINT NOT NULL DEFAULT 0,
  updated_by BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
  PRIMARY KEY (platform_store_mapping_id),
  UNIQUE KEY uk_store_platform_mappings_project_id (project_id, platform_store_mapping_id),
  UNIQUE KEY uk_store_platform_mappings_local_store (project_id, aesthetic_store_id),
  UNIQUE KEY uk_store_platform_mappings_platform_store (project_id, platform_store_id),
  KEY idx_store_platform_mappings_org (project_id, platform_org_id, platform_department_id, status),
  CONSTRAINT fk_store_platform_mappings_local_store FOREIGN KEY (project_id, aesthetic_store_id)
    REFERENCES aesthetic_stores(project_id, aesthetic_store_id) ON DELETE RESTRICT,
  CONSTRAINT chk_store_platform_mappings_platform_store CHECK (platform_store_id > 0),
  CONSTRAINT chk_store_platform_mappings_version CHECK (version > 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
COMMENT='Independent mapping between aesthetic stores and platform organization identifiers';

INSERT INTO aesthetic_store_platform_mappings(
  project_id,aesthetic_store_id,platform_store_id,platform_org_id,platform_department_id,
  status,version,created_by,updated_by,created_at,updated_at
)
SELECT project_id,aesthetic_store_id,external_store_id,external_org_id,external_department_id,
       status,1,created_by,updated_by,created_at,updated_at
FROM aesthetic_stores
WHERE external_store_id IS NOT NULL AND external_store_id > 0;

-- +goose Down
UPDATE aesthetic_stores s
JOIN aesthetic_store_platform_mappings m
  ON m.project_id=s.project_id AND m.aesthetic_store_id=s.aesthetic_store_id
SET s.external_store_id=m.platform_store_id,
    s.external_org_id=m.platform_org_id,
    s.external_department_id=m.platform_department_id;

DROP TABLE aesthetic_store_platform_mappings;

UPDATE aesthetic_stores
SET external_store_id=7000000000000000000+aesthetic_store_id
WHERE external_store_id IS NULL;

ALTER TABLE aesthetic_stores
  MODIFY COLUMN external_store_id BIGINT NOT NULL COMMENT 'External platform store identifier; intentionally no foreign key',
  ADD UNIQUE KEY uk_aesthetic_stores_external_store (project_id, external_store_id),
  ADD CONSTRAINT chk_aesthetic_stores_external_id CHECK (external_store_id > 0);
