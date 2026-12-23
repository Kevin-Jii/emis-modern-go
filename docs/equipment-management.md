<!--
文件名称：equipment-management.md
功能说明：记录设备管理相关的设计说明、使用约束与维护信息。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 设备台账、租借与维修契约

设备域由三类项目资源组成：设备台账、租借记录和维修记录。旧 Vue 仍保留原页面入口，11 个
`preTriageLeaseRecord` 包装函数已通过 Adapter 切换到新 REST，不再调用 `/emis/device/*`。

## 权限边界

| 业务能力 | 模块编码 | 权限位 |
| --- | --- | --- |
| 设备台账查询、新增、修改、删除 | `BASIC_DEVICE` | Query/Create/Update/Delete |
| 租借页面读取设备共享事实 | `PRE_TRIAGE_LEASE` | Query |
| 借出设备、送修设备 | `PRE_TRIAGE_LEASE` | Create |
| 归还设备、完成维修 | `PRE_TRIAGE_LEASE` | Update |
| 租借与维修历史 | `PRE_TRIAGE_LEASE` | Query |

设备 GET 同时接受 `BASIC_DEVICE` 或 `PRE_TRIAGE_LEASE` Query，因为基础管理和租借工作台读取同一台账。
设备写操作只接受 `BASIC_DEVICE`，租借与维修操作只接受 `PRE_TRIAGE_LEASE`，两类角色不会互相获得写权限。
所有查询和详情操作继续应用项目隔离及角色的部门、部门树、自定义部门或本人数据范围。

## REST 资源

```text
GET    /api/v1/projects/{projectId}/equipment/devices
POST   /api/v1/projects/{projectId}/equipment/devices
PUT    /api/v1/projects/{projectId}/equipment/devices/{deviceId}
DELETE /api/v1/projects/{projectId}/equipment/devices/{deviceId}?version=...

POST  /api/v1/projects/{projectId}/equipment/devices/{deviceId}/loans
PATCH /api/v1/projects/{projectId}/equipment/devices/{deviceId}/loans/{loanId}/return
GET   /api/v1/projects/{projectId}/equipment/loans

POST  /api/v1/projects/{projectId}/equipment/devices/{deviceId}/repairs
PATCH /api/v1/projects/{projectId}/equipment/devices/{deviceId}/repairs/{repairId}/complete
GET   /api/v1/projects/{projectId}/equipment/repairs

GET /api/v1/projects/{projectId}/equipment/borrower-lookup?visitCard=...
```

设备类型来自项目级 `LEASE_DEVICE_TYPE` 字典。客户端只能提交类型编码、设备编号、排序和相应 version；
`projectId`、`departmentId`、`ownerUserId`、业务状态、创建人和审计字段始终由后端生成。

## 状态与并发

设备状态为 `AVAILABLE`、`LOANED`、`REPAIRING`。每台设备最多有一条 `BORROWED` 租借记录和一条
`IN_PROGRESS` 维修记录，数据库使用 generated active marker 与项目联合唯一索引保证该约束。设备编号
只在当前有效台账中唯一，软删除后可重新登记同类型、同编号设备，历史记录仍保留原 device ID。

- 借出需要最近的 Device version；事务内将设备改为 `LOANED`、新增 Loan 并写审计。
- 归还同时需要 Loan version 和 Device version；事务内完成 Loan、释放设备并写审计。
- 送修需要最近的 Device version；事务内将设备改为 `REPAIRING`、新增 Repair 并写审计。
- 维修完成同时需要 Repair version 和 Device version；事务内完成 Repair、释放设备并写审计。
- 借出或维修中的设备不能删除，返回 `409 EQUIPMENT_STATE_CONFLICT`。
- 任一 version 过期返回 `409 CONCURRENT_MODIFICATION`，前端保留弹窗并要求刷新后重试。

租借人和确认归还护士使用项目人员目录中的工号。后端再次验证所选人员属于当前项目，页面传入的姓名
不能覆盖服务端人员姓名。送修人和维修完成人直接使用当前认证用户。

## MPI 查询

`borrower-lookup` 通过类型安全的 `MPIClient.GetPatientByCard` 查询最小租借人身份，只返回患者 ID、姓名、
联系方式和就诊卡。调用在数据库事务之外执行，应用配置的超时和仅限幂等读取的有限重试；审计只记录
MPI 与成功/失败结果，不记录就诊卡值。

MPI 未配置时返回 `503 EXTERNAL_SYSTEM_UNAVAILABLE`，超时返回 `504 EXTERNAL_SYSTEM_TIMEOUT`，上游失败
返回 `502 EXTERNAL_SYSTEM_ERROR`。该接口当前状态为 `WAITING_EXTERNAL`，生产代码不会返回模拟患者数据。

## Vue Adapter

`src/api/equipment-contract.js` 保留旧页面字段：`deviceNo`、`deviceType`、`typeName`、`lesseeName`、
`outTime`、`res.data` 和 `res.page`。设备卡片另外保存 `activeLoanId/activeLoanVersion`、
`activeRepairId/activeRepairVersion` 和 Device `version`，归还与维修完成不会再按设备 ID 猜测活动记录。

基础设备页和租借工作台仍是两个独立导航页面，分别使用 `BASIC_DEVICE` 与 `PRE_TRIAGE_LEASE` 菜单权限。
这不是院区变体；默认院区与非默认院区通过同一项目上下文、字典和 Adapter 运行。

旧路由还登记了 `basic-Instrument-maintenance` 与 `basic-Instrument-nursing`。这两页与
`basic-device-manage` 分开注册，当前设备域没有仪器维护或仪器护理表、字段、权限模块和 REST。
`equipment_devices` 只保存租借库存台账，不能当作这两页的数据契约。
