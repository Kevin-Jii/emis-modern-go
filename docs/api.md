<!--
文件名称：api.md
功能说明：记录后端接口约定、认证方式、错误结构和主要业务端点。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# API 与前端接入

## API 入口

新平台 JSON API：

| 类别 | 路径 |
| --- | --- |
| 健康检查 | `GET /healthz` |
| 认证 | `/api/v1/auth/login`、`/api/v1/auth/me`、`/api/v1/auth/profile`、`/api/v1/auth/password`、`/api/v1/auth/logout` |
| 平台菜单 | `GET /api/v1/portal/menus` |
| 项目 | `/api/v1/projects`、`/api/v1/projects/{projectId}` |
| 项目会话 | `GET /api/v1/projects/{projectId}/session` |
| 项目菜单 | `/api/v1/projects/{projectId}/menus` |
| 应用中心 | `/api/v1/projects/{projectId}/application-center*` |
| 管理资源 | `/api/v1/admin/{resource}` |
| 患者列表 | `/api/v1/projects/{projectId}/patients` |
| 健康教育目录 | `/api/v1/projects/{projectId}/health-education/items` |
| 项目业务字典 | `/api/v1/projects/{projectId}/dictionaries/items` |
| 项目知识库 | `/api/v1/projects/{projectId}/knowledge-base/libraries`、`/libraries/{knowledgeBaseId}/nodes` |
| 项目人员目录 | `/api/v1/projects/{projectId}/users`、`/users/roles` |
| 挂号表单 | `/api/v1/projects/{projectId}/registrations/{resource}` |
| 分诊超时规则 | `/api/v1/projects/{projectId}/triage/timeout-rules` |
| 群伤事件 | `/api/v1/projects/{projectId}/triage/mass-casualty-events` |
| 设备台账与租借维修 | `/api/v1/projects/{projectId}/equipment/*` |
| 护士工作站 | `/api/v1/projects/{projectId}/nurse-workstation/*` |
| 医生工作站 | `/api/v1/projects/{projectId}/doctor-workstation/*` |
| 评分评估 | `/api/v1/projects/{projectId}/gradeforms/{formType}*` |
| 急救中心管理系统 | `/api/v1/projects/{projectId}/first-aid/*` |
| 时间轴维护 | `/api/v1/projects/{projectId}/timeline-maintenance/*` |
| Document Center | `/api/v1/projects/{projectId}/document-center/*` |
| 第三方授信与信息交换 | `POST /api/v1/projects/{projectId}/third-party-exchanges` |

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

当前用户可通过 `PUT /api/v1/auth/profile` 修改姓名、手机号和邮箱。工号、部门、账号状态、角色与权限不属于个人资料自助范围。通过 `PUT /api/v1/auth/password` 修改密码时必须提交原密码、新密码和确认密码；成功后保留当前 Token，并注销该用户的其他登录会话。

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

## 项目知识库

认证平台管理端通过 `/knowledge-base` 维护项目知识库、树形节点、节点选项和部门使用范围。节点类型支持文本、日期、时间、数值、列表、单选框、复选框、系统字典和图片；节点可保存业务域、长度，选项可保存拼音码、五笔码和备注。

管理页面提供 XLSX 导入和导出：

```text
POST /knowledge-base/import
GET  /knowledge-base/libraries/{knowledgeBaseId}/export?project_id={projectId}
GET  /knowledge-base/nodes/{nodeId}/options/export?project_id={projectId}&knowledge_base_id={knowledgeBaseId}
```

导入为 `multipart/form-data`，字段包括 `projectId`、可选的 `knowledgeBaseId`、可选的 `nodeId` 和一个或多个同名 `file`。单次最多 8 个 XLSX 文件，单文件不超过 32 MB，请求总大小不超过 64 MB。支持以下格式：

- 系统导出的三工作表格式：`知识库`、`节点`、`选项`。重新导入到已选知识库时会替换该知识库的节点和选项。
- 旧版配对格式：同时选择包含 `知识库数据` 的 `dict_*.xlsx` 和包含 `知识库选择项` 的 `dict_item_*.xlsx`。
- 单工作表选项格式：至少包含“编码”和“名称”，可选“拼音码”“五笔码”“备注”“排序”“状态”；导入到已选节点时替换其选项，未选择节点时新建列表节点。

