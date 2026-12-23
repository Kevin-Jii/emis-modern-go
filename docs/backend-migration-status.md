<!--
文件名称：backend-migration-status.md
功能说明：记录相关数据库迁移状态相关的设计说明、使用约束与维护信息。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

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
| 请求定义 | 1058 | 1095 | 当前 132 个 `src/api` JavaScript 文件中的请求定义；输液贴列表、批量列表、排序和打印均已登记新 REST |
| 导出函数 | 1093 | 1107 | 包含 API 包装和公共 Adapter 导出；Adapter 不应被误当成旧业务请求 |
| 剩余旧请求 | - | 1010 | 输液贴移除 4 条旧请求；HIS/PrintService 包装保留 `WAITING_EXTERNAL`，不计作本地完成 |
| 唯一旧 URL | 753 | 725 | 剩余 legacy 请求按源码字符串精确去重 |
| 已迁移 REST 函数 | - | 78 | AST 仅统计无外部依赖且已切换 `projectRequest` 的函数；输液贴在床患者计入，3 类 HIS/打印包装保持 `WAITING_EXTERNAL` |
| 已引用函数 | 962 | 874 | 按实际 ES import 解析去重 |
| `UNUSED_LEGACY` | 131 | 233 | 没有页面或组件 import 的包装函数；公共 Adapter 导出也保留在 AST 清单中 |
| 调用点 | - | 2301 | Babel AST 解析的实际函数调用 |
| 人工确认函数 | - | 214 | 动态 URL、动态 payload 或无法静态确定字段的函数，保留到对应模块人工审核 |
| 解析失败 | - | 0 | JavaScript 与 Vue script 均可解析 |

计划统计与当前源码存在漂移，迁移以可重复生成的 AST 实测结果为准，不修改数据以迎合旧数字。机器清单位于旧 Vue 项目的 `docs/api-contracts/legacy-api-inventory.json`。

## 模块进度

