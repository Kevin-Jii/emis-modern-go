# EMIS 后端迁移状态

本文档是业务接口迁移的唯一进度面板。接口、Go 实现、Vue 调用、OpenAPI、注释或测试发生变化时，必须在同一次修改中更新本文件。

## 状态定义

| 状态 | 含义 |
| --- | --- |
| `NOT_STARTED` | 尚未分析或实施 |
| `ANALYZED` | 已完成旧接口和字段分析 |
| `IMPLEMENTING` | 数据库、Go 或 Vue 正在迁移 |
| `API_READY` | Go REST 与 OpenAPI 已可用，Vue 尚未完全迁移 |
| `FRONTEND_MIGRATED` | Vue 已切换新 REST，仍缺完整验证 |
| `VERIFIED` | 数据库、REST、OpenAPI、Vue、注释和测试全部通过 |
| `WAITING_EXTERNAL` | 本地契约已建立，等待外部系统配置或联调 |

`UNUSED_LEGACY` 是旧 Vue 包装函数的调用状态，不是模块迁移状态。

## 当前基线

| 项目 | 计划基线 | 当前 AST 实测 | 说明 |
| --- | ---: | ---: | --- |
| 请求定义 | 1058 | 1094 | 当前 132 个 `src/api` JavaScript 文件中的请求定义；设备新增/更新包装对应两条 REST |
| 导出函数 | 1093 | 1106 | 包含 API 包装和公共 Adapter 导出；Adapter 不应被误当成旧业务请求 |
| 剩余旧请求 | - | 1014 | 77 个本地包装已切换 `projectRequest`；另有 MPI 租借人查询和 MPI/HIS 群伤急诊建档两个 `WAITING_EXTERNAL` 包装 |
| 唯一旧 URL | 753 | 728 | 剩余 legacy 请求按源码字符串精确去重 |
| 已迁移 REST 函数 | - | 77 | 原 71 个本地函数，加群伤人员列表/统计/负责人/删除 6 个本地函数；2 个外部包装不计入本数 |
| 已引用函数 | 962 | 873 | 按实际 ES import 解析去重 |
| `UNUSED_LEGACY` | 131 | 233 | 没有页面或组件 import 的包装函数；公共 Adapter 导出也保留在 AST 清单中 |
| 调用点 | - | 2305 | Babel AST 解析的实际函数调用 |
| 人工确认函数 | - | 215 | 动态 URL、动态 payload 或无法静态确定字段的函数，保留到对应模块人工审核 |
| 解析失败 | - | 0 | JavaScript 与 Vue script 均可解析 |

计划统计与当前源码存在漂移，迁移以可重复生成的 AST 实测结果为准，不修改数据以迎合旧数字。机器清单位于旧 Vue 项目的 `docs/api-contracts/legacy-api-inventory.json`。

## 模块进度

| 顺序 | 模块 | 状态 | Go REST | Vue 迁移 | 外部依赖 | 剩余项 |
| ---: | --- | --- | --- | --- | --- | --- |
| 1 | 公共字典、用户、患者 | `API_READY` | 项目业务字典、人员目录、真实项目角色、患者列表和字段元数据已实现；平台管理资源保持独立 | 20 个业务字典、1 个人员检索和 4 个患者列表包装已迁移；角色包装、患者详情和写操作仍为 legacy | MPI、HIS、正式身份提供方 | 迁移剩余资源、移除旧模拟登录页并补齐患者服务分层 |
| 2 | 挂号表单 | `FRONTEND_MIGRATED` | 5 类登记资源、犬伤注射批量子资源和流调子资源已实现；service/repository 分层与事务内审计已接入 | 16 个包装函数已切换 REST，院区 Adapter 和 version 已接入 | MPI、HIS | 权限/时间策略数据库集成测试、注释覆盖和默认/非默认院区页面验证 |
| 3 | 预检分诊 | `FRONTEND_MIGRATED` | 分诊超时规则、群伤事件/协调/人员/统计、设备租借/归还/维修已实现；群伤急诊建档具备 MPI/HIS 类型契约 | 分诊规则、群伤和设备租借页面已切换 REST；人员写操作使用 memberId/version，外部未配置时显示真实失败 | MPI、HIS、LIS、实时消息 | 群伤急诊建档外部联调、候诊/超时患者列表、提醒确认、WebSocket、隔离 MySQL 行为测试和院区页面验证 |
| 4 | 抢救留观与床位 | `ANALYZED` | 未实现 | 未迁移 | HIS | 数据库、REST、换床事务和 Vue 迁移 |
| 5 | 医生医嘱与费用 | `WAITING_EXTERNAL` | HIS/LIS/PACS/CA/打印类型接口、错误和重试边界已实现 | 未迁移 | HIS、LIS、PACS、CA、打印 | 本地资源、生产 Adapter 和外部联调 |
| 6 | 护士执行与交接 | `WAITING_EXTERNAL` | HIS/打印类型接口、错误和重试边界已实现 | 未迁移 | HIS、打印 | 本地执行记录、生产 Adapter 和外部联调 |
| 7 | 护理文书与评分 | `ANALYZED` | 未实现 | 未迁移 | CA、打印 | 数据库、REST、签名/打印适配和 Vue 迁移 |
| 8 | 基础管理 | `IMPLEMENTING` | 平台管理资源已存在；`BASIC_DEVICE` 设备台账 CRUD 已完成项目/行级隔离、version 和事务审计 | 设备管理页面已切换 REST；其余基础配置未迁移 | HIS、LIS、PACS、打印 | 迁移其余业务基础资源并补隔离 MySQL 行为测试 |
| 9 | 人员维护 | `ANALYZED` | 平台用户/角色/部门已存在，排班业务未迁移 | 未迁移 | HIS | 排班和交接资源、Vue 迁移 |
| 10 | 报表与急救中心 | `ANALYZED` | 未实现 | 未迁移 | HIS | 统计口径、查询接口和 Vue 迁移 |

