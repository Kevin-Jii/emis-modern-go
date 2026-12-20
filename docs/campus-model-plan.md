# 项目-院区-菜单三级模型分期改造方案

> 背景：同一医院多分院（院区）数据互通、汇总；各院区使用的路由与菜单不同。
> 目标不是一院区一项目实例复制，而是在同一项目内引入院区维度，
> 使菜单、角色、部门、数据范围逐步可按院区分开，同时保留跨院区汇总能力。

## 1. 现状与风险（2026-12-21 筛查）

当前隔离维度是「项目」，不是「院区」：

| 对象 | 现状归属 | 问题 |
| --- | --- | --- |
| 院区 `campuses` | 只有 code/name/enabled；与项目多对多绑定 `campus_projects` | 院区只是项目分组标签，不参与任何隔离 |
| 菜单 `project_menus` | 只有 `project_id` | 多院区菜单混在同一棵树，靠命名区分；改一处影响全部院区 |
| 角色 `roles` | 只有 `project_id`（0=平台级），唯一键 `(project_id, role_key)` | 无法表达「角色只属于某院区」 |
| 角色-菜单授权 `role_menu_permissions` | role+menu+权限位掩码 | 授权树分不清院区 |
| 部门 `departments` | 只有 `project_id` | 多院区部门同树，靠划分勉强隔离 |
| 用户 `users` | 无院区归属，只有 hospital_code/rdn/name 自由文本 | 无法做「登录只看本院区」 |
| 数据范围 | 角色 data_scope + 部门集合 | `ALL` 直接看全部院区；部门配错一格串院区 |
| 业务数据 | 按 `project_id` 隔离 | 无院区维度，无法按院区过滤/汇总 |

运行时院区仅两个作用：`bound=1` 项目列表要求项目绑定到任一启用院区（存在性门槛，
不按用户院区过滤）；应用中心跨院区复制拿院区名做来源标注。
菜单消费链 `GET /projects/{id}/session` 无院区参数，也无处可传。

风险：菜单混杂、角色不分院区、数据串院区、路由冲突、停用院区不停数据。

## 2. 目标模型

三级维度：`项目（业务系统） × 院区（组织/租户） × 菜单/角色/部门/数据`。

- **项目**：业务系统实例（如急诊综合系统），一份代码、一套路由组件。
- **院区**：同一医院分院，是组织与数据维度；项目通过 `campus_projects` 服务多个院区。
- **菜单**：属于项目，可限定适用院区集合；未限定 = 全部院区适用（兼容存量）。
- **用户**：可归属多个院区，有一个默认院区；登录后选定「当前院区」形成会话上下文。
- **角色/部门**（二期）：属于项目，可限定院区；授权与数据范围按当前院区收窄。
- **业务数据**（三期）：带 `campus_id`，查询默认当前院区，汇总角色可跨院区聚合。

核心原则：

1. **兼容优先**：未配置院区归属的用户、未限定院区的菜单，行为与改造前一致，
   存量系统零停机升级；配置了才收窄。
2. **服务端为准**：院区过滤在 platform 服务端执行，前端/桌面端只传当前院区，
   不靠前端隐藏做隔离。
3. **当前院区是会话上下文**，不是长期令牌属性：同一用户可切换院区，
   每次请求以 `campusId` 参数（或后续请求头）声明，服务端校验用户归属后生效。
4. **汇总与隔离并存**：跨院区汇总走显式权限（如平台管理员/汇总角色），
   不靠把数据范围开成 `ALL`。

## 3. campus_id 维度设计

### 3.1 一期新增表（迁移 `088_campus_scope_phase1.sql`）

```sql
-- 用户院区归属（多对多，一个默认）
CREATE TABLE user_campuses (
  user_id    BIGINT NOT NULL,
  campus_id  BIGINT NOT NULL,
  is_default TINYINT(1) NOT NULL DEFAULT 0,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (user_id, campus_id),
  KEY idx_user_campuses_campus_id (campus_id)
);

-- 菜单适用院区（多对多；无记录 = 全部院区适用）
CREATE TABLE project_menu_campuses (
  menu_id   BIGINT NOT NULL,
  campus_id BIGINT NOT NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (menu_id, campus_id),
  KEY idx_project_menu_campuses_campus_id (campus_id)
);
```

选关联表而非 JSON/逗号字段：可索引、可反查「某院区有哪些菜单/用户」、
与现有 `campus_projects` 风格一致；菜单适用院区为空集表示全部，
避免存量菜单逐条回填。