| 顺序 | 模块 | 状态 | Go REST | Vue 迁移 | 外部依赖 | 剩余项 |
| ---: | --- | --- | --- | --- | --- | --- |
| 1 | 公共字典、用户、患者 | `API_READY` | 项目业务字典、人员目录、真实项目角色、患者列表、字段元数据和患者操作 REST 已实现；平台管理资源保持独立 | 20 个业务字典、1 个人员检索、患者列表、患者详情抽屉和详情内写操作已迁移；角色包装和部分写操作仍为 legacy | MPI、HIS、正式身份提供方 | 迁移剩余资源、移除旧模拟登录页并补齐患者服务分层 |
| 2 | 挂号表单 | `FRONTEND_MIGRATED` | 5 类登记资源、犬伤注射批量子资源和流调子资源已实现；service/repository 分层与事务内审计已接入 | 犬伤注射、犬伤门诊、普通患者、发热和传染病登记页面已注册到挂号表单应用并切换 REST，院区 Adapter 和 version 已接入 | MPI、HIS | 权限/时间策略数据库集成测试、注释覆盖和默认/非默认院区页面验证 |
| 3 | 预检分诊 | `FRONTEND_MIGRATED` | 分诊超时规则、候诊超时提醒只读列表、群伤事件/协调/人员/统计、设备租借/归还/维修已实现；群伤急诊建档具备 MPI/HIS 类型契约 | 预检患者列表、分诊规则、群伤事件/人员/协调/统计、绿色通道、候诊超时提醒和设备租借页面已注册到预检分诊应用并切换 REST；人员写操作使用 memberId/version，外部未配置时显示真实失败 | MPI、HIS、LIS、实时消息 | 群伤急诊建档外部联调、提醒确认缺少本地持久化契约、WebSocket、隔离 MySQL 行为测试和院区页面验证 |
| 4 | 抢救留观与床位 | `FRONTEND_MIGRATED` | `internal/roomapi` 已注册床位、在床患者、待分配、换床 REST；项目隔离、version 和审计已接入 | Vue 3 `observation-room` 床位卡已接入真实 REST；抢救留观患者列表改用项目级 `GET /patients`，详情抽屉读取患者操作 REST | HIS | 隔离 MySQL 行为测试、真实院区换床验收后才能标 `VERIFIED`；护理记录仍由护理管理模块承接 |
| 5 | 医生医嘱与费用 | `FRONTEND_MIGRATED` | 在床患者、共享医嘱 CRUD/停止/撤销和共享费用撤销 REST 已实现；项目/行级隔离、version 和事务审计已接入 | 医嘱管理、医嘱撤销、费用撤销三个 Vue 页面已接入真实 REST | HIS、LIS、PACS 和打印仅用于历史/实时同步及外部检查检验、打印 | 生产 Adapter 和真实院区数据联调；本地核心流程已完成 |
| 6 | 护士执行与交接 | `WAITING_EXTERNAL` | 通用在床患者和 10 类 records 已实现；输液贴新增 HIS 列表、排序和 PrintService 预览/打印专用 REST | 17 个菜单使用通用工作台；输液贴使用独立 Vue 3 页面，旧 Vue 2 同步切换新 REST | 输液贴等待真实 HIS 与 PrintService Adapter；LIS 和其他历史同步仍待接入 | 配置生产 Adapter、验证真实处方字段和打印模板、补隔离 MySQL 行为测试 |
| 7 | 护理文书与评分 | `IMPLEMENTING` | `gradeform_records`、项目/患者/行级隔离、`GRADEFORMS` CRUD、version、事务审计和 OpenAPI 已实现 | 评分首页、Braden 列表、每日综合评估 188 字段及 20 个独立量表已接入 REST；NRS 分项模式读取项目真实 `TTPF_*` 字典 | CA、医院打印/PDF | 配置缺失 NRS 临床字典，接入 CA 与正式打印模板，完成真实院区临床验收后再升级状态 |
| 8 | 基础管理 | `IMPLEMENTING` | 平台管理资源已存在；`BASIC_DEVICE` 设备台账 CRUD、`MENU_DATA_LIST` 动态列表、疾病/手术字典、药品管理、留观床位、知识库管理和健康教育目录 REST 已实现；动态表单、文书模板和打印任务 REST 已可供基础管理入口复用；文书分类没有分类表或分类 REST；打印机配置没有打印机目录表、领域模型或 REST；检查检验项目没有项目目录表或目录 REST；仪器维护和仪器护理没有仪器表或仪器 REST | 设备管理、业务字典、数据列表、疾病字典、手术字典、药品管理、床位管理、知识库管理、健康教育、表单管理、文书模板和文书打印页面已切换 REST；文书分类因缺少分类目录契约保持迁移状态页；打印机配置因缺少打印机目录契约保持迁移状态页；检查检验项目因缺少项目目录契约保持迁移状态页；仪器维护和仪器护理因缺少仪器契约保持迁移状态页，不复用设备台账；其余基础配置未迁移 | HIS、LIS、PACS、打印 | 迁移其余业务基础资源并补隔离 MySQL 行为测试；文书分类需先补真实分类表和 REST；打印机配置需先补真实打印机目录表、字段、权限和 REST；检查检验项目需先补真实目录表、字段、权限和 REST；仪器页需先补真实仪器表、字段、权限和 REST |
| 9 | 人员维护 | `IMPLEMENTING` | `internal/personnelapi` 已注册人员、班次、周排班、护士/医生交接和晨会 REST；不良事件与人员标准没有本地表、领域模型或 REST | 组织配置、护士排班、班次维护、医生交接、护士交接班、会议交接、排班文书变更已接入；不良事件、人员标准因缺少可验证本地数据契约保持专用阻塞页 | HIS | 不良事件与人员标准需先补真实表和字段契约；HIS 导入保持真实失败，并补隔离测试 |
| 10 | 报表与急救中心 | `IMPLEMENTING` | 急救启动能力、通用动态表单定义/记录 REST、专病患者列表/详情/保存/状态流转，以及 `GET /first-aid/encounters/{encounterId}/events` 就诊时间轴读取已实现；`MENU_QUOTA_QUALITY` 报表 REST、项目隔离、权限和乐观锁已实现 | `first-aid-web` 患者工作区已接入患者主线和就诊时间轴 REST；`dynamic-form-web`、急诊动态表单入口和指标质量页面已接入真实 REST | HIS | 随访、预后、附件和院内 Adapter 仍无本地契约；完成真实院区验收 |
| 11 | 会诊登记（not_menu_consultation_reg） | `WAITING_EXTERNAL` | 列表 REST 已实现；金云审签在缺少到站详情契约时返回 `501 EXTERNAL_CONTRACT_NOT_IMPLEMENTED` | Vue 页面和真实 API 适配已完成 | 旧 EMIS/HIS 会诊队列与审签事务 | 提供金云详情、幂等与回滚契约后完成审签 |
| 12 | 护士执行与交接（menu_workstation_nurse） | `WAITING_EXTERNAL` | `status` 返回 READY；patients、department statistics、10 类 records 及 3 个输液贴专用接口已注册 | 输液贴已迁移患者筛选、状态/日期查询、选择、二维码、拖拽排序、预览和打印；其余菜单保持通用工作台 | HIS/LIS 历史与实时同步；输液贴 HIS/打印 Adapter 未配置 | 完成真实院区输液贴字段、排序与打印机联调；本地 RBAC、行级范围、审计、错误契约和 OpenAPI 已完成 |
| 13 | 医生工作站（menu_workstation_doctor） | `FRONTEND_MIGRATED` | `status` 返回 READY；patients、orders、charges 及 stop/revoke/cancel 已注册，三组权限互相隔离 | 三个正式路由、旧组件路径和 `/doctorAdviceTab` 已映射到真实工作区 | HIS/LIS/PACS 同步与打印 | 真实院区业务数据联调；本地共享记录、状态机、RBAC、version、审计和 OpenAPI 已完成 |
| 14 | 急诊协同 P0 | `IMPLEMENTING` | 患者流转、候诊复评、绿色通道、危急值、抢救时间轴和转归协同共用版本化记录/事件 REST；六组权限、患者范围、事务审计和危急值通知已完成 | 六个 Vue 工作区已接入真实 REST，支持列表、新增、更新、时间轴和状态流转 | LIS/PACS 危急值来源、HIS 床位/转归同步、叫号屏和实时消息 | 完成外部事件接入和真实院区验收后升级状态 |

