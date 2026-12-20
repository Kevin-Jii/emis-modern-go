-- +goose Up

-- 三级模型一期（docs/campus-model-plan.md 3.1）：用户院区归属与菜单适用院区。
-- 只加表不改旧表：用户无归属记录 = 不受院区收窄；菜单无适用院区记录 = 全部院区适用，
-- 存量零回填。回滚见 Down（或停用新代码，关联表留存无害）。

CREATE TABLE IF NOT EXISTS user_campuses (
  user_id     BIGINT NOT NULL,
  campus_id   BIGINT NOT NULL,
  is_default  TINYINT(1) NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (user_id, campus_id),
  KEY idx_user_campuses_campus_id (campus_id)
);

CREATE TABLE IF NOT EXISTS project_menu_campuses (
  menu_id     BIGINT NOT NULL,
  campus_id   BIGINT NOT NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (menu_id, campus_id),
  KEY idx_project_menu_campuses_campus_id (campus_id)
);

-- +goose Down

DROP TABLE IF EXISTS project_menu_campuses;
DROP TABLE IF EXISTS user_campuses;