知识库导出固定包含 `知识库`、`节点`、`选项` 三张工作表；节点选项导出只包含当前列表/单选/复选节点的选项。导入需要 `system:knowledge-base:update`，创建新知识库或新节点还需要 `system:knowledge-base:create`；导出需要 `system:knowledge-base:read`。

业务前端读取当前部门可用知识库：

```text
GET /api/v1/projects/{projectId}/knowledge-base/libraries
GET /api/v1/projects/{projectId}/knowledge-base/libraries/{knowledgeBaseId}/nodes
```

普通项目成员只能读取 `department_knowledge_bases` 中与本人 `dept_id` 精确绑定且处于启用状态的知识库；未配置授权时列表为空。平台管理员和项目管理员可读取当前项目全部启用知识库。节点接口返回知识库元数据、树节点的 `parentId` 关系、业务域、长度及列表/单选/复选节点的选项，选项包含拼音码、五笔码和备注；停用节点和停用选项不会下发。

平台管理页（含停用项）使用独立前缀，不改变上面的业务只读契约：

```text
GET            /api/v1/projects/{projectId}/knowledge-base/management
GET/POST       /api/v1/projects/{projectId}/knowledge-base/management/libraries
GET/PUT/DELETE /api/v1/projects/{projectId}/knowledge-base/management/libraries/{knowledgeBaseId}
GET            /api/v1/projects/{projectId}/knowledge-base/management/libraries/{knowledgeBaseId}/export
GET/POST       /api/v1/projects/{projectId}/knowledge-base/management/libraries/{knowledgeBaseId}/nodes
GET/PUT/DELETE /api/v1/projects/{projectId}/knowledge-base/management/libraries/{knowledgeBaseId}/nodes/{nodeId}
GET            /api/v1/projects/{projectId}/knowledge-base/management/libraries/{knowledgeBaseId}/nodes/{nodeId}/options/export
GET/PUT        /api/v1/projects/{projectId}/knowledge-base/management/departments/{departmentId}/permissions
POST           /api/v1/projects/{projectId}/knowledge-base/management/import
```

管理端节点列表会返回全部停用项；单个节点选项超过 200 条时，响应会带上 `optionsTruncated` 和 `optionEditLimit`，并不再下发选项正文，页面需改用 Excel 导入导出维护选项。

## 动态应用中心

急诊业务系统的应用中心是项目级动态目录，不属于认证平台菜单。认证平台只负责签发登录上下文并打开急诊项目；进入项目后，前端读取：

```text
GET /api/v1/projects/{projectId}/application-center
```

该接口返回当前用户可访问的已启用应用及应用内菜单。菜单配置 `permissionModule` 时，后端要求当前用户拥有同一项目、同一模块的 Query 位；没有可访问菜单的应用不显示。`defaultPath` 不可访问时，后端回退到第一个可访问菜单。

项目管理员或拥有 `APPLICATION_CENTER_CONFIG` 对应 CRUD 位的角色可使用：

```text
GET/POST    /api/v1/projects/{projectId}/application-center/applications
GET         /api/v1/projects/{projectId}/application-center/application-catalog?query={query}
POST        /api/v1/projects/{projectId}/application-center/application-copies
PUT/DELETE  /api/v1/projects/{projectId}/application-center/applications/{applicationId}
GET/POST    /api/v1/projects/{projectId}/application-center/applications/{applicationId}/menus
PUT         /api/v1/projects/{projectId}/application-center/applications/{applicationId}/menus/reorder
PUT/DELETE  /api/v1/projects/{projectId}/application-center/applications/{applicationId}/menus/{menuId}
```

跨院区目录只允许拥有目标项目 Create 位的配置人员读取，并且只返回其他院区的应用、菜单树、按钮权限和来源项目元数据，不返回患者、用户或业务记录。复制时应用、菜单和按钮权限在同一事务中写入目标项目并生成新 ID；相同 `applicationKey` 标记为 `alreadyAdded`，重复编码或菜单路径返回 409 且整体回滚。