## 已完成产物

- Go/Templ 当前构建基线已恢复，`go test ./...`、`go vet ./...`、`go mod verify` 通过。
- 导航目录包含 15 个模块和 96 个页面，SQL 仅生成到旧 Vue 项目的 `sql/emis_navigation_menus.sql`，未执行。
- 导航组件改为显式注册，未登记组件进入明确的缺少路由状态页。
- AST 契约生成器已覆盖请求、调用位置、表单字段、响应字段、院区条件线索和人工确认项。
- 新业务路由由 Chi 注册，原认证、Templ 管理端和兼容接口继续通过 monolith fallback 提供。
- 业务中心配置支持按名称、标识、院区和项目跨院区搜索应用模板；目标项目 Create 权限校验、重复标识提示以及应用/菜单树/按钮权限单事务复制均已接入 Templ 管理端和 OpenAPI，患者与用户数据未放宽项目隔离。
- Goose 已统一维护 `goose_db_version`；旧 `schema_migrations` 仍用于历史文件 SHA-256 校验，并会在首次运行时安全导入已执行版本，避免重复执行。
- MPI、HIS、LIS、PACS、CA 和打印已建立类型安全接口；未配置时返回 `503 EXTERNAL_SYSTEM_UNAVAILABLE`，生产代码不再返回 CA/MPI 假数据。
- 挂号表单列表统一使用 `data.rows/total/pageNum/pageSize`，更新使用 `version` 乐观锁并在冲突时返回 `409 CONCURRENT_MODIFICATION`。
- 犬伤注射支持 1 至 3 条记录的事务批量提交；义乌、象山传染病字段通过 Adapter 映射到统一 DTO。
- 登记 handler 已统一通过 `internal/registration.Service`；登记、注射和流调写操作与 `audit_logs` 同事务提交，审计失败不再留下未审计的业务变更。
- 两组预检患者列表 API 已切换 REST；患者查询 Adapter 隔离 legacy 认证字段，`006_patient_twice_triage.sql` 补齐院区页面使用的二次分诊筛选。
- 绿色通道患者列表已切换为项目级 REST，固定使用 `grnChl=1` 查询并复用 `PATIENT` 权限；详情抽屉通过 `PUT /patients/{emgSeq}/green-channel` 提交 version 和 enabled。旧版其它通道字段尚未纳入统一患者写接口。
- 候诊超时提醒已切换为项目级只读 REST，按患者收治时间、分诊等级和 `triage_timeout_rules` 计算未转归超时患者。提醒确认缺少本地持久化契约：`patients` 与 `triage_timeout_rules` 没有确认字段，迁移中也没有确认表；审签、转归、二次分诊和患者状态写接口都不能代替确认。WebSocket 推送仍缺少实时消息基础设施。
- 项目业务字典使用 `project_dictionary_types/items` 投影，20 个公共及业务模块 Vue 包装函数已切换批量 GET；认证平台 `/dictionaries` 页面已提供按类型维护字典数据的入口，字典类型和字典项写入会在同一事务中同步全局表及项目投影，避免读写分裂。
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
- 医生工作站使用 `nurse_workstation_records` 与护士工作站共享医嘱和费用；迁移 `026_doctor_workstation_resources.sql` 增加 `STOPPED` 状态并补齐三个独立权限模块，迁移 `070_doctor_order_entry.sql` 扩展项目药品目录、服务/文本医嘱目录和患者上下文医嘱开设路由。医生新建的患者身份、业务编号和医生身份由后端写入，创建前校验患者诊断及目录编码；新医嘱暂存为 `PENDING`，提交、停止、撤销、删除均校验状态与 version。
- 输液贴从通用 `orders.fields` 中拆出：`internal/infusionlabel` 负责类型安全 HIS 查询、行级复核、排序、PrintService 预览/打印和无敏感字段审计；查询可按配置重试，排序、打印提交和已打印标记均只执行一次。迁移 `052_infusion_label_component.sql` 将应用菜单切换到专用组件白名单键。
- 评分评估使用 `gradeform_records` 统一资源和 `GRADEFORMS` 独立权限；迁移 `041_gradeforms.sql` 建表，`054_gradeforms_application.sql` 注册评分应用及 3 个菜单。每日综合评估与 20 个独立量表通过 `assessmentKind/legacyFormKey` 严格配对，GCS 兼容 `gcsSeq`，NRS 分项评分读取项目真实 `TTPF_*` 字典，缺字典时明确阻塞。

