<!--
文件名称：triage-timeout-rules.md
功能说明：记录分诊超时相关的设计说明、使用约束与维护信息。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 分诊超时规则契约

## 资源边界

`triage_timeout_rules` 保存一个项目共享的分诊等级超时配置。预检分诊和分诊室两个旧页面使用同一资源，不按页面、院区变体或科室复制规则。`project_id` 是隔离边界；`department_id` 和 `owner_user_id` 只记录初次创建来源，前端不能写入或覆盖。

`008_triage_timeout_rules.sql` 为已有项目幂等补齐 0 至 4 级记录，超时时间初始为空。新项目可以通过 `version=0` 创建缺失等级；唯一索引 `project_id + triage_level_code` 防止并发创建重复记录。

## REST

```text
GET /api/v1/projects/{projectId}/triage/timeout-rules
PUT /api/v1/projects/{projectId}/triage/timeout-rules
Authorization: Bearer <token>
```

GET 需要 `PRE_TRIAGE_REMINDER` 或 `TRIAGE_ROOM_REMINDER` 的 Query 位；PUT 需要任一模块的 Update 位。项目超级管理员和项目管理员继续按统一权限规则拥有访问能力。该资源是项目级共享配置，不应用患者记录的部门/本人数据范围，也不会把同一规则拆成多份。

PUT 请求示例：

```json
{
  "rules": [
    {"triageLevelCode": "0", "timeoutMinutes": 5, "version": 1},
    {"triageLevelCode": "1", "timeoutMinutes": 10, "version": 1},
    {"triageLevelCode": "2", "timeoutMinutes": 30, "version": 1},
    {"triageLevelCode": "3", "timeoutMinutes": 60, "version": 1}
  ]
}
```

等级编码只能是 `0` 至 `4`，同一批次不能重复；分钟数为空表示该等级不提醒，非空时范围为 1 至 1440，且批次内至少配置一个等级。省略的等级保持不变，以兼容只展示四级规则的分诊室页面。

已有记录使用最近一次 GET 返回的 `version`。过期版本返回 HTTP `409` 和 `CONCURRENT_MODIFICATION`；前端应重新查询并让用户确认，不能静默覆盖。所有等级更新和一条 `audit_logs` 记录在同一事务提交，任一更新或审计失败时全部回滚。

## Vue 兼容

两个旧 API 文件中的 `getOutTimeRule` 和 `saveOutTimeRule` 已迁移到同一 REST：

```text
src/api/menuPreExaminationTriage/preTriageReminder/index.js
src/api/menuRoomPreTriage/preTriageReminder/index.js
```

`src/api/triage-timeout-contract.js` 把新 DTO 适配为旧页面依赖的 `res.data.data`、`fzcode`、`fzname`、`fzouttime` 和 `fzTimeouts` JSON 字符串。项目、部门、用户和旧 `yljgdm` 不进入新请求体；版本字段随旧对象保留并在保存时回传。

## 候诊超时提醒列表

列表已切换为项目级只读 REST：

```text
GET /api/v1/projects/{projectId}/pre-triage/outtimelist
GET /api/v1/projects/{projectId}/triage-room/outtimelist
Authorization: Bearer <token>
```

服务端读取当前项目未转归患者和 `triage_timeout_rules`，按收治时间与分诊等级阈值计算超时分钟数。查询需要 `PRE_TRIAGE_REMINDER` 或 `TRIAGE_ROOM_REMINDER` 的 Query 位，并继续应用患者部门/本人数据范围。

## 提醒确认与实时推送

提醒确认目前没有可验证的本地持久化契约，因此不新增确认 REST，也不在页面上提供确认动作。审查结果如下：

- `patients` 保存就诊、分诊、转归、审签、绿色通道和生命周期字段。`signed_at` / `shenqian_status` 表示审签，`cst_dsp_cod` / `sql_dat` 表示转归，`twice_triage` 表示二次分诊，`state` 是患者状态展示字段。这些字段都不能当作候诊超时提醒确认。
- `triage_timeout_rules` 只保存项目分诊等级超时阈值。
- 迁移中没有 `triage_timeout_reminder*` 确认表，也没有提醒确认列。
- `user_notifications` 的类别是危急值、会诊、床位、检查完成和待审签，不包含候诊超时提醒。
- `emergency_coordination_records.record_kind` 只覆盖患者流转、候诊复评、绿色通道、危急值、抢救和转归，不能复用为超时提醒确认。
- 已有患者写接口会改绿色通道、审签、转归或删除状态，写入这些临床/生命周期结果不等于确认超时提醒。

在补齐独立确认表或经过评审的患者确认字段之前，列表继续按实时计算结果返回全部未转归超时患者。WebSocket 或其他实时推送在本仓库没有对应升级入口或消息基础设施，页面保持手动刷新。LIS 危急值确认保持 `WAITING_EXTERNAL`，本批没有伪造实现。
