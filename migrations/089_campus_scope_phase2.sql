-- +goose Up

-- 三级模型二期（docs/campus-model-plan.md 3.2/7）：角色与部门的院区限定，
-- 拍板多对多关联表（与一期 user_campuses/project_menu_campuses 同风格）。
-- 只加表不改旧表：角色/部门无记录 = 通用（全部院区生效），存量零回填；
-- 当前院区下只生效本院区+通用角色，部门范围限定本院区部门。
-- 回滚见 Down（或停用新代码，关联表留存无害）。

CREATE TABLE IF NOT EXISTS role_campuses (
  role_id     BIGINT NOT NULL,
  campus_id   BIGINT NOT NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (role_id, campus_id),
  KEY idx_role_campuses_campus_id (campus_id)
);

CREATE TABLE IF NOT EXISTS department_campuses (
  dept_id     BIGINT NOT NULL,
  campus_id   BIGINT NOT NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (dept_id, campus_id),
  KEY idx_department_campuses_campus_id (campus_id)
);

-- +goose Down

DROP TABLE IF EXISTS department_campuses;
DROP TABLE IF EXISTS role_campuses;