## 最近验证

2026-07-15 已通过：`go test ./...`、`go vet ./...`、`go mod verify`、OpenAPI 路径与 Schema 测试、35 个菜单/AST/Adapter 工具测试、群伤 API/页面定向 ESLint、两个仓库 `git diff --check` 和旧 Vue 生产构建。Vue 构建仍报告 87 条历史告警，主要是旧模块缺失导出和 CSS chunk 顺序冲突；本轮没有新增构建错误。全仓 ESLint 仍因大量既有未使用变量、缺少 `v-for key` 和旧模板解析错误而失败。设备和群伤人员迁移 SQL 已随服务启动自动执行，隔离 MySQL 8 行为测试仍是模块进入 `VERIFIED` 前的剩余项。
2026-07-16 本轮设备租借维修页面已完成 Vue 路由白名单、旧组件路径映射、设备/租借/维修 REST 联调和 MPI 真实 `503` 边界验证；浏览器空数据状态无控制台错误。
2026-07-17 医生工作站医嘱管理、医嘱撤销和费用撤销三个页面已迁移到 Vue 3，并接入项目级 patients/orders/charges REST；Go 定向测试、OpenAPI 解析、Vue typecheck 和生产构建通过，未写入模拟临床数据。
2026-07-27 医生工作站新增患者上下文医嘱开设能力：项目级 patient/options/items/parent-orders 接口、诊断前置校验、药品/服务目录校验、PENDING 草稿保存及 confirm 提交接口已落地；patient 接口按 emgSeq 读取完整患者且不改变通用在床患者列表语义。迁移 `070_doctor_order_entry.sql` 依赖并扩展 `069_medication_management.sql` 的 `medications` 表，不写入模拟临床数据。
2026-07-21 输液贴页面已拆分为专用 Vue 3 页面和 3 个 REST 接口；`go test ./...`、`go vet ./...`、`go mod verify`、OpenAPI 解析、现代前端 typecheck/build、旧 Vue 定向 ESLint/build、35 个 AST/导航/Adapter 工具测试均通过。旧 Vue 构建仍有 87 条既有导出和 CSS 顺序警告，本轮未新增构建错误。真实 HIS 与 PrintService 尚未配置，因此模块保持 `WAITING_EXTERNAL`。
2026-07-21 评分评估迁移已落地真实数据库 CRUD、权限/行级隔离、OpenAPI、应用菜单和 Vue 3 表单；旧 `sysAssess` 的每日综合评估 188 字段及 20 个独立量表均有稳定类型。CA、正式打印模板和部分项目 NRS 字典尚未完成真实联调，因此护理文书与评分保持 `IMPLEMENTING`，不得标为 `VERIFIED`。