应用和菜单更新必须提交最近查询得到的 `version`，并发冲突返回 `409 CONCURRENT_MODIFICATION`。菜单移动接口一次提交所有发生位置变化的菜单，事务内更新 `parentMenuId`、`orderNum` 和版本；菜单页面的 `parentMenuId` 可为空，表示位于应用根级，目录始终位于根级。`applicationId`、`menuId`、`projectId`、版本和审计时间均由后端生成。菜单只保存符号 `componentKey`，Vue 前端通过本地白名单解析；未知键展示不可用状态，不能执行数据库中的动态 import 路径。

## Document Center

公共资源边界为 `/api/v1/projects/{projectId}/document-center`，所有 JSON 字段使用 camelCase：

```text
GET    /templates
POST   /templates
PUT    /templates
POST   /templates/{templateId}/publish
PUT    /templates/{templateId}/permissions
GET    /documents
POST   /documents
GET    /documents/{documentId}
PUT    /documents/{documentId}
POST   /documents/{documentId}/render
GET    /render-jobs
GET    /render-jobs/{jobId}
GET    /render-jobs/{jobId}/file
```

模板保存 `code/name/description/version/status/paperSize/orientation/margins/bodyHtml/printCss`；文书保存 `templateId/templateVersion/title/patientId/patientName/visitNo/contentHtml/status`。模板和文书更新要求携带当前 `version`，服务端按项目条件执行乐观锁更新。

Document Center 使用项目业务模块 `DOCUMENT_CENTER`。查询、新增、修改分别使用掩码位 `1/2/4`；发布、模板权限替换、PDF 渲染使用自定义权限 `PUBLISH`、`PERMISSIONS`、`RENDER`。渲染复用 Go `integration.PrintService`；可启用本地 Chrome HTML-to-PDF 适配器，部署未注入 PDF 适配器时返回 `501 NOT_CONFIGURED`，不会返回假 PDF。任务列表和文件读取均按项目隔离并要求查询权限。


### 电子病历编辑器

编辑器结构化支撑（模板段落/字段/下拉选项/知识库引用、草稿/版本/签名/修订/续打/打印一体化）：

```text
GET    /document-center/editor/bootstrap?templateId=|templateCode=&documentId=
PUT    /document-center/documents/{documentId}/draft
POST   /document-center/documents/{documentId}/sign
GET    /document-center/documents/{documentId}/versions
GET    /document-center/documents/{documentId}/versions/{version}
POST   /document-center/documents/{documentId}/revise
```

