# 第三方授信与信息交换接口

## 目标

业务调用方只访问一个 EMIS 项目级接口。EMIS 后端负责获取和缓存第三方 access token、向第三方申请最小权限授信，再携带授信编号交换信息。第三方 token、client secret 和刷新令牌不会进入浏览器、业务请求、业务响应或日志。

生产入口：

```http
POST /api/v1/projects/{projectId}/third-party-exchanges
Authorization: Bearer <emis_access_token>
Idempotency-Key: <16-128 characters>
Content-Type: application/json
```

需要项目自定义权限 `{projectId}:THIRD_PARTY_EXCHANGE:EXECUTE`。接口不接受查询参数，响应使用 `Cache-Control: no-store`。

## 请求

```json
{
  "partnerCode": "regional-hie",
  "subject": {
    "type": "PATIENT",
    "id": "P-100"
  },
  "grant": {
    "scopes": ["patient.basic:read", "encounter:read"],
    "purpose": "诊疗协同",
    "expiresInSeconds": 300
  },
  "operation": "PATIENT_SUMMARY_QUERY",
  "payload": {
    "encounterId": "E-200"
  }
}
```

`projectId`、操作者用户 ID、账号和工号全部由服务端登录态生成，客户端不能覆盖。`partnerCode`、`operation` 和 `scopes` 必须同时命中项目配置的白名单。`payload` 必须是 JSON 对象，且任何层级都不能包含 `authorization`、`token`、`accessToken`、`refreshToken`、`clientSecret` 或 `password`。

## 响应

```json
{
  "code": 200,
  "message": "success",
  "requestId": "01K2...",
  "data": {
    "exchangeId": "EX-1",
    "authorizationId": "GRANT-1",
    "partnerCode": "regional-hie",
    "operation": "PATIENT_SUMMARY_QUERY",
    "status": "SUCCEEDED",
    "authorizedScopes": ["patient.basic:read", "encounter:read"],
    "authorizationExpiresAt": "2026-08-16T10:05:00Z",
    "completedAt": "2026-08-16T10:00:01Z",
    "data": {
      "patientId": "P-100"
    }
  }
}
```

响应只返回业务数据和第三方业务引用，不返回任何第三方凭据。适配器返回的数据如果包含凭据字段，HTTP 边界会拒绝该响应并返回 `502 EXTERNAL_SYSTEM_ERROR`。

## 服务端流程

```mermaid
sequenceDiagram
    participant Client as EMIS 业务调用方
    participant API as EMIS Exchange API
    participant Adapter as 第三方适配器
    participant Partner as 第三方系统
    Client->>API: Bearer + Idempotency-Key + 业务请求
    API->>API: 认证、项目权限、白名单和字段校验
    API->>Adapter: AuthorizeAndExchange(服务端身份上下文)
    Adapter->>Partner: 获取或复用短时 access token
    Partner-->>Adapter: access token（仅服务端内存）
    Adapter->>Partner: 申请 scopes + purpose 授信
    Partner-->>Adapter: authorizationId
    Adapter->>Partner: authorizationId + operation + payload
    Partner-->>Adapter: exchangeId + business data
    Adapter-->>API: 不含凭据的结构化结果
    API-->>Client: 业务结果
```

Go 适配器契约为 `integration.ThirdPartyExchangeClient`。适配器必须完成以下约束：

1. client credential 从密钥管理或环境变量读取，不从请求读取。
2. access token 只在服务端内存中缓存，并在第三方过期时间前提前失效。
3. `Idempotency-Key` 对同一项目、合作方和操作保持相同结果；授信和交换写操作不得盲目自动重试。
4. 第三方请求设置总超时、禁止跨主机重定向，并只连接配置的 HTTPS 主机。
5. 日志只记录 request ID、项目、操作者、合作方、operation、authorizationId、exchangeId、状态和耗时，不记录 token 或业务 payload。

## 错误契约

| HTTP | errorCode | 含义 |
| ---: | --- | --- |
| 400 | `VALIDATION_ERROR` | 参数、幂等键、scope 或 payload 不合法 |
| 401 | `AUTHENTICATION_REQUIRED` | EMIS 登录失效 |
| 403 | `PERMISSION_DENIED` | 无项目交换权限 |
| 413 | `PAYLOAD_TOO_LARGE` | 请求超过 256 KiB |
| 415 | `UNSUPPORTED_MEDIA_TYPE` | 不是 JSON 请求 |
| 502 | `EXTERNAL_SYSTEM_ERROR` | 第三方失败或返回不安全结果 |
| 503 | `EXTERNAL_SYSTEM_UNAVAILABLE` | 未配置经过验证的第三方适配器 |
| 504 | `EXTERNAL_SYSTEM_TIMEOUT` | 第三方超时 |

当前仓库已经提供受保护 HTTP 边界、禁用适配器和注入契约。具体第三方适配器在以下协议确认前保持禁用并返回 503：token URL 与认证方式、授信 URL 与字段签名、交换 URL 与 operation 映射、scope 白名单、幂等语义、超时和错误码映射。