## 已完成产物

- Go/Templ 当前构建基线已恢复，`go test ./...`、`go vet ./...`、`go mod verify` 通过。
- 导航目录包含 15 个模块和 96 个页面，SQL 仅生成到旧 Vue 项目的 `sql/emis_navigation_menus.sql`，未执行。
- 导航组件改为显式注册，未登记组件进入明确的缺少路由状态页。
- AST 契约生成器已覆盖请求、调用位置、表单字段、响应字段、院区条件线索和人工确认项。
- 新业务路由由 Chi 注册，原认证、Templ 管理端和兼容接口继续通过 monolith fallback 提供。
- `schema_migrations` 已按文件名和 SHA-256 校验和登记迁移，已执行文件不会在启动时重复执行。
- MPI、HIS、LIS、PACS、CA 和打印已建立类型安全接口；未配置时返回 `503 EXTERNAL_SYSTEM_UNAVAILABLE`，生产代码不再返回 CA/MPI 假数据。
- 挂号表单列表统一使用 `data.rows/total/pageNum/pageSize`，更新使用 `version` 乐观锁并在冲突时返回 `409 CONCURRENT_MODIFICATION`。
- 犬伤注射支持 1 至 3 条记录的事务批量提交；义乌、象山传染病字段通过 Adapter 映射到统一 DTO。
- 登记 handler 已统一通过 `internal/registration.Service`；登记、注射和流调写操作与 `audit_logs` 同事务提交，审计失败不再留下未审计的业务变更。
- 两组预检患者列表 API 已切换 REST；患者查询 Adapter 隔离 legacy 认证字段，`006_patient_twice_triage.sql` 补齐院区页面使用的二次分诊筛选。
- 绿色通道患者列表已切换为项目级只读 REST，固定使用 `grnChl=1` 查询并复用 `PATIENT` 权限；旧通道信息编辑字段尚未纳入统一患者写接口，页面明确保持只读。
- 候诊超时提醒已切换为项目级只读 REST，按患者收治时间、分诊等级和 `triage_timeout_rules` 计算未转归超时患者；确认提醒和 WebSocket 推送仍等待患者状态写接口与实时消息基础设施。
- 项目业务字典使用独立的 `project_dictionary_types/items`，20 个公共及业务模块 Vue 包装函数已切换批量 GET；Adapter 保留旧页面的分组和单数组响应形状。字典维护页因写接口尚未迁移，继续使用同一旧数据源，避免读写分裂。
- 项目人员目录只返回非敏感选择器字段；人员检索已迁移 GET，角色兼容接口改读真实项目角色，旧免密接口不再返回开发密码。
- 分诊超时规则使用 `triage_timeout_rules` 项目唯一资源；预检和分诊室页面不再复制规则，PUT 使用版本条件批量更新并与审计日志同事务提交。
- 群伤事件使用 `mass_casualty_events` 共享资源；两个创伤菜单保持独立权限码，列表与写操作执行行级范围，PUT/DELETE 使用 version 并与审计日志同事务提交。
- 群伤事件协调使用 `mass_casualty_coordinations` 嵌套资源；参加人员编码改为类型数组，两个旧弹窗通过 Adapter 共用同一事务、行级范围和 version 契约。
- 群伤人员使用 `mass_casualty_members` 嵌套资源；人员列表和统计同时应用事件/人员行级范围，负责人 PATCH 与删除使用 memberId/version，删除与事件人数回算、事件 version 和审计同事务提交。
- 群伤急诊建档先在事务外调用 MPI/HIS，再持久化本地人员快照；HIS 写操作不重试，外部 encounter ID 由活动唯一约束保护。该包装已移除旧 URL，但仍为 `WAITING_EXTERNAL`，未配置返回 503。
- 两个目录的 `addQsPeople` 没有实际调用点：分诊室包装为 `UNUSED_LEGACY`，预检包装仅被 import、调用仍被注释，均未虚构新的本地写接口。
- 设备域使用 `equipment_devices`、`equipment_loans`、`equipment_repairs`；设备台账权限 `BASIC_DEVICE` 与租借维修权限 `PRE_TRIAGE_LEASE` 分离，活动记录由项目联合唯一约束保护。
- 借出/送修原子更新设备和业务记录，归还/维修完成校验业务记录与设备双 version；七类写操作均与审计日志同事务提交。
- 设备模块 11 个旧包装已移除 `/emis/device/*`：10 个本地 REST 完成迁移，MPI 租借人查询使用类型安全 Adapter 并保持 `WAITING_EXTERNAL`，未配置时返回 503。

## 最近验证

2026-07-15 已通过：`go test ./...`、`go vet ./...`、`go mod verify`、OpenAPI 路径与 Schema 测试、35 个菜单/AST/Adapter 工具测试、群伤 API/页面定向 ESLint、两个仓库 `git diff --check` 和旧 Vue 生产构建。Vue 构建仍报告 87 条历史告警，主要是旧模块缺失导出和 CSS chunk 顺序冲突；本轮没有新增构建错误。全仓 ESLint 仍因大量既有未使用变量、缺少 `v-for key` 和旧模板解析错误而失败。设备和群伤人员迁移 SQL 均未执行，隔离 MySQL 8 行为测试仍是模块进入 `VERIFIED` 前的剩余项。

## 更新规则

模块只有在数据库迁移、新 REST、OpenAPI、Vue 调用、功能注释和测试全部完成后才可标记 `VERIFIED`。外部系统未提供地址或凭证时保持 `WAITING_EXTERNAL`，不得用 mock 医疗数据替代真实响应。
