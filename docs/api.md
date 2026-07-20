# API 与前端接入

## API 入口

新平台 JSON API：

| 类别 | 路径 |
| --- | --- |
| 健康检查 | `GET /healthz` |
| 认证 | `/api/v1/auth/login`、`/api/v1/auth/me`、`/api/v1/auth/logout` |
| 平台菜单 | `GET /api/v1/portal/menus` |
| 项目 | `/api/v1/projects`、`/api/v1/projects/{projectId}` |
| 项目会话 | `GET /api/v1/projects/{projectId}/session` |
| 项目菜单 | `/api/v1/projects/{projectId}/menus` |
| 管理资源 | `/api/v1/admin/{resource}` |
| 患者列表 | `/api/v1/projects/{projectId}/patients` |
| 项目业务字典 | `/api/v1/projects/{projectId}/dictionaries/items` |
| 项目人员目录 | `/api/v1/projects/{projectId}/users`、`/users/roles` |
| 挂号表单 | `/api/v1/projects/{projectId}/registrations/{resource}` |
| 分诊超时规则 | `/api/v1/projects/{projectId}/triage/timeout-rules` |
| 群伤事件 | `/api/v1/projects/{projectId}/triage/mass-casualty-events` |
| 设备台账与租借维修 | `/api/v1/projects/{projectId}/equipment/*` |
| 护士工作站 | `/api/v1/projects/{projectId}/nurse-workstation/*` |
| 医生工作站 | `/api/v1/projects/{projectId}/doctor-workstation/*` |

完整规范见 [openapi.yaml](openapi.yaml)，服务运行后可访问 `/swagger/` 和 `/docs/openapi.yaml`。

新增项目业务 REST 由 Chi 注册；现有认证、Templ 管理端和 legacy 兼容接口继续交给原单体处理器。两类路由共享认证、CORS、结构化错误和 panic 恢复策略。

## 认证请求

除登录接口外，JSON API 默认使用：

```http
Accept: application/json
Content-Type: application/json
Authorization: Bearer <access_token>
```

凭证读取优先级为 `Authorization: Bearer`、查询参数 `access_token`、同源 HttpOnly Cookie `emis_access_token`。URL Token 只用于 SSO 首次引导，前端应在启动后移除地址栏参数，不写入 `localStorage`。

登录：

```http
POST /api/v1/auth/login
Content-Type: application/json

{
  "username": "example_user",
  "password": "***"
}
```

登录成功后返回 `accessToken`、`tokenType`、`expiresIn` 和当前用户；页面刷新使用 `/api/v1/auth/me` 恢复身份。

通用响应成功时 `code=200`。前端必须同时判断 HTTP 状态和响应体 `code`：`401` 清理当前标签页 Token 并重新登录，`403` 显示无权限状态，不回退到静态菜单或 mock 数据。

分页列表统一读取：

```json
{
  "code": 200,
  "message": "success",
  "data": {"rows": [], "total": 0, "pageNum": 1, "pageSize": 20}
}
```

当前患者和挂号接口暂时保留顶层 `page`、`total` 供旧 Vue Adapter 使用，新模块不得继续依赖这些兼容字段。

## 医生工作站

医生工作站的三个页面使用独立权限模块，但与护士工作站共享 `orders` 和 `charges` 记录。医生开立、修改、停止或撤销医嘱后，护士工作站读取的是同一条版本化记录。

```text
GET    /api/v1/projects/{projectId}/doctor-workstation/status
GET    /api/v1/projects/{projectId}/doctor-workstation/patients
GET    /api/v1/projects/{projectId}/doctor-workstation/orders
POST   /api/v1/projects/{projectId}/doctor-workstation/orders
GET    /api/v1/projects/{projectId}/doctor-workstation/orders/{id}
PUT    /api/v1/projects/{projectId}/doctor-workstation/orders/{id}
DELETE /api/v1/projects/{projectId}/doctor-workstation/orders/{id}?version=1
PATCH  /api/v1/projects/{projectId}/doctor-workstation/orders/{id}/stop
PATCH  /api/v1/projects/{projectId}/doctor-workstation/orders/{id}/revoke
GET    /api/v1/projects/{projectId}/doctor-workstation/charges
PATCH  /api/v1/projects/{projectId}/doctor-workstation/charges/{id}/cancel
```

