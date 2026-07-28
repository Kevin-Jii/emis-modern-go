<!--
文件名称：doctor-workstation.md
功能说明：记录医生工作站相关的设计说明、使用约束与维护信息。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 医生工作站 REST 契约

医生工作站提供医嘱管理、医嘱开设、医嘱撤销和费用撤销四个项目级页面。医生开立的医嘱与护士执行共用 `nurse_workstation_records`，避免医生端和护士端出现两份状态不一致的医嘱。

## 权限边界

所有接口要求 Bearer 登录和项目访问权。除 `status` 外，请求必须携带 `moduleCode`，后端同时校验模块、资源、HTTP 方法和权限位。

| 页面 | `moduleCode` | 资源 | 允许操作 |
| --- | --- | --- | --- |
| 医嘱管理 | `DOCTOR_ORDER` | `orders` | Query、Create、Update、Delete、Export；停止使用 Update 位 |
| 医嘱开设 | `DOCTOR_ORDER` | `orders`、医嘱目录 | Query、Create、Update；提交暂存医嘱使用 Update 位 |
| 医嘱撤销 | `DOCTOR_ORDER_REVOCATION` | `orders` | Query、Export；撤销使用 Update 位 |
| 费用撤销 | `DOCTOR_FEE_CANCELLATION` | `charges` | Query、Export；撤销使用 Update 位 |

三个权限模块不能互相替代。医嘱管理和医嘱开设共用 `DOCTOR_ORDER`，但医嘱开设是患者上下文中的隐藏业务路由。拥有 `DOCTOR_ORDER` Update 位不能调用医嘱撤销，拥有医嘱撤销权限也不能修改或删除医嘱。

列表、详情和写操作均应用项目隔离以及角色的部门、部门树、自定义部门或本人数据范围。前端隐藏按钮只是交互优化，后端始终重新鉴权。

## 接口

```text
GET    /api/v1/projects/{projectId}/doctor-workstation/status
GET    /api/v1/projects/{projectId}/doctor-workstation/patients?moduleCode=...

GET    /api/v1/projects/{projectId}/doctor-workstation/order-entry/patient?moduleCode=DOCTOR_ORDER&emgSeq=...
GET    /api/v1/projects/{projectId}/doctor-workstation/order-entry/options?moduleCode=DOCTOR_ORDER
GET    /api/v1/projects/{projectId}/doctor-workstation/order-entry/items?moduleCode=DOCTOR_ORDER&kind=...
GET    /api/v1/projects/{projectId}/doctor-workstation/order-entry/parent-orders?moduleCode=DOCTOR_ORDER&emgSeq=...

GET    /api/v1/projects/{projectId}/doctor-workstation/orders?moduleCode=...
POST   /api/v1/projects/{projectId}/doctor-workstation/orders?moduleCode=DOCTOR_ORDER
GET    /api/v1/projects/{projectId}/doctor-workstation/orders/{id}?moduleCode=...
PUT    /api/v1/projects/{projectId}/doctor-workstation/orders/{id}?moduleCode=DOCTOR_ORDER
DELETE /api/v1/projects/{projectId}/doctor-workstation/orders/{id}?moduleCode=DOCTOR_ORDER&version=1
PATCH  /api/v1/projects/{projectId}/doctor-workstation/orders/{id}/confirm?moduleCode=DOCTOR_ORDER
PATCH  /api/v1/projects/{projectId}/doctor-workstation/orders/{id}/stop?moduleCode=DOCTOR_ORDER
PATCH  /api/v1/projects/{projectId}/doctor-workstation/orders/{id}/revoke?moduleCode=DOCTOR_ORDER_REVOCATION

GET    /api/v1/projects/{projectId}/doctor-workstation/charges?moduleCode=DOCTOR_FEE_CANCELLATION
GET    /api/v1/projects/{projectId}/doctor-workstation/charges/{id}?moduleCode=DOCTOR_FEE_CANCELLATION
PATCH  /api/v1/projects/{projectId}/doctor-workstation/charges/{id}/cancel?moduleCode=DOCTOR_FEE_CANCELLATION
```

列表参数为 `pageNum`、`pageSize`、`condition`、`emgSeq`、`startDate`、`endDate` 和 `state`。`condition` 同时检索患者姓名、就诊卡号、业务编号以及医嘱或费用名称。

## 医嘱开设目录

`patient` 按 `emgSeq` 返回当前项目和数据权限范围内的完整患者上下文，不要求患者已经占床。医生工作站的通用 `patients` 列表仍固定为 `usingBed=true`，开设页不得用在床列表反查结果判断患者是否已有诊断。

