<!--
文件名称：imitate-login.md
功能说明：记录模拟登录登录相关的设计说明、使用约束与维护信息。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 模拟登录入口

旧版 `not-menu-imitate-login` 使用 `/imitateLogin` 接收第三方链接参数，然后调用免登密钥接口和 HIS 患者查询接口，最后跳转到文书或护理页面。

当前没有可验证的外部身份、HIS 患者查询和目标业务路由协议。Go 服务因此只注册保护边界：

```text
POST /api/v1/projects/{projectId}/not-menu-imitate-login/entry
```

请求字段为 `employeeNo`、`visitCard`、`mode`（`1` 至 `6`）、`systemId` 和可选的 `patientNumber`。请求需要 Bearer Token 以及项目自定义权限 `{projectId}:IMITATE_LOGIN:ENTRY`。缺少认证返回 `401`，缺少权限返回 `403`，字段无效返回 `400`；字段合法但能力未接入时返回 `501 NOT_IMPLEMENTED`。

该边界不会读取或生成密码、Token、患者记录或目标路由，也没有业务写入。待外部契约具备后再补充 handler/service/store 实现和端到端测试。
