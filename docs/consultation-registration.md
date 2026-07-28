<!--
文件名称：consultation-registration.md
功能说明：记录会诊登记相关的设计说明、使用约束与维护信息。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 会诊登记契约边界

旧版入口为 `/consultationReg`，模块码为 `not_menu_consultation_reg`，表名元数据为 `emis_not_menu_consultation_reg`。旧页面实际调用：

- `POST /emis/cst/listConsutantsForSign.json`，参数 `empid`，返回待会诊审签列表。
- `POST /emis/cst/signConsutants.json`，参数 `empid`、`signTime`、`cstSeqStr`、`cstDepCod`，提交审签状态。

现阶段 `emis-Unified-go` 没有可验证的会诊表结构、HIS/EMIS 来源连接、项目隔离字段或审签事务语义。为避免伪造患者/会诊数据，Go 已注册真实项目 REST 边界，但在权限校验通过后返回 `501 NOT_IMPLEMENTED`：

- `GET /api/v1/projects/{projectId}/consultation-registration/consultants?empid=...`，权限 `NOT_MENU_CONSULTATION_REG` 的 `Query` 位。
- `POST /api/v1/projects/{projectId}/consultation-registration/sign`，权限 `NOT_MENU_CONSULTATION_REG` 的 `Approve` 位。

需要 HIS/EMIS 提供会诊队列和审签事务的字段、主键、项目/院区映射、幂等规则及失败回滚语义后，才能新增迁移表、store 查询/事务实现，并将 `501` 切换为真实响应。金云分支所依赖的会诊详情接口同样未被纳入本轮，因为旧版没有可验证的独立 REST 契约。
