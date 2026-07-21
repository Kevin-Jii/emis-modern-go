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
  CONSTRAINT fk_quality_report_project FOREIGN KEY (project_id) REFERENCES projects(project_id) ON DELETE CASCADE,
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

INSERT INTO quality_indicator_reports (
  project_id, report_code, report_name, chart_type,
  table_enabled, export_enabled, pagination_enabled, status, version
)
SELECT
  p.project_id, 'QUALITY_INDICATOR', '急诊质量指标', '1',
  1, 1, 1, 'ACTIVE', 1
FROM projects p
LEFT JOIN quality_indicator_reports existing
  ON existing.project_id = p.project_id
 AND existing.report_code = 'QUALITY_INDICATOR'
WHERE existing.report_id IS NULL;

INSERT INTO quality_indicator_rules (
  project_id, report_id, indicator_code, indicator_name, description,
  source_table, event_field, numerator_rule, denominator_rule,
  metric_type, unit, threshold_minutes, configuration_status,
  unconfigured_reason, display_order, version
)
SELECT
  reports.project_id,
  reports.report_id,
  seed.indicator_code,
  seed.indicator_name,
  seed.description,
  seed.source_table,
  seed.event_field,
  seed.numerator_rule,
  seed.denominator_rule,
  seed.metric_type,
  seed.unit,
  seed.threshold_minutes,
  seed.configuration_status,
  seed.unconfigured_reason,
  seed.display_order,
  1
FROM quality_indicator_reports reports
JOIN (
  SELECT
    'EMERGENCY_TRIAGE_COUNT' AS indicator_code,
    '预检分诊人次' AS indicator_name,
    '统计查询区间内 patients.emg_dat 非空的当前项目患者记录。' AS description,
    'PATIENTS' AS source_table,
    'EMG_DAT' AS event_field,
    'HAS_EMG_DAT' AS numerator_rule,
    'HAS_EMG_DAT' AS denominator_rule,
    'COUNT' AS metric_type,
    '人次' AS unit,
    NULL AS threshold_minutes,
    'CONFIGURED' AS configuration_status,
    '' AS unconfigured_reason,
    10 AS display_order
  UNION ALL SELECT
    'TRIAGE_TO_VISIT_WITHIN_TARGET_RATE',
    '分诊后目标时间内就诊率',
    '候选字段为 patients.emg_dat 与 patients.jzsj；项目目标时限和字段完整性契约确认后方可启用。',
    'PATIENTS', 'EMG_DAT', 'HAS_VISIT_WITHIN_THRESHOLD', 'HAS_EMG_DAT',
    'RATE', '%', NULL, 'UNCONFIGURED',
    '项目尚未配置目标分钟数，且 jzsj 的完整性口径未确认。', 20
  UNION ALL SELECT
    'EMERGENCY_OBSERVATION_RATE',
    '急诊留观率',
    '现有患者表包含留观床位和治疗时长字段，但历史入观、出观状态口径尚未确认。',
    'PATIENTS', 'EMG_DAT', '', '',
    'RATE', '%', NULL, 'UNCONFIGURED',
    '留观分子事件和急诊就诊分母口径尚未由项目确认。', 30
  UNION ALL SELECT
    'EMERGENCY_MORTALITY_RATE',
    '急诊死亡率',
    '现有患者表包含转归字段，但项目转归代码字典尚未确认。',
    'PATIENTS', 'EMG_DAT', '', '',
    'RATE', '%', NULL, 'UNCONFIGURED',
    '死亡转归代码与纳入分母尚未由项目确认。', 40
) seed ON 1 = 1
LEFT JOIN quality_indicator_rules existing
  ON existing.project_id = reports.project_id
 AND existing.report_id = reports.report_id
 AND existing.indicator_code = seed.indicator_code
WHERE reports.report_code = 'QUALITY_INDICATOR'
  AND reports.status = 'ACTIVE'
  AND existing.indicator_id IS NULL;
