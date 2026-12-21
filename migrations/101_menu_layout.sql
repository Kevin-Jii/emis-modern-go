-- +goose Up

-- 菜单布局字段：standard=带左侧菜单的常规页（默认，存量不变）；
-- fullscreen=单页全屏（无左侧菜单，如预检分诊工作台）；
-- bigscreen=数据大屏（无左侧菜单，如急诊首页大屏）。
-- project_menus（session/legacy 路由下发）与
-- project_business_application_menus（应用中心导航下发）两表同口径，
-- 否则前端从应用菜单进入首页/预检时拿不到布局。
-- 代码在迁移未跑时降级 standard 读取、standard 写入照常，
-- 显式 fullscreen/bigscreen 写入报错提示先跑本迁移。

ALTER TABLE project_menus
  ADD COLUMN layout VARCHAR(16) NOT NULL DEFAULT 'standard'
    COMMENT '菜单布局 standard/fullscreen/bigscreen' AFTER status;

ALTER TABLE project_business_application_menus
  ADD COLUMN layout VARCHAR(16) NOT NULL DEFAULT 'standard'
    COMMENT '菜单布局 standard/fullscreen/bigscreen' AFTER patient_context_required;

-- 种子：急诊首页（023/098，path home/dashboard、menu_key
-- emergency-homepage-dashboard）设 bigscreen；预检分诊工作台入口
-- 预检登记（050，path pre-triage/register、menu_key
-- pre-triage-registration、path /triage/pre-registration）设 fullscreen。
-- 预检其余子页（患者列表/群伤/分级/绿色通道/提醒/设备）保持 standard，
-- 需要全屏时在菜单管理里逐项改 layout。

UPDATE project_menus
SET layout = 'bigscreen'
WHERE path = 'home/dashboard';

UPDATE project_business_application_menus
SET layout = 'bigscreen'
WHERE menu_key = 'emergency-homepage-dashboard'
   OR path = '/home/dashboard';

UPDATE project_menus
SET layout = 'fullscreen'
WHERE path = 'pre-triage/register';

UPDATE project_business_application_menus
SET layout = 'fullscreen'
WHERE menu_key = 'pre-triage-registration'
   OR path = '/triage/pre-registration';

-- +goose Down

ALTER TABLE project_business_application_menus
  DROP COLUMN layout;

ALTER TABLE project_menus
  DROP COLUMN layout;