除 `status` 外均需携带 `moduleCode`。`DOCTOR_ORDER` 管理医嘱 CRUD 和停止，`DOCTOR_ORDER_REVOCATION` 只管理医嘱撤销，`DOCTOR_FEE_CANCELLATION` 只管理费用撤销。医嘱编号和医生身份由后端生成；写操作使用 `version`，状态变化与审计同事务提交。完整字段、状态机和错误码见 [doctor-workstation.md](doctor-workstation.md)。

## 护士工作站

护士工作站不再调用旧 `/emis/*.json`。18 个菜单共用项目级在床患者、科室统计和 10 类记录资源：`orders`、`executions`、`charges`、`shifts`、`shift-templates`、`inspections`、`consultations`、`handovers`、`documents`、`advice-groups`。

```text
GET    /api/v1/projects/{projectId}/nurse-workstation/status
GET    /api/v1/projects/{projectId}/nurse-workstation/patients
GET    /api/v1/projects/{projectId}/nurse-workstation/statistics/departments
GET    /api/v1/projects/{projectId}/nurse-workstation/records/{resource}
POST   /api/v1/projects/{projectId}/nurse-workstation/records/{resource}
GET    /api/v1/projects/{projectId}/nurse-workstation/records/{resource}/{id}
PUT    /api/v1/projects/{projectId}/nurse-workstation/records/{resource}/{id}
DELETE /api/v1/projects/{projectId}/nurse-workstation/records/{resource}/{id}?version=1
PATCH  /api/v1/projects/{projectId}/nurse-workstation/records/{resource}/{id}/{action}
```

除 `status` 外，每次请求必须携带当前菜单的 `moduleCode`。后端先验证菜单是否允许访问目标资源，再按 Query/Create/Update/Delete/Export 权限位鉴权；客户端不能用费用菜单权限读取交班数据。列表及单条记录均应用部门、部门树、自定义部门或本人数据范围。

旧页面的院区差异字段位于 `fields` 对象，并按资源字段白名单校验；患者标识、业务号、业务时间、状态、部门、所有人和 `version` 是独立字段。更新、删除及状态动作必须提交最新 `version`，冲突返回 `409 CONCURRENT_MODIFICATION`。写操作与审计日志同事务提交，医嘱 `execute` 会在同一事务生成一条 `executions` 记录。

## SSO 项目入口

认证中心打开业务项目时追加：

```text
https://business.example/app?access_token=<token>&project_id=101&systemid=SYS-EXAMPLE&source=emis-auth
```

独立前端启动顺序：

1. 读取 `access_token`、`project_id` 和 `systemid`。
2. 将 Token 放入当前标签页 `sessionStorage`，从地址栏移除 Token。
3. 请求 `/api/v1/auth/me` 初始化当前用户、部门和院区。
4. 请求 `/api/v1/projects/{projectId}/session` 初始化项目菜单、路由、按钮权限和数据范围。
5. 任一真实接口失败时展示错误或重新登录，不使用前端写死菜单。

`project_id` 是当前项目的权限隔离边界，不能用医院编码替代，也不能切换到用户没有权限的项目。

## 项目会话响应

业务前端应以 `data.menus` 为菜单事实来源，以 `buttonPermissions` 和 `permissions` 作为操作授权来源。`data.routes` 是兼容旧 RuoYi/Vue 路由的结果，不应替代原始菜单。

项目菜单类型：

| `menuType` | 含义 | 前端处理 |
| --- | --- | --- |
| `M` | 目录 | 渲染为可展开父节点 |
| `C` | 页面 | 注册业务路由并渲染菜单项 |
| `F` | 按钮/动作 | 不进入导航，只用于动作授权 |

## 管理资源

统一资源路由：

```text
GET    /api/v1/admin/{resource}
POST   /api/v1/admin/{resource}
GET    /api/v1/admin/{resource}/{id}
PUT    /api/v1/admin/{resource}/{id}
DELETE /api/v1/admin/{resource}/{id}
```

`users`、`roles`、`departments` 查询必须携带 `project_id`，新增和修改必须提交 `projectId`。`campuses` 仅超级管理员可维护，`logs` 只读。院区编码、项目编码、项目 `systemId`、部门编码和完整业务权限码均由后端生成。

用户新增必须提交 `employeeNo`、`password`、`realName`、`deptId` 和至少一个 `roleIds`。`deptId` 与 `roleIds` 必须属于当前项目且处于启用状态；`userName` 由后端自动写为 `employeeNo`，客户端不再维护独立登录账号。更新用户时 `password` 留空表示不修改，并且只替换当前项目的角色，不会覆盖用户在其他项目的角色。