- 字段定义存模板 `protectedFields`，每项 `{key,label,type,section,required,readonly,placeholder,defaultValue,options:[{label,value}],dictionaryType,knowledge:{libraryCode,nodeCode}}`；`type` 为 `text/textarea/number/date/datetime/select/radio/checkbox/boolean`，`select/radio/checkbox` 必须给 `options/dictionaryType/knowledge` 之一。旧格式 `{id,locked}` 兼容。模板创建/更新时服务端校验 schema（key 唯一、类型、选项源），无效返回 400。
- `bootstrap` 一次返回 `template/fields/sections/optionSources/document/editable/canRevise/revisePath/print`。静态选项随 `optionSources` 返回；`dictionary` 选项调平台 `GET /api/v1/projects/{projectId}/dictionaries/items?typeCodes=<dictionaryType>`；`knowledge` 选项调平台知识库节点接口按 `libraryCode/nodeCode` 定位（知识库/字典在平台服务，急诊不跨库校验选项成员）。
- 文书结构化值存 `fieldValues`（键为字段 `key`）；创建/更新/草稿时校验未知键、类型与静态选项成员，`status=FINAL` 与签名时另校验必填完整，缺失返回 `422 DOCUMENT_FIELDS_INCOMPLETE` 并带 `data.missing/invalid`。`contentHtml` 为空且给了 `fieldValues` 时，服务端按模板正文 `{{field.<key>}}` 组合正文（select 显示 label）。
- `draft` 为自动保存：乐观锁 `version`，必填可暂缺，状态保持 `DRAFT`。每次创建/更新/草稿/签名同事务写 `document_versions` 快照，`versions` 列表不带正文、详情带正文与 `fieldValues`，快照带 `changeType`（`CREATE/EDIT/DRAFT/SIGN/REVISE_FORK/REVISE_SIGN/SUPERSEDED`）/`changeReason/createdByName`。
- `sign` 请求 `{version, signatureImage?}`：必填完整才可签，签名后 `status=FINAL`、`signatureStatus=SIGNED` 并锁定（再编辑/重复签名返回 `409 DOCUMENT_SIGNED`）。`signatureImage` 可空（仅记录签名人/时间，不生成假签名图）；非空必须是图片 data URI。权限为文书中心更新位或自定义 `SIGN` 任一。
- 内嵌字段节点：正文可用 `<span data-field-key="<key>">显示文本</span>` 内嵌字段，`fieldValues` 为唯一真相源——创建/更新/草稿/签名/渲染时服务端对账节点（未知 key、重复节点、只读字段改值返回 `422` 带 `data.invalid`；正文含节点时签名要求每个必填字段都有节点，缺失记 `data.missing`）并以 `fieldValues` 重新生成节点显示文本（select 显示 label、转义 HTML），手改节点文本不落库，前端编辑节点须同步 `fieldValues`。残留 `{{field.<key>}}` 一并替换。
- 模板快照：文书创建时固化字段定义/`bodyHtml`/`printCss`/页眉页脚/纸张/边距到 `templateSnapshot`，之后 `bootstrap`/编辑/签名/打印以快照为准，模板改版不回溯已建文书（换模板更新才重新固化）；无快照的历史文书回退当前模板。文书详情带 `templateSnapshot`，列表不带。
- 修订模式：已签文书 `POST /documents/{id}/revise` 请求 `{version?, reason}`（reason 必填）fork 修订草稿并返回 201，草稿带 `amendmentOf/baseVersion/amendmentReason`；已有打开的修订草稿时幂等返回该草稿。修订草稿走正常 draft/sign，重新签名后原签名件 `supersededBy` 指向修订件（原件保留、不可再修订，返回 `409 DOCUMENT_SUPERSEDED`；未签名文书修订返回 `409 DOCUMENT_NOT_SIGNED`）。
- 续打与签名入印：`render` body 可空（全量）；续打传 `{mode:"continuation", sinceVersion, topBlankMm?, pageRange?}`，只渲染 `sinceVersion` 快照之后新增/变更的顶层正文块，页首预留 `topBlankMm`（0-260）空白，抑制页眉页脚防重印；`sinceVersion` 等于当前版本或无新增块返回 `422 CONTINUATION_NO_NEW_CONTENT`，基准快照不存在返回 `422 CONTINUATION_BASE_NOT_FOUND`。`pageRange` 形如 `"2"`、`"2-3"`、`"2,4-5"`，PDF 只保留选定页（越界/结构不支持明确失败，不静默全量）。已签名文书自动签名入印：正文/页眉/页脚可用 `{{signature.name}}`、`{{signature.date}}`、`{{signature.image}}`（别名 `signedByName/signedAt/signatureImage`）占位，未自带占位时服务端在正文末尾追加签名块（签名图有才印）。render job 落 `documentVersion/templateVersion/contentHash/pageCount/requestedBy/mode/sinceVersion/topBlankMm/pageRange` 做打印溯源。
- 乐观锁冲突 `409 CONCURRENT_MODIFICATION` 与已签名锁定 `409 DOCUMENT_SIGNED` 的 `data` 带 `documentId/latestVersion/version`，前端可直接提示刷新到最新版本。打印走既有 `POST /documents/{documentId}/render` + `render-jobs/{jobId}` 轮询 + `/file` 取 PDF；`bootstrap.print` 给出路径模板。

## 评分评估