### 3.2 二期表（迁移 `089_campus_scope_phase2.sql`，已拍板多对多）

```sql
-- 角色院区限定（多对多；无记录 = 通用角色，全部院区生效）
CREATE TABLE role_campuses (
  role_id     BIGINT NOT NULL,
  campus_id   BIGINT NOT NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (role_id, campus_id),
  KEY idx_role_campuses_campus_id (campus_id)
);

-- 部门院区限定（多对多；无记录 = 通用部门，全部院区适用）
CREATE TABLE department_campuses (
  dept_id     BIGINT NOT NULL,
  campus_id   BIGINT NOT NULL,
  create_time DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (dept_id, campus_id),
  KEY idx_department_campuses_campus_id (campus_id)
);
```

拍板结论：角色/部门均用多对多关联表（不用单值 `campus_id`），
与一期 `user_campuses`/`project_menu_campuses` 同风格；空集 = 通用，
兼容存量零回填。
- 业务表加 `campus_id BIGINT NOT NULL DEFAULT 0` + 复合索引 `(project_id, campus_id, ...)`，
  0 表示未归属/全院通用，汇总查询显式包含。

## 4. 用户院区归属

- 管理端（桌面端用户编辑）维护用户院区多选 + 默认院区。
- `GET /api/v1/auth/me`、登录响应、用户列表/详情返回 `campusIds`、`defaultCampusId`。
- 用户无任何院区归属 = 不受院区收窄（兼容存量与平台管理员）；
  一旦配置归属，其可见项目、菜单按归属院区收窄。
- 默认院区必须在归属集合内；删除院区/解绑时清理归属与默认标记。

## 5. 登录选院区与会话上下文

- 登录本身不强制选院区：登录响应带用户院区列表与默认院区，
  客户端（桌面端工作台）提供院区切换器，当前院区持久化在本机偏好。
- 请求声明当前院区：`?campusId=`（一期，session/portal/项目列表/旧版菜单接口）；
  三期起 `X-Campus-ID` 请求头优先、参数兼容，跳板 URL 透传 `campus_id`。
- 服务端校验：声明的院区必须在用户归属内（无归属用户不限），
  否则 403；未声明时用默认院区（无默认取第一个归属；无归属为 0=不限）。
- 项目会话：当前院区下项目必须绑定该院区（`campus_projects`），否则 403，
  防止从 A 院区上下文进入只服务 B 院区的项目。

## 6. 按院区过滤（一期范围）

| 入口 | 一期行为 |
| --- | --- |
| `GET /api/v1/projects?bound=1` | 有归属用户只返回其院区绑定的项目；带 `campusId` 只返回该院区项目 |
| `GET /api/v1/projects/{id}/session?campusId=` | 菜单按适用院区过滤（空=全部；父级目录因下级可见而保留）；响应带 `campusId` 与用户院区列表 |
| `GET /api/v1/portal/menus?campusId=` | 响应带当前院区上下文（平台菜单本身不分院区） |
| 旧版菜单接口 | 同 session 口径接受 `campusId` |
| 菜单管理 CRUD | 菜单可维护适用院区 `campusIds`，列表返回该字段 |
| 用户管理 CRUD | 用户可维护 `campusIds` + `defaultCampusId` |
| `GET /api/v1/campuses` | 院区目录（桌面端选择器/配置界面用） |

桌面端一期：工作台院区切换器（当前院区持久化、跳板透传 `campus_id`）、
用户编辑院区多选、菜单编辑适用院区多选、院区配置里查看/配置该院区菜单。

## 7. 分期

### 一期：菜单院区标签 + 用户院区归属（止血，本批实施）

- 迁移 088 两张关联表；模型 `User.CampusIDs/DefaultCampusID`、`Menu.CampusIDs`。
- 后端：用户/菜单 CRUD 维护院区集合；session/portal/项目列表/旧版菜单按院区过滤；
  院区目录接口；当前院区校验。
- 桌面端：院区切换、用户院区选择、菜单适用院区配置。
- 效果：菜单分得清、看不错；用户只进本院区项目与菜单。
- 不解决：角色/部门/业务数据仍按项目，数据靠部门范围隔离（现状不变）。

### 二期：角色/部门院区维度（后端已实施，桌面端待接）

后端已落地（2026-12-21）：