`options` 返回长期/临时医嘱、药房系统、剂量单位、给药方式、执行频次、领药频次和医生嘱托。`items` 使用 `kind=MEDICATION|SERVICE|TEXT` 分页检索当前项目的药品、收费服务或文本医嘱模板，可附带 `condition` 和 `systemCode`。药品来自 `medications`，服务和文本模板来自 `doctor_order_catalog_items`，均按 `projectId` 隔离。

`parent-orders` 必须提交当前患者的 `emgSeq`，只返回同一患者、当前数据权限内、状态可用且未挂接父医嘱的顶层医嘱。创建或更新时必须提交所选记录的 `parentOrderId`；服务端重新读取父医嘱并写入编号和名称，客户端不能只提交显示文本建立关联。

## 医嘱写入

创建请求只提交患者上下文、业务时间和允许编辑的医嘱字段。患者必须已有 `hisYsZd` 或 `preDgnCod` 诊断，否则返回 `400 PATIENT_DIAGNOSIS_REQUIRED`。患者标识由服务端按 `emgSeq` 和当前数据范围重新解析；`businessNo`、`fields.orderNo`、`physicianCode`、`physicianName`、项目、部门、所有人、状态和版本由后端生成或从登录会话写入，客户端传值不能覆盖。

```json
{
  "emgSeq": 12031,
  "patientId": 88,
  "vstCad": "V20260717001",
  "patientName": "示例姓名",
  "occurredAt": "2026-07-17 10:20:00",
  "fields": {
    "orderKind": "MEDICATION",
    "itemCode": "YP001",
    "orderName": "静脉输液",
    "orderType": "TEMPORARY",
    "dosage": 100,
    "dosageUnit": "mL",
    "frequencyCode": "ONCE",
    "frequencyName": "立即",
    "routeCode": "IVGTT",
    "routeName": "静脉滴注",
    "days": 1,
    "startTime": "2026-07-17 10:20:00",
    "description": "观察输液反应"
  }
}
```

示例值只用于说明 JSON 结构，不会由服务写入数据库。药品和收费服务的 `itemCode` 必须存在于当前项目目录；药品医嘱还必须提供有效的剂量、剂量单位、给药方式、执行频次和 1 至 999 天的天数。现代字段会与旧页面仍需读取的字段别名一同持久化。`fields` 使用严格白名单，未知字段、嵌套对象和数组返回 `400 VALIDATION_ERROR`。

创建先保存为 `PENDING` 草稿。更新为完整业务字段更新并必须携带最近查询得到的 `version`。服务保留原患者、医嘱编号和医生身份，只允许 `PENDING` 或 `ACTIVE` 医嘱修改。删除同样只允许这两种状态。

## 状态动作

```json
{
  "version": 3,
  "fields": {
    "stopTime": "2026-07-17 11:00:00",
    "stopReason": "病情调整"
  }
}
```

状态转换：

| 动作 | 原状态 | 目标状态 |
| --- | --- | --- |
| `confirm` | `PENDING` | `ACTIVE` |
| `stop` | `PENDING`、`ACTIVE`、`SPLIT` | `STOPPED` |
| `revoke` | `PENDING`、`ACTIVE`、`SPLIT` | `CANCELLED` |
| 费用 `cancel` | `PENDING`、`ACTIVE`、`CHARGED` | `CANCELLED` |

费用记录的 `fypb > 0` 或 `sfbz > 0` 时，医生工作站不能撤销，返回 `409 CHARGE_NOT_CANCELLABLE`。状态转换、字段补丁、版本递增和审计日志在同一事务完成。

## 并发与错误

所有更新、删除、停止和撤销均携带 `version`。版本过期返回 `409 CONCURRENT_MODIFICATION`，客户端必须刷新后重新确认，不能自动覆盖。

常见错误：

| HTTP | `errorCode` | 含义 |
| ---: | --- | --- |
| 400 | `VALIDATION_ERROR` | 参数、字段白名单、模块或资源不匹配 |
| 400 | `PATIENT_DIAGNOSIS_REQUIRED` | 患者尚未录入诊断，不能开设医嘱 |
| 401 | `AUTHENTICATION_REQUIRED` | 登录失效 |
| 403 | `PERMISSION_DENIED` | 缺少当前页面操作位 |
| 403 | `DATA_SCOPE_DENIED` | 没有可写入的行级数据范围 |
| 404 | `RESOURCE_NOT_FOUND` | 记录不存在或不在数据范围内 |
| 409 | `CONCURRENT_MODIFICATION` | 版本冲突 |
| 409 | `INVALID_STATE_TRANSITION` | 当前状态不允许操作 |
| 409 | `CHARGE_NOT_CANCELLABLE` | 已发药或已收费，不能撤销费用 |

完整 Schema 和每个响应见 [openapi.yaml](openapi.yaml)。