角色策略中的 `menuGrants` 使用 `{menuId}|{decimalMask}`，例如 `21|3,22|127`；`departmentIds` 使用逗号分隔的部门 ID。普通委托者只能提交自己拥有的菜单、操作位、部门范围和有效期。

## 挂号表单资源

犬伤注射、犬伤门诊、普通患者、发热患者和传染病登记均使用 REST 方法，不复用旧 `.json` 命名。列表/详情使用 `GET`，新增使用 `POST`，完整更新使用 `PUT`，删除使用 `DELETE`。每个菜单有独立业务模块码，接口同时执行项目隔离、权限位和行级数据范围校验。

| 菜单 | `resource` | 业务模块编码 |
| --- | --- | --- |
| 犬伤注射登记 | `dog-vaccinations` | `DOG_VACCINATION` |
| 犬伤门诊登记 | `dog-injuries` | `DOG_INJURY` |
| 普通患者登记 | `general-patients` | `GENERAL_REGISTRATION` |
| 发热患者登记 | `fever-patients` | `FEVER_REGISTRATION` |
| 传染病登记 | `infectious-diseases` | `INFECTIOUS_REGISTRATION` |

```text
GET    /api/v1/projects/{projectId}/registrations/{resource}
POST   /api/v1/projects/{projectId}/registrations/{resource}
GET    /api/v1/projects/{projectId}/registrations/{resource}/{id}
PUT    /api/v1/projects/{projectId}/registrations/{resource}/{id}
DELETE /api/v1/projects/{projectId}/registrations/{resource}/{id}
```

所有登记写操作由 `internal/registration.Service` 调用 MySQL repository。登记主表/明细、犬伤注射批次或流调数据与对应 `audit_logs` 记录在同一事务提交；审计写入失败时业务变更回滚。HTTP handler 不再在业务提交后单独补写审计。

`PUT` 为完整更新，删除成功返回 HTTP `204`。请求 JSON 使用 camelCase，未知字段返回 `400`。`projectId`、`departmentId`、`ownerUserId` 和登记人用户 ID 均由后端从路径及会话写入，前端传值不会覆盖。

登记记录、犬伤注射和流调响应均包含 `version`。更新必须提交最近一次查询得到的版本；版本过期返回 HTTP `409` 和 `errorCode=CONCURRENT_MODIFICATION`，前端应刷新记录后让用户重新确认，不能自动覆盖。

列表公共参数为 `pageNum`、`pageSize`、`startDate`、`endDate`、`patientName` 和 `condition`。犬伤门诊另支持 `treatmentCount`；犬伤注射支持 `vaccineType`、`vaccineBatchNumber`；发热和传染病支持 `triageDestination`，发热另支持 `visitType`。

犬伤注射与犬伤门诊通过子资源关联：

```text
GET  /api/v1/projects/{projectId}/registrations/dog-injuries/{id}/vaccinations
POST /api/v1/projects/{projectId}/registrations/dog-injuries/{id}/vaccinations
```

POST 接受单个 `DogVaccination`，也接受 1 至 3 条记录的数组。数组在同一数据库事务内写入并禁止重复 `vaccineType`，任一记录校验或写入失败时全部回滚。

发热登记的流行病学调查是一对一幂等子资源：

```text
GET /api/v1/projects/{projectId}/registrations/fever-patients/{id}/epidemiology
PUT /api/v1/projects/{projectId}/registrations/fever-patients/{id}/epidemiology
```

公共患者字段、各表单业务字段、必填校验和响应 schema 以 [openapi.yaml](openapi.yaml) 的 `RegistrationBase`、`DogVaccination`、`DogInjuryRegistration`、`GeneralRegistration`、`FeverRegistration`、`InfectiousRegistration`、`EpidemiologySurvey` 为准。

## 分诊超时规则

预检分诊和分诊室共用一个项目级规则资源：

```text
GET /api/v1/projects/{projectId}/triage/timeout-rules
PUT /api/v1/projects/{projectId}/triage/timeout-rules
```