- 迁移 089 两张关联表 `role_campuses`/`department_campuses`（多对多拍板，
  空集 = 通用）；migration ownership 登记平台表。
- 模型 `Role.CampusIDs`/`Department.CampusIDs`；逐角色授权明细
  `ProjectRoleGrant`（含角色院区、菜单授权、权限码）经 identity
  Principal/introspection 透传，数据范围 `DataScopeGrant.CampusIDs`
  同步透传，业务服务可按当前院区收窄。
- store：角色/部门加载带院区集合、增删改维护关联（校验院区存在、
  删除清理、删院区清理）、迁移 089 未跑读降级为空集不阻断、
  payload 未携带 `campusIds` 不触碰、显式 `[]` 清空恢复通用（同一期语义）。
- httpapi：角色/部门 CRUD 接受/返回 `campusIds`（列表/详情行、options、
  角色详情 policy）；角色授权树 options 带 `campuses` 目录且角色/部门/菜单
  节点各自带 `campusIds`，可按院区分组（空 = 通用组）。
- session/旧版菜单按当前院区过滤角色：当前院区下只生效本院区+通用角色
  （含平台级角色），菜单授权、管理员标记、数据范围、权限码随之重算；
  无当前院区、无归属且未声明 `campusId` 不收窄；无逐角色明细的旧
  Principal 降级不收窄。当前院区下无生效角色时 session 返回空角色/空菜单
  （不 403，切回角色所属院区恢复）。
- 数据范围院区校验：`authz.CanAccessRowInCampus`（旧 `CanAccessRow`
  签名与行为不变，业务服务旧调用不受影响）——部门院区限定与当前院区
  不符不可访问（对管理员同样生效，切院区恢复）、只统计当前院区生效
  角色的数据范围、管理员旁路按其角色院区限定；管理端部门/用户列表与
  详情显式声明 `campusId` 时按此收窄，未声明保持管理全量视角。
- 桌面端待接：角色/部门编辑加院区多选，授权树按院区折叠分组
  （复用折叠面板，通用组 = `campusIds` 为空）。

### 三期：业务数据院区维度与汇总（后端已实施，2026-12-21）

- 业务表加列 86 表：急诊库 38 表（迁移 `emergency/002`，排除审计流水、
  登记从属明细、纯关联表 7 表，院区随父表）、院前库 4 表
  （`firstaid/002`）、医美库 42 表（`aesthetic/016`）、表单库 2 表
  （`forms/003`）。统一 `campus_id BIGINT NOT NULL DEFAULT 0`
  （0=未归属/全院通用，存量零回填）+ `(project_id, campus_id)` 复合索引，
  跨库引用平台 `campuses.campus_id` 不建外键；配置/模板类表同加列，
  0=全院通用、非 0=院区专属，查询通用回退。
- 当前院区上下文 `internal/campusctx`：`X-Campus-ID` 请求头优先，
  兼容 `campusId`/`campus_id` 参数（头非空即以头为准，非法不回退参数）；
  按用户院区归属校验（无归属不限、声明归属外院区拒绝、未声明取默认/
  首个归属），注入 context 供 store 过滤。接线：`apihelper`（业务服务
  统一入口）、platform `httpapi`（session/旧版接口/知识库等）、医美/
  院前/表单各服务认证层；CORS 放行 `X-Campus-ID`。
- 核心 store 过滤：急诊患者/登记/分诊/医护工作站、院前患者与动态表单、
  表单服务、医美客户/预约/财务/导入/时间线、平台 store（见下）已按
  当前院区收窄查询、写入落当前院区；无院区上下文不收窄（兼容旧入口），
  迁移未跑（无 `campus_id` 列）降级不收窄/不落章，旧库不报错。
- 平台七类数据隔离（迁移 `090_platform_data_campus_scope.sql`，11 表）：
  知识库、手术字典、疾病字典、药品管理、文件管理、配置管理、数据字典
  （含项目字典），按当前项目+当前院区单独数据；`project_id`/`campus_id`
  为 0=全项目/全院通用（存量零回填、通用回退），唯一键同步扩维度
  （同编码可在不同项目/院区各存一份）；过滤与写入落章在
  `internal/store/platform_scope.go` 等平台 store。
