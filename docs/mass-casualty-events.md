<!--
文件名称：mass-casualty-events.md
功能说明：记录群伤伤员相关的设计说明、使用约束与维护信息。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 群伤事件 REST 契约

## 资源与权限

预检分诊和分诊室的“创伤登记”页面共用项目级资源：

```text
GET    /api/v1/projects/{projectId}/triage/mass-casualty-events
POST   /api/v1/projects/{projectId}/triage/mass-casualty-events
PUT    /api/v1/projects/{projectId}/triage/mass-casualty-events/{eventId}
DELETE /api/v1/projects/{projectId}/triage/mass-casualty-events/{eventId}?version=...
```

两个菜单仍保持独立授权边界。接口接受 `PRE_TRIAGE_INJURY` 或 `TRIAGE_ROOM_INJURY` 中对应的 Query、Create、Update、Delete 位，不把两个菜单的角色配置合并。角色和用户绑定的有效期由认证会话加载权限时处理。

群伤事件是业务记录，查询、更新和删除除项目隔离外还应用 `ALL`、`DEPARTMENT`、`DEPARTMENT_TREE`、`CUSTOM` 或 `SELF` 行级范围。新增记录的 `department_id` 与 `owner_user_id` 来自当前用户；没有可写数据范围时返回 `403 DATA_SCOPE_DENIED`。

## 数据与并发

`009_mass_casualty_events.sql` 创建 `mass_casualty_events`。可写字段为事件时间、事件类型编码、地点和内容；项目、部门、所有者、批次数、人数、状态、版本和时间戳由后端维护。人数由人员新增/删除事务根据有效人员重新计算，不接受前端直接覆盖。旧接口的批次口径无法从页面调用推断，`batch_count` 继续由服务端保留为 0，待 HIS 业务规则确认后再实现，当前不会用人员数量伪造批次。

`010_mass_casualty_coordinations.sql` 创建事件下的协调记录，并通过 `event_id + project_id` 复合外键保证父子记录属于同一项目。协调资源使用嵌套路径：

```text
GET    /api/v1/projects/{projectId}/triage/mass-casualty-events/{eventId}/coordinations
POST   /api/v1/projects/{projectId}/triage/mass-casualty-events/{eventId}/coordinations
PUT    /api/v1/projects/{projectId}/triage/mass-casualty-events/{eventId}/coordinations/{coordinationId}
DELETE /api/v1/projects/{projectId}/triage/mass-casualty-events/{eventId}/coordinations/{coordinationId}?version=...
```

协调记录通过父事件继承项目和行级访问边界。参加人员类型使用字符串数组，服务端去重并排序；参加人员类型、姓名、存在问题和改进意见至少填写一项。PUT/DELETE 使用独立 `version`，写入和审计日志同事务提交。

`013_mass_casualty_members.sql` 创建事件下的人员快照。人员列表、负责人编辑、删除和统计使用：

```text
GET    /api/v1/projects/{projectId}/triage/mass-casualty-events/{eventId}/members
PATCH  /api/v1/projects/{projectId}/triage/mass-casualty-events/{eventId}/members/{memberId}
DELETE /api/v1/projects/{projectId}/triage/mass-casualty-events/{eventId}/members/{memberId}?version=...
GET    /api/v1/projects/{projectId}/triage/mass-casualty-statistics
```

列表同时校验父事件和人员行级范围。PATCH 只接受 `principalName/version`；DELETE 软删除人员，并在同一事务中重算事件 `people_count`、递增事件 version 和写入审计。页面必须使用人员资源 `memberId`，`externalEncounterId/emgSeq` 只供旧转归组件和外部对账使用，不能作为本地更新或删除键。

新增群伤患者并急诊建档使用：

```text
POST /api/v1/projects/{projectId}/triage/mass-casualty-events/{eventId}/members/emergency-registration
```

服务先验证事件数据范围，再用就诊卡调用 MPI 获取主索引身份；MPI 姓名或性别与表单不一致时返回 `409 PATIENT_IDENTITY_MISMATCH`，不会调用 HIS。核验通过后才调用 HIS 创建急诊就诊。MPI 查询允许按配置重试；HIS 写操作只调用一次，且两者分别使用各自配置的超时。外部调用不持有数据库事务；上游成功后，本地人员、事件人数和审计才在同一事务提交。`external_encounter_id` 有项目级活动记录唯一约束，便于 HIS 成功而本地失败时人工对账和重试。未配置 MPI/HIS 返回 `503 EXTERNAL_SYSTEM_UNAVAILABLE`，因此该创建能力状态保持 `WAITING_EXTERNAL`。

列表使用标准分页：

```json
{
  "code": 200,
  "message": "success",
  "data": {
    "rows": [],
    "total": 0,
    "pageNum": 1,
    "pageSize": 20
  }
}
```

PUT 和 DELETE 必须携带最近一次列表返回的 `version`。过期版本返回 `409 CONCURRENT_MODIFICATION`。删除是带版本条件的软删除，状态改为 `DELETED`；业务变更和 `audit_logs` 在同一事务提交，审计失败会回滚业务操作。

## Vue Adapter

以下两个 API 目录共用事件、协调和人员 Adapter：

```text
src/api/menuPreExaminationTriage/preTriageInjury/index.js
src/api/menuRoomPreTriage/preTriageInjury/index.js
```

`src/api/mass-casualty-contract.js` 负责 `qsId/qsDate/qsType/qsSite/qsContent/pici/ppNums` 与事件 DTO 的双向映射，并把 `xietiaoId/xtryTypeCode/xrtyNames/czwt/gjyj/createDate` 映射到协调 DTO。人员 Adapter 保留 `ppName/ppSex/ppAge/emgSeq/fenJi/xyKeShi` 等旧展示字段，同时增加 `memberId/version` 供写操作。旧逗号分隔参加人员编码只存在于 Adapter，REST 使用字符串数组。请求体不会转发 `projectId`、部门、所有者、状态、人数或批次。

本轮迁移 7 个实际使用的人员包装：两个目录各自的人员列表和统计、分诊室负责人更新/删除，以及预检目录中的 MPI/HIS 急诊建档。两个目录的 `addQsPeople` 只有 import 或注释调用，继续标记 `UNUSED_LEGACY`，不会在缺少业务上下文时虚构本地新增接口。