评分评估使用项目业务模块 `GRADEFORMS`，数据写入 `gradeform_records`，并以 `project_id + emg_seq` 关联真实患者。接口同时应用项目、部门/本人数据范围和 CRUD 权限，不允许跨项目读取或改写量表：

```text
GET/POST    /api/v1/projects/{projectId}/gradeforms/{formType}
GET/PUT     /api/v1/projects/{projectId}/gradeforms/{formType}/{recordId}
DELETE      /api/v1/projects/{projectId}/gradeforms/{formType}/{recordId}?version=1
```

`formType` 为 `rating`、`braden` 或 `sys-assess`。旧 `sysAssess/forms` 下的独立量表统一使用 `sys-assess` 资源，并在 `fields.assessmentKind` 中保存稳定量表键；列表可传同名查询参数，避免 ADL、GCS、NRS、Padua 等记录混排。每日综合系统评估兼容旧版没有量表键的历史数据。

`assessmentKind` 与 `legacyFormKey` 必须同时提交且保持下列配对，记录创建后不能改成另一类量表：

```text
daily-system-assessment/editForm
adl/ADL                         analgesia/Analgesia
braden/Braden                   braden-qs/BradenQS
braden-qs-copy/BradenQS-copy    braden-qs-yw/BradenQS-yw
caprini/Caprini                 fall-bed-xh/FallBed-Xh
fall-bed-yh/FallBed-Yh          fall-bed-yw/FallBed-Yw
fall-bed-zcdd/FallBed-Zcdd      fall-bed-children-jy/FallBed-children-jy
gcs/GCS                         gcs-yw/GCS-YW
nrs/NRS                         nsars/NSARS
padua/Padua                     incontinence-dermatitis/incontinenceDermatitis
nutrition/nutrition             ts/ts
```

响应始终提供统一主键 `recordId`；同时保留旧页面主键别名：通用系统评估为 `xtpgSeq`，评分登记为 `pgId`，GCS/GCS-YW 额外提供 `gcsSeq`。NRS 的 VRS、行为学、FLACC、PAINAD、危重患者观察和 NIPS 模式依赖项目数据库中的 `TTPF_*` 字典；缺少真实字典时前端必须阻止保存，不得使用静态分值替代。

临床字段保留旧 Vue 使用的 camelCase 键，并在 `fields` 中真实持久化；响应同时提供 `fields` 和旧表格需要的顶层扁平字段。服务端只校验字段结构、大小、患者和并发版本，不伪造临床选项、分值、护士签名或评估结论。更新和删除必须提交最新 `version`，冲突返回 `409 CONCURRENT_MODIFICATION`。

## 医生工作站

医生工作站提供医嘱管理、医嘱开设、医嘱撤销和费用撤销四个能力页面，并与护士工作站共享 `orders` 和 `charges` 记录。医嘱管理与患者上下文中的医嘱开设页面共用 `DOCTOR_ORDER`，其余两个页面继续使用独立权限模块。医生开立、修改、提交、停止或撤销医嘱后，护士工作站读取的是同一条版本化记录。

```text
GET    /api/v1/projects/{projectId}/doctor-workstation/status
GET    /api/v1/projects/{projectId}/doctor-workstation/patients
GET    /api/v1/projects/{projectId}/doctor-workstation/order-entry/patient
GET    /api/v1/projects/{projectId}/doctor-workstation/order-entry/options
GET    /api/v1/projects/{projectId}/doctor-workstation/order-entry/items
GET    /api/v1/projects/{projectId}/doctor-workstation/order-entry/parent-orders
GET    /api/v1/projects/{projectId}/doctor-workstation/orders
POST   /api/v1/projects/{projectId}/doctor-workstation/orders
GET    /api/v1/projects/{projectId}/doctor-workstation/orders/{id}
PUT    /api/v1/projects/{projectId}/doctor-workstation/orders/{id}
DELETE /api/v1/projects/{projectId}/doctor-workstation/orders/{id}?version=1
PATCH  /api/v1/projects/{projectId}/doctor-workstation/orders/{id}/confirm
PATCH  /api/v1/projects/{projectId}/doctor-workstation/orders/{id}/stop
PATCH  /api/v1/projects/{projectId}/doctor-workstation/orders/{id}/revoke
GET    /api/v1/projects/{projectId}/doctor-workstation/charges
PATCH  /api/v1/projects/{projectId}/doctor-workstation/charges/{id}/cancel
```

