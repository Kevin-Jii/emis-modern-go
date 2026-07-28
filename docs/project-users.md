<!--
文件名称：project-users.md
功能说明：说明项目用户目录、角色引用数据和敏感字段边界。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 项目人员目录契约

## 人员检索

```text
GET /api/v1/projects/{projectId}/users?queryLike=张医生
```

接口只查询在当前项目拥有有效角色绑定且账号状态正常的用户。角色、用户角色绑定的 `valid_from/valid_until` 在 SQL 中生效；结果最多 50 条，只包含 `userId`、工号、账号、姓名和当前项目部门，不返回电话、邮箱、密码散列或其他敏感字段。

旧 Vue 的 `queryEmisUser` 已迁移该接口，`src/api/user-contract.js` 把统一字段适配为人员选择器依赖的 `usrno` 和 `usrname`。请求使用 Bearer Token 和路径中的项目 ID，不再提交 `empid`、`hospitalrdn` 或 `access_token`。

## 角色查询

```text
GET /api/v1/projects/{projectId}/users/roles?employeeNo=D001
```

省略 `employeeNo` 时查询当前登录用户。响应 `data.roles` 是当前项目的真实有效 `role_key` 数组，不会返回固定的护士、护士长或管理员角色。旧 `/emis/nrsconsent/getEmpType.json` 暂时保留兼容响应形状，但内部已经复用同一项目角色查询；部分旧模拟登录页在项目上下文建立前调用它，因此 Vue 包装仍标记为 `API_READY`，待这些登录流程移除后再切换新路径。

人员目录与角色编码属于项目内共享的非敏感参考数据，读取要求同一项目至少一个业务模块的 Query 位。该读取权限不授予用户、角色或部门维护能力。

## 免密登录边界

旧 `freeLogin` 和 `auth2/login` 曾把开发密码返回给浏览器，现统一返回 `501 NOT_IMPLEMENTED`，等待正式身份提供方接入。普通登录必须显式提交用户名和密码，不再用 `auth.dev_password` 补齐缺失密码。CA、MPI 和其他外部能力仍按结构化外部错误契约处理，不使用生产假数据。
