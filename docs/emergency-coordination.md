<!--
文件名称：emergency-coordination.md
功能说明：记录急诊协同相关的设计说明、使用约束与维护信息。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 急诊协同模块

## 范围

急诊协同模块把六项优先业务建立在统一的项目级记录和事件时间轴上：

| 资源 | 业务模块 | 权限码 |
| --- | --- | --- |
| `patient-flows` | 患者流转中心 | `EMERGENCY_FLOW` |
| `triage-queue` | 候诊叫号与二次分诊 | `EMERGENCY_TRIAGE_QUEUE` |
| `green-pathways` | 绿色通道路径 | `EMERGENCY_PATHWAY` |
| `critical-values` | 危急值闭环 | `EMERGENCY_CRITICAL_VALUE` |
| `resuscitations` | 抢救事件与复苏记录 | `EMERGENCY_RESUSCITATION` |
| `dispositions` | 转归与床位协同 | `EMERGENCY_DISPOSITION` |

每个资源提供列表、详情、创建、更新、事件时间轴和状态流转接口。临床记录不提供物理删除；终止、取消和完成均通过版本化状态事件表达。

## 数据边界

- `emergency_coordination_records` 保存当前工作状态、优先级、节点、位置、负责人、期限和结构化扩展字段。
- `emergency_coordination_events` 是追加式业务时间轴，保存叫号、复评、路径节点、危急值处置、抢救操作和转归动作。
- 创建记录时从真实 `patients` 行复制部门和所有者范围；查询和写入同时执行项目隔离、患者 `PATIENT` 查询权限和部门/本人数据范围。
- 更新、追加事件和状态流转必须提交 `version`，冲突返回 `409 CONCURRENT_MODIFICATION`。
- 写操作与 `audit_logs` 在同一数据库事务提交。
- 危急值创建、重新分派和升级会向被分派人员写入现有 `user_notifications`，不生成外部 LIS/PACS 数据。

## 通用接口

```text
GET  /api/v1/projects/{projectId}/emergency-coordination/summary
GET  /api/v1/projects/{projectId}/emergency-coordination/{resource}
POST /api/v1/projects/{projectId}/emergency-coordination/{resource}
GET  /api/v1/projects/{projectId}/emergency-coordination/{resource}/{recordId}
PUT  /api/v1/projects/{projectId}/emergency-coordination/{resource}/{recordId}
GET  /api/v1/projects/{projectId}/emergency-coordination/{resource}/{recordId}/events
POST /api/v1/projects/{projectId}/emergency-coordination/{resource}/{recordId}/events
POST /api/v1/projects/{projectId}/emergency-coordination/{resource}/{recordId}/transition
```

## 状态机

- 患者流转：候诊、接诊、抢救、留观、待入院、待转院，最终进入入院、转院、离院或关闭。
- 候诊队列：候诊、叫号、接诊、过号、需要复评，最终完成或取消。
- 绿色通道：运行、暂停，最终完成或取消。
- 危急值：新建、已通知、已确认、处理中、已升级，最终解决或取消。
- 抢救记录：抢救中、病情稳定、已转运、终止，最终关闭。
- 转归协同：待处理、已接收、转运中、拒绝，最终完成或取消。

服务端拒绝跨状态机跳转，所有状态变化都会形成时间轴事件。