- 跨院区汇总权限（已拍板显式权限，非独立汇总角色、非平台管理员默认）：
  请求显式声明汇总（`?summary=1`/`allCampus=1`/`all_campus=1`）且当前
  项目角色具 `campus:summary:read` 权限才放行不收窄
  （`authz.CampusFilter`/`HasCampusSummaryPermission`，认证层校验后注入
  `SummaryAuthorized`）；仅有汇总声明、无权限不放行，管理员不默认跨院区。
  汇总含 `campus_id=0` 未归属并单列。
- 残留长尾（后续批次）：急诊其余域 store（basedata/coordination/
  document/equipment/notification/nursing/personnel/quality/room/
  timeline）表已加列但查询/写入尚未逐域接院区过滤；前端业务应用透传
  当前院区（跳板参数 + `X-Campus-ID` 请求头）与桌面端汇总入口待接；
  存量业务数据按部门/院区映射回填 `campus_id` 的幂等脚本未做
  （无法判定留 0，见第 8 节）；急诊库 `medications` 唯一键扩维度另行处理。

## 8. 存量数据归属迁移

- 一期零回填：菜单无适用院区记录 = 全部适用；用户无归属 = 不收窄。
  上线后管理员逐步给用户配院区、给院区专属菜单打标签，配置到哪收窄到哪。
- 建议顺序：先建齐院区并绑定项目 → 给菜单打院区标签 → 给用户配归属 →
  验证各院区登录菜单 → 再进入二期。
- 二期：存量角色/部门无关联记录 = 通用，零回填；上线后管理员逐步给
  院区专属角色/部门打院区限定，配置到哪收窄到哪。部门树若已按院区
  划分，可按顶级部门批量回填 `department_campuses`。
- 三期：业务数据按部门/院区映射回填 campus_id，无法判定留 0 并在汇总中单列「未归属」，
  回填脚本幂等、可重跑，执行前备份。

## 9. 兼容与回滚

- 接口兼容：新字段均为可选/新增；旧客户端不传 `campusId` 时行为与改造前一致
  （有归属用户取默认院区，是唯一行为变化，且只收窄不放宽）。
- 数据库兼容：只加表不改旧表；回滚 = 停用新代码，关联表留存无害，
  或 `DROP TABLE user_campuses, project_menu_campuses`
  （二期另加 `role_campuses, department_campuses`）。
- 部署顺序：一期先跑迁移 088 → 部署 platform → 部署桌面端；
  二期先跑迁移 089 → 部署 platform → 部署桌面端（角色/部门院区选择）。
  三期先按库跑迁移（可并行、互不依赖）：急诊 `emergency/002`、
  院前 `firstaid/002`、医美 `aesthetic/016`、表单 `forms/003`、
  平台 `090`，再部署五服务（platform/emergency/firstaid/aesthetic/
  forms），最后桌面端/前端透传 `X-Campus-ID`。迁移只加列与索引、
  存量零回填，可低峰直接执行；执行前备份各库。
  迁移未跑时新代码读降级为空集（全部通用）不阻断登录与查询，
  显式写入院区限定才报错提示先跑迁移；三期业务/平台数据在迁移未跑时
  降级不收窄/不落章。桌面端旧版不传院区仍可登录
  使用（默认院区口径），不传 `campusIds` 不触碰已有限定。
- 验收：一期以「A 院区用户只看到 A 菜单、切到 B（若有归属）看到 B 菜单、
  无归属管理员全量可见、菜单未打标签全院可见」为通过标准。
  二期以「B 院区角色在 A 院区 session 不生效（菜单/数据范围随之收窄）、
  通用角色两院区都生效、B 院区部门在 A 院区上下文不可访问、
  角色/部门未打限定全院通用」为通过标准。
  三期以「A 院区上下文只查到 A 院区+通用（0）业务与平台数据、写入落
  当前院区、无 `campus:summary:read` 声明汇总不放行、有权限汇总跨院区
  且未归属单列、迁移未跑旧库不报错」为通过标准。

## 10. 待拍板（不阻塞一、二期）

- ~~角色/部门用单值 campus_id 还是多对多关联表~~ 已拍板多对多
  （`role_campuses`/`department_campuses`，二期已实施）。
- 当前院区是否写入令牌声明（角色院区与数据范围院区已随 introspection
  透传；当前院区本身仍是请求上下文，三期以 `X-Campus-ID` 请求头落地，
  是否入令牌未拍板）。
- ~~跨院区汇总的权限模型~~ 已拍板显式权限 `campus:summary:read`
  （三期已实施，管理员不默认跨院区）。