## 更新规则

模块只有在数据库迁移、新 REST、OpenAPI、Vue 调用、功能注释和测试全部完成后才可标记 `VERIFIED`。外部系统未提供地址或凭证时保持 `WAITING_EXTERNAL`，不得用 mock 医疗数据替代真实响应。

## 2026-07-16 继续迁移记录

- 后台壳层恢复为完整认证菜单树：左侧显示父菜单和全部子菜单，父菜单可展开/收起，不显示前端计算的菜单数量。菜单数据仍完全来自项目 session 接口。
- `menu-room-preTriage` 继续按已有真实契约拆分迁移：绿色通道、超时提醒、群伤事件和预检患者列表复用现有项目级 REST；预检登记、患者详情、交接、叫号等仍未迁移，不能标记为完成。
- `menu-basic-manage`、`menu-manage-basic`、`menu-grab-observation-room`、`menu-manage-nursing`、人员维护和工作站模块仍属于部分迁移或明确阻塞，不得按“存在页面文件”计为全部完成。
- 2026-12-21 登记编辑：Go 已提供详情、字典、床位、保存和转归 REST；Vue 3 `register-edit` 页面改为真实表单。字典和科室在平台表存在时读取真实目录，急诊独立库缺表时返回空列表并由页面展示真实空状态。模块仍缺隔离 MySQL 验收，不得标 `VERIFIED`。
- 2026-12-21 人员维护：Vue 3 已接入医生交接、护士交接班、会议交接和排班文书变更，调用既有项目级 REST。HIS 在床导入和临床信息接口继续返回外部依赖错误。不良事件与人员标准仍无本地 REST，保持状态页。迁移 `092_personnel_handover_menus.sql` 注册对应应用菜单。
- 2026-12-21 数据列表、指标质量、抢救留观患者列表：Vue 3 页面分别接入 `/base-data/*`、`/quality/*` 和 `GET /patients`。迁移 `093_data_list_quality_grab_menus.sql` 注册应用菜单。数据列表缺少 `menu_data_list` 模型时显示后端真实错误，不写入模拟业务记录。
- 2026-12-21 疾病字典与手术字典：Vue 3 页面接入项目级 `/disease-dictionary` 与 `/surgery-dictionary` REST，含分页、维护、导入和导出。迁移 `094_disease_surgery_dictionary_menus.sql` 注册系统设置菜单。
- 2026-12-21 药品管理与床位管理：药品页接入 `/api/v1/admin/medications`，床位页复用 `/room-observation/beds`。迁移 `095_medication_and_bed_menus.sql` 注册系统设置菜单。
- 2026-12-21 知识库管理：Vue 3 页面接入项目级 `/knowledge-base/management*` REST，覆盖目录、节点、部门授权和 Excel 导入导出。迁移 `096_knowledge_base_manage_menu.sql` 注册系统设置菜单。
- 2026-12-21 急诊协同：六个 Vue 工作区接入 `/emergency-coordination/{resource}` REST，支持筛选、新增、更新、时间轴和版本化状态流转。外部 LIS/PACS、HIS 和叫号屏仍待接入。
- 2026-12-21 患者详情：抢救留观患者列表接入患者操作 REST 详情抽屉，读取历史就诊、医嘱、体温单、检查检验、转归、会诊和健康宣教。
- 2026-12-21 预检分诊：应用菜单注册预检患者列表、群伤事件、分诊分级、绿色通道、候诊超时提醒和设备租借维修。群伤页面接入人员、协调、统计和急诊建档 REST。迁移 `097_pre_triage_application_menus.sql`。
- 2026-12-21 挂号表单、急诊首页、会诊登记：应用中心注册五类登记页、急诊首页和会诊登记。会诊审签在缺少外部契约时继续显示真实不可用状态。迁移 `098_registration_homepage_consultation_menus.sql`。
- 2026-12-21 患者详情：预检患者列表、留观患者列表、绿色通道患者列表和候诊超时提醒列表接入同一患者操作详情抽屉。
- 2026-12-21 患者操作写接口：详情抽屉接入绿色通道、审签、健康宣教、会诊登记和打印任务 REST。绿色通道与审签使用列表返回的 version；打印接口只登记任务。
- 2026-12-21 患者统计：预检患者列表接入 `GET /patients/statistics`，按当前筛选展示合计、审签和超 72 小时人数。
- 2026-12-21 患者转归登记：详情抽屉接入 `POST /patients/{emgSeq}/outcomes`。需要床位时读取留观床位 REST，并提交 bedId 与 bedVersion。
- 2026-12-21 患者删除：详情抽屉接入 `DELETE /patients/{emgSeq}?version=`。删除前确认，成功后关闭抽屉并刷新列表。
- 2026-12-21 患者护理单入口：详情抽屉携带 `emgSeq` 进入已迁移的护理评估、病情护理记录、系统评估、交接单和毒麻药品登记页面。
- 2026-12-21 护理记录新增：病情护理记录、交接单、毒麻药品登记和系统评估接入 `POST /nursing-management/*`，写入既有 `nurse_workstation_records`，并按当前列表字段校验必填内容。
- 2026-12-21 护理记录更新：上述护理记录和入院评估接入 `PUT /nursing-management/*/{recordId}`，按 version 更新既有记录字段，冲突返回 `409 CONCURRENT_MODIFICATION`。
- 2026-12-21 人员维护不良事件与人员标准：审查 `migrations`、`internal/personnelapi`、`internal/personnelstore`、`internal/model` 和 `docs/openapi.yaml` 后，确认没有不良事件或人员标准的本地表、领域模型、权限常量 `PERSONNEL_INCIDENT`/`PERSONNEL_STANDARD` 和 REST 路径。前端契约里这两页 `apiModules` 为空，旧接口清单也没有对应请求包装。`personnel_staff_profiles`、`quality_indicator_*`、`mass_casualty_events`、`emergency_coordination_events`、`project_dictionary_*` 和 `base_data_*` 的字段与权限都不能当作这两页的数据契约。因此不新增 CRUD、不写 mock 医疗数据，页面保持迁移阻塞状态。
- 2026-12-21 护理专科单路由：病情记录、入院评估、系统评估和毒麻登记的院区变体继续复用已迁移 REST 页面。输血、病重、压疮、TMC 和专科交接/告知单没有对应 `/nursing-management` REST，前端改为迁移状态页，不再进入通用病情、交接或毒麻列表。`nursing-third-link` 继续核对 `GET /nursing-management/external-forms` 的真实外部契约缺失，不生成假跳转。
- 2026-12-21 基础管理：表单管理、文书模板和文书打印接到已有动态表单与文书中心 REST，迁移 `099_basic_manage_form_template_print.sql` 注册系统设置菜单。物资、打印机配置、仪器、检查检验项目等仍无项目级契约，继续显示迁移状态页。模块保持 `IMPLEMENTING`。
- 2026-12-20 候诊超时提醒确认：审查 `patients`、`triage_timeout_rules`、通知中心、急诊协同记录、患者写接口和 OpenAPI 后，确认没有提醒确认列、确认表或确认 REST。不新增确认标志，不把审签/转归写成确认，页面保持只读查询。WebSocket 推送继续因缺少实时消息基础设施而不可用。
- 2026-12-21 健康教育目录：基础管理页接入项目级 `/health-education/items` 维护 REST，读写既有 `patient_health_education_items`。患者详情继续使用 `GET /patients/health-education/catalog`。迁移 `100_health_education_catalog_menu.sql` 注册系统设置菜单。`enable_state` 仅接受表约束中的 0、1、3；3 的业务含义未在当前契约中定义，接口按原值读写。
- 2026-12-21 基础管理文书分类：审查 `migrations/029`、`062`、`068`、`076`、`080`、`internal/documentapi`、`internal/documentstore`、`internal/model/document_center.go` 和 `docs/openapi.yaml` 后，确认文书中心只有模板、文书记录和打印任务。`document_templates.template_type` 是模板属性，查询参数 `templateType` 只筛选模板，不是分类目录。没有 `document_classifications` 或同等分类表，也没有 `/document-center/classifications` REST。旧路由把 `documentClassification` 与 `templates-manage` 分开登记，因此不把分类页接到文书模板页，不新增推断 CRUD，页面保持迁移阻塞状态。
- 2026-12-23 基础管理打印机配置：审查 `migrations`、`internal/model`、`internal/documentapi`、`internal/integration`、`docs/openapi.yaml` 和 `docs/backend-migration-status.md` 后，确认没有打印机配置目录的本地表、字段、权限常量或 REST。`migrations/002_emis_routes.sql` 只登记旧组件路径 `basic-manage-printer/index.vue`，没有业务表。文书打印任务 `document_render_jobs`、患者打印任务 `patient_print_jobs`、`PrintService`/`ChromePrintService`、配置项 `integrations.print`、平台通用表 `configs`、设备台账 `equipment_devices` 和动态基础数据 `base_data_*` 都不能当作打印机配置目录。旧 Vue 项目 `emis-Unified` 不在本机，GitHub 上 `Kevin-Jii/emis-Unified` 与 `Kevin-Jii/emis-Unified-go` 当前授权不可见，因此不根据旧 `/emis/...` 接口发明字段。不新增推断 CRUD，不写 mock 打印机数据，页面保持迁移阻塞状态。
- 2026-12-23 基础管理仪器维护与仪器护理：审查 `migrations/002_emis_routes.sql`、`migrations/011_equipment_management.sql`、`internal/equipmentapi`、`internal/equipmentstore`、`internal/equipment` 和 `docs/openapi.yaml` 后，确认旧路由把 `basic-device-manage`、`basic-Instrument-maintenance` 和 `basic-Instrument-nursing` 登记为不同页面。当前设备域只有 `equipment_devices`、`equipment_loans`、`equipment_repairs` 和 `/equipment/devices` REST，权限是 `BASIC_DEVICE` 与 `PRE_TRIAGE_LEASE`。设备字段是类型编码、设备编号、排序和 `AVAILABLE/LOANED/REPAIRING` 状态，服务租借库存。没有仪器表、仪器模型、仪器权限模块或 `/instruments` REST。旧 Vue 仓库 `emis-Unified` 不在本机，GitHub 可访问仓库也不包含该旧项目，因此不能从旧页面反推字段。不把仪器页接到设备台账，不新增推断 CRUD，不写 mock 数据，页面保持迁移阻塞状态。
- 2026-12-21 急救就诊时间轴：新增 `GET /api/v1/projects/{projectId}/first-aid/encounters/{encounterId}/events`，按 `FIRST_AID_PATIENT` 查询权限、项目隔离、院区和数据范围读取 `first_aid_encounter_events`。`first-aid-web` 患者工作区时间轴改为调用该 REST。随访、预后、附件、HIS/LIS/PACS 和质控指标仍无急救本地表或模型，不新增对应接口。
- 2026-12-23 基础管理检查检验项目：审查 `migrations`、`internal/patientapi`、`internal/workstationapi`、`internal/model`、`internal/integration`、`docs/openapi.yaml`、前端路由和 README 后，确认旧路由只登记了 `basic-manage-project`、`addEdit`、`addEditPosition`、`jcInspectTab`、`jyInspectTab`。没有检查检验项目目录表、领域模型、维护权限常量或项目目录 REST。`GET /patients/{emgSeq}/exam-results` 读取的是患者检查检验结果，底层走 `nurse_workstation_records` 的 `inspections` 资源，权限模块是 `NURSE_INSPECTION_INQUIRY`。`doctor_order_catalog_items` 只约束医嘱 `SERVICE`/`TEXT` 目录。LIS `ListLabResults` 和 PACS `ListExaminations` 是外部结果接口。认证平台“项目目录”是院区/项目接入目录。旧 Vue 项目 `emis-Unified` 不在本机，Kevin-Jii GitHub 仓库列表也没有该旧仓库，因此不假设旧 `/emis/...` 字段。不新增 CRUD、不写 mock 检查检验项目，页面保持迁移阻塞状态。
- 本轮完成门槛保持不变：旧 Vue 页面与新调用对应；Go handler、权限、OpenAPI、迁移和测试同步；数据来自真实数据库或明确配置；缺少外部契约时返回明确错误，不使用 mock。