除 `status` 外均需携带 `moduleCode`。`DOCTOR_ORDER` 管理患者上下文、目录查询、医嘱 CRUD、草稿提交和停止，`DOCTOR_ORDER_REVOCATION` 只管理医嘱撤销，`DOCTOR_FEE_CANCELLATION` 只管理费用撤销。通用患者列表保持只查询在床患者；医嘱开设页通过 `order-entry/patient?emgSeq=...` 读取不受占床状态限制的完整患者。开设医嘱时患者身份按 `emgSeq` 重新解析且必须已有诊断；药品和服务编码必须来自当前项目目录。新医嘱先保存为 `PENDING`，通过 `confirm` 携带最新 `version` 提交为 `ACTIVE`。医嘱编号和医生身份由后端生成，状态变化与审计同事务提交。完整字段、状态机和错误码见 [doctor-workstation.md](doctor-workstation.md)。

## 护士工作站

护士工作站不再调用旧 `/emis/*.json`。除输液贴外的菜单共用项目级在床患者、科室统计和 10 类本地记录资源：`orders`、`executions`、`charges`、`shifts`、`shift-templates`、`inspections`、`consultations`、`handovers`、`documents`、`advice-groups`。输液贴由 HIS 和 PrintService 提供独立类型安全契约，不存入通用 `fields` JSON。

```text
GET    /api/v1/projects/{projectId}/nurse-workstation/status
GET    /api/v1/projects/{projectId}/nurse-workstation/patients
GET    /api/v1/projects/{projectId}/nurse-workstation/statistics/departments
GET    /api/v1/projects/{projectId}/nurse-workstation/infusion-labels
PATCH  /api/v1/projects/{projectId}/nurse-workstation/infusion-labels/{prescriptionNo}/sort
POST   /api/v1/projects/{projectId}/nurse-workstation/infusion-labels/print-jobs
GET    /api/v1/projects/{projectId}/nurse-workstation/records/{resource}
POST   /api/v1/projects/{projectId}/nurse-workstation/records/{resource}
GET    /api/v1/projects/{projectId}/nurse-workstation/records/{resource}/{id}
PUT    /api/v1/projects/{projectId}/nurse-workstation/records/{resource}/{id}
DELETE /api/v1/projects/{projectId}/nurse-workstation/records/{resource}/{id}?version=1
PATCH  /api/v1/projects/{projectId}/nurse-workstation/records/{resource}/{id}/{action}
```

通用 patients/statistics/records 请求必须携带当前菜单的 `moduleCode`。后端先验证菜单是否允许访问目标资源，再按 Query/Create/Update/Delete/Export 权限位鉴权；客户端不能用费用菜单权限读取交班数据。输液贴专用路径固定使用 `NURSE_INFUSION_LABEL`，查询、排序、打印分别要求 Query、Update、Export。所有列表及目标处方均应用部门、部门树、自定义部门或本人数据范围。

旧页面的院区差异字段位于 `fields` 对象，并按资源字段白名单校验；患者标识、业务号、业务时间、状态、部门、所有人和 `version` 是独立字段。更新、删除及状态动作必须提交最新 `version`，冲突返回 `409 CONCURRENT_MODIFICATION`。写操作与审计日志同事务提交，医嘱 `execute` 会在同一事务生成一条 `executions` 记录。

输液贴列表是可重试的幂等 HIS 查询；排序、PrintService 提交和 HIS 已打印标记均只执行一次。预览返回真实渲染文件，打印返回任务编号。外部适配器未配置时返回 `503 EXTERNAL_SYSTEM_UNAVAILABLE`，不会生成模拟医嘱或打印结果。打印请求只向 PrintService 传递处方号列表和服务端模板编码，不包含患者姓名、电话等身份字段。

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

## 预检登记表单规则