GET 需要 `PRE_TRIAGE_REMINDER` 或 `TRIAGE_ROOM_REMINDER` 的 Query 位，PUT 需要任一模块的 Update 位。PUT 批量更新所提交的等级，已有记录必须携带最近查询得到的 `version`；冲突返回 `409 CONCURRENT_MODIFICATION`。规则更新与审计日志同事务提交，省略等级保持不变。完整字段、Vue Adapter 和迁移边界见 [triage-timeout-rules.md](triage-timeout-rules.md)。

## 群伤事件

预检分诊和分诊室创伤登记共用 `/triage/mass-casualty-events`，但继续接受两个菜单各自的权限模块码。事件下的协调记录使用 `/mass-casualty-events/{eventId}/coordinations` 嵌套 CRUD，人员使用 `/mass-casualty-events/{eventId}/members`。负责人编辑使用 PATCH，删除使用 DELETE；人员统计使用 `/triage/mass-casualty-statistics`。事件、协调和人员同时执行项目隔离与部门/本人行级范围；写操作携带 `version` 并与审计同事务提交。急诊建档先调用 MPI/HIS，未配置时返回真实 503，状态保持 `WAITING_EXTERNAL`。字段映射、错误码和 Vue 兼容结构见 [mass-casualty-events.md](mass-casualty-events.md)。

## 设备台账与租借维修

设备台账使用 `BASIC_DEVICE` 权限，租借、归还和维修使用 `PRE_TRIAGE_LEASE` 权限。设备、租借记录和维修记录
分别存储，所有列表按项目及行级数据范围查询。借出/送修需要 Device version；归还需要 Loan 与 Device 两个
version；维修完成需要 Repair 与 Device 两个 version。业务状态、记录和审计日志在同一事务提交。

```text
GET/POST    /api/v1/projects/{projectId}/equipment/devices
PUT/DELETE  /api/v1/projects/{projectId}/equipment/devices/{deviceId}
POST        /api/v1/projects/{projectId}/equipment/devices/{deviceId}/loans
PATCH       /api/v1/projects/{projectId}/equipment/devices/{deviceId}/loans/{loanId}/return
GET         /api/v1/projects/{projectId}/equipment/loans
POST        /api/v1/projects/{projectId}/equipment/devices/{deviceId}/repairs
PATCH       /api/v1/projects/{projectId}/equipment/devices/{deviceId}/repairs/{repairId}/complete
GET         /api/v1/projects/{projectId}/equipment/repairs
```

MPI 租借人查询为 `GET /equipment/borrower-lookup?visitCard=...`，未配置时返回真实 503。完整权限、字段、状态机、
事务和 Vue Adapter 约束见 [equipment-management.md](equipment-management.md)。

## 外部系统契约

MPI、HIS、LIS、PACS、CA 和打印能力通过 `internal/integration` 的类型接口注入。配置项统一包含 `enabled`、`base_url`、`token`、`timeout_seconds` 和 `retry_max`；只有幂等查询允许自动重试。

未启用或未配置的 Adapter 返回 HTTP `503` 和 `EXTERNAL_SYSTEM_UNAVAILABLE`；超时返回 `504 EXTERNAL_SYSTEM_TIMEOUT`；上游失败返回 `502 EXTERNAL_SYSTEM_ERROR`。测试替身只能通过 `NewWithAdapters` 注入测试，生产逻辑不会生成患者、签名或打印假数据。

当前 CA 与 MPI legacy 兼容入口已经使用同一 Adapter，未配置时返回真实错误，不再返回开发授权码、固定验签成功或虚构患者信息。HIS、LIS、PACS 和打印的具体生产协议仍为 `WAITING_EXTERNAL`。

## 旧接口兼容

旧 EMIS 客户端继续使用：

- `/cdr/emis/sso/*`、`/cdr/emis/emrbase/*`、`/cdr/emis/zgxx/*`；
- `/emis/sso/*`、`/emis/emg/*`、`/emis/ca/*`；
- `/auth/*` 及 `/auth/auth2/*`、`/auth/oauth/*`。

旧菜单接口根据 `systemid` 解析项目，从 `project_menus` 生成 `data.menuDTO.menuList` 和 `buttonList`。患者列表的字段和兼容接口见 [patient-list.md](patient-list.md)。

## 跨域

优先使用同源 `/api` 代理。确需跨域时，将前端 Origin 精确加入 `cors.allowed_origins`，并使用 Bearer Token；不要把后端绝对地址、Token、密码或患者敏感字段写入前端构建变量、日志或持久化缓存。
