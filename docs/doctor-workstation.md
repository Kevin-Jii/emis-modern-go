# 医生工作站 REST 契约

医生工作站提供医嘱管理、医嘱撤销和费用撤销三个项目级页面。医生开立的医嘱与护士执行共用 `nurse_workstation_records`，避免医生端和护士端出现两份状态不一致的医嘱。

## 权限边界

所有接口要求 Bearer 登录和项目访问权。除 `status` 外，请求必须携带 `moduleCode`，后端同时校验模块、资源、HTTP 方法和权限位。

| 页面 | `moduleCode` | 资源 | 允许操作 |
| --- | --- | --- | --- |
| 医嘱管理 | `DOCTOR_ORDER` | `orders` | Query、Create、Update、Delete、Export；停止使用 Update 位 |
| 医嘱撤销 | `DOCTOR_ORDER_REVOCATION` | `orders` | Query、Export；撤销使用 Update 位 |
| 费用撤销 | `DOCTOR_FEE_CANCELLATION` | `charges` | Query、Export；撤销使用 Update 位 |

三个模块不能互相替代。拥有 `DOCTOR_ORDER` Update 位不能调用医嘱撤销，拥有医嘱撤销权限也不能修改或删除医嘱。

列表、详情和写操作均应用项目隔离以及角色的部门、部门树、自定义部门或本人数据范围。前端隐藏按钮只是交互优化，后端始终重新鉴权。

## 接口

```text
GET    /api/v1/projects/{projectId}/doctor-workstation/status
GET    /api/v1/projects/{projectId}/doctor-workstation/patients?moduleCode=...

GET    /api/v1/projects/{projectId}/doctor-workstation/orders?moduleCode=...
POST   /api/v1/projects/{projectId}/doctor-workstation/orders?moduleCode=DOCTOR_ORDER
GET    /api/v1/projects/{projectId}/doctor-workstation/orders/{id}?moduleCode=...
PUT    /api/v1/projects/{projectId}/doctor-workstation/orders/{id}?moduleCode=DOCTOR_ORDER
DELETE /api/v1/projects/{projectId}/doctor-workstation/orders/{id}?moduleCode=DOCTOR_ORDER&version=1
PATCH  /api/v1/projects/{projectId}/doctor-workstation/orders/{id}/stop?moduleCode=DOCTOR_ORDER
PATCH  /api/v1/projects/{projectId}/doctor-workstation/orders/{id}/revoke?moduleCode=DOCTOR_ORDER_REVOCATION

GET    /api/v1/projects/{projectId}/doctor-workstation/charges?moduleCode=DOCTOR_FEE_CANCELLATION
GET    /api/v1/projects/{projectId}/doctor-workstation/charges/{id}?moduleCode=DOCTOR_FEE_CANCELLATION
PATCH  /api/v1/projects/{projectId}/doctor-workstation/charges/{id}/cancel?moduleCode=DOCTOR_FEE_CANCELLATION
```

列表参数为 `pageNum`、`pageSize`、`condition`、`emgSeq`、`startDate`、`endDate` 和 `state`。`condition` 同时检索患者姓名、就诊卡号、业务编号以及医嘱或费用名称。

## 医嘱写入

创建请求只提交患者上下文、业务时间和允许编辑的医嘱字段。`businessNo`、`fields.orderNo`、`physicianCode`、`physicianName`、项目、部门、所有人、状态和版本由后端生成或从登录会话写入，客户端传值不能覆盖。

```json
{
  "emgSeq": 12031,
  "patientId": 88,
  "vstCad": "V20260717001",
  "patientName": "示例姓名",
  "occurredAt": "2026-07-17 10:20:00",
  "fields": {
    "orderName": "静脉输液",
    "orderFlag": "5",
    "yzlx": "0",
    "drugQuan": 1,
    "zxdw": "组",
    "frequName": "立即",
    "supplyName": "静脉滴注",
    "tianshu": 1,
    "startTime": "2026-07-17 10:20:00",
    "yizhums": "观察输液反应"
  }
}
```

示例值只用于说明 JSON 结构，不会由服务写入数据库。`fields` 使用严格白名单，未知字段、嵌套对象和数组返回 `400 VALIDATION_ERROR`。

更新为完整业务字段更新并必须携带最近查询得到的 `version`。服务保留原患者、医嘱编号和医生身份，只允许 `PENDING` 或 `ACTIVE` 医嘱修改。删除同样只允许这两种状态。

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
| 401 | `AUTHENTICATION_REQUIRED` | 登录失效 |
| 403 | `PERMISSION_DENIED` | 缺少当前页面操作位 |
| 403 | `DATA_SCOPE_DENIED` | 没有可写入的行级数据范围 |
| 404 | `RESOURCE_NOT_FOUND` | 记录不存在或不在数据范围内 |
| 409 | `CONCURRENT_MODIFICATION` | 版本冲突 |
| 409 | `INVALID_STATE_TRANSITION` | 当前状态不允许操作 |
| 409 | `CHARGE_NOT_CANCELLABLE` | 已发药或已收费，不能撤销费用 |

完整 Schema 和每个响应见 [openapi.yaml](openapi.yaml)。