预检登记通过 `GET /api/v1/projects/{projectId}/pre-triage/base-parm-code?type=1` 读取项目真实维护的表单规则。响应保留旧版 `paramCode`、`info`、`isRequired`、`isShow`、`isAlert` 字段；规则存储在 `pre_triage_form_parameters`，迁移不预置任何模拟规则。接口需要 `PRE_TRIAGE` Query 位。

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

## 急救中心与动态表单平台

`first-aid-web` 使用 `FIRST_AID_APP` 获取急救启动信息。动态表单是急诊、急救和 `dynamic-form-web` 共同使用的项目级能力，权限模块为 `DYNAMIC_FORM_DESIGNER` 和 `DYNAMIC_FORM_RECORD`。

```text
GET         /api/v1/projects/{projectId}/first-aid/bootstrap
GET         /api/v1/projects/{projectId}/dynamic-forms
PUT/DELETE  /api/v1/projects/{projectId}/dynamic-forms/{formId}
GET/POST    /api/v1/projects/{projectId}/dynamic-form-records
GET/PUT/DELETE /api/v1/projects/{projectId}/dynamic-form-records/{recordId}
```

表单定义在项目内按 `formId` 和 `code` 唯一，最大 2 MiB，状态为 `draft/published/archived`。服务端返回 `storageVersion`，更新和删除必须使用最近版本；冲突返回 `409 VERSION_CONFLICT`。业务记录只能关联已发布表单，状态为 `DRAFT/FINAL/VOID`，按 `subjectType + subjectId` 绑定患者、就诊或其他业务对象。

旧 `/first-aid/dynamic-forms*` 与 `/first-aid/dynamic-form-records*` 暂时保留为兼容别名。共享的是组件和服务契约，数据仍按调用方 `projectId` 隔离。

旧 `emergency-vue` 的患者、专病中心、质控和基础配置接口尚未因此自动迁移。未注册的新路径必须保持 404，不能通过 legacy fallback 或 mock 返回成功。详细迁移边界见前端仓库 `docs/first-aid/`。

## 时间轴维护

时间轴定义是项目级版本化配置，权限模块为 `TIMELINE_MAINTENANCE`。维护接口返回阶段和节点的完整文档；阶段顺序、节点顺序、颜色、建议时限和发布状态在一次写入中提交，避免展示端读取到半成品配置。

```text
GET/POST       /api/v1/projects/{projectId}/timeline-maintenance/definitions
GET/PUT/DELETE /api/v1/projects/{projectId}/timeline-maintenance/definitions/{timelineId}
GET            /api/v1/projects/{projectId}/timeline-maintenance/components/{timelineCode}
```

维护列表和详情需要 `TIMELINE_MAINTENANCE` Query 位，新建、更新和删除分别需要 Create、Update、Delete 位。更新请求与删除查询参数必须携带最近读取的 `version`；并发冲突返回 `409 CONCURRENT_MODIFICATION`，编码重复返回 `409 TIMELINE_CODE_EXISTS`。

展示组件接口只返回 `PUBLISHED` 状态的定义。当前项目内具备任一业务 Query 权限的登录用户可以读取，响应包含 `ETag` 和私有短缓存，适合患者工作区和急救流程页面复用。迁移不会自动发布示例临床流程，管理员需在维护页审核 ATLS 模板后保存并发布。

## 外部系统契约

MPI、HIS、LIS、PACS、CA 和打印能力通过 `internal/integration` 的类型接口注入。配置项统一包含 `enabled`、`base_url`、`token`、`timeout_seconds` 和 `retry_max`；只有幂等查询允许自动重试。

跨机构信息交换使用 `POST /api/v1/projects/{projectId}/third-party-exchanges`。客户端只提交合作方、交换对象、最小权限 scope、用途、操作和业务 payload；第三方 token 由注入的 `ThirdPartyExchangeClient` 在服务端获取和持有。接口需要 `{projectId}:THIRD_PARTY_EXCHANGE:EXECUTE` 和 `Idempotency-Key`，禁止在任意 payload 层级携带凭据字段。完整契约见 [第三方授信与信息交换接口](third-party-exchange.md)。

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
