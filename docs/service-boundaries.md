# 服务边界

## 当前形态

仓库采用 monorepo 和渐进拆分策略。平台、急诊、急救、医美已经拥有独立进程和端口，但不把“可独立启动”等同于“迁移已经完成”：急诊与急救仍过渡共享原业务库及部分 Store 实现，医美只完成了独立服务和数据库骨架。

| 服务 | 入口与端口 | 拥有的能力 | 数据现状 |
| --- | --- | --- | --- |
| `emis-platform` | `cmd/platform`，8921 | 登录、Token、用户、组织、项目、角色、权限、菜单、SSO、JWKS、introspection、业务代理 | 读取平台表；过渡期负责共享库迁移和平台 Seed |
| `emis-emergency` | `cmd/emergency`，8922 | 到院登记、预检分诊、医生/护士工作站、留观、群伤、设备和急诊协同 | 暂时连接共享业务库，不运行迁移或 Seed |
| `emis-firstaid` | `cmd/firstaid`，8923 | 院前患者、任务、转运和到院交接相关 API | 暂时连接共享业务库，不运行迁移或 Seed |
| `emis-aesthetic` | `cmd/aesthetic`，8924 | 医美 API 骨架；后续承载客户、预约、疗程和随访 | 独立 `emis_aesthetic` 数据库和 `migrations/aesthetic` 基线 |

`cmd/server` 是旧统一进程兼容入口。新能力必须归入明确服务，不再以扩充统一进程为默认方案。

## 请求与身份边界

```mermaid
flowchart LR
    Client[前端或旧客户端] --> Platform[平台统一入口]
    Platform --> Emergency[急诊]
    Platform --> FirstAid[急救]
    Platform --> Aesthetic[医美]
    Emergency -->|Token + 服务凭据| Introspection[平台 /oauth2/introspect]
    FirstAid -->|Token + 服务凭据| Introspection
    Aesthetic -->|Token + 服务凭据| Introspection
    Platform --> JWKS[/.well-known/jwks.json]
```

- 平台依据原 API 路径代理到业务服务，代理期间保留方法、路径、请求头和请求体。
- 业务服务接收 `Authorization: Bearer <token>`，通过平台 `POST /oauth2/introspect` 装载用户、项目权限和数据范围。
- introspection 调用使用 `X-EMIS-Service-Token`。未配置服务凭据时只允许回环地址调用，这仅适用于单进程本地调试；容器和生产环境必须配置凭据。
- 平台 Token 使用 Ed25519/EdDSA 签名，并发布 JWKS。当前业务服务以 introspection 为准，后续可在不改变 Token 协议的前提下增加本地验签和缓存。
- 生产必须提供稳定的 `EMIS_AUTH_SIGNING_PRIVATE_KEY`。空值会生成临时密钥，平台重启后旧 Token 失效，因此禁止用于生产。

## 数据所有权

过渡共享库包含平台表和已有急诊、急救业务表。共享物理数据库不表示共享所有权：平台身份表只能由平台写入；业务表按急诊和急救模块确定负责人；业务服务禁止执行平台迁移、默认管理员 Seed、权限投影或兼容结构修复。

医美从第一天执行以下约束：

- 使用独立数据库、独立账号、独立 DSN 和 `migrations/aesthetic`。
- 不引用共享库外键，不直接查询平台用户表。
- `user_id`、`project_id` 和后续 `mpi_patient_id` 只作为外部稳定标识。
- 身份和项目访问通过 introspection，跨业务交互通过幂等 API 或事件契约。

急诊、急救后续拆库也执行相同规则。报表系统应消费 Outbox、CDC 或 ETL 形成只读分析库，不直接跨业务库联表；若承担收费、退款、结算或会计分录，则另建财务交易服务。

## 代码依赖规则

- HTTP Handler 负责协议解析、认证、参数校验和响应映射，业务规则进入 `internal/<domain>` application service。
- application service 依赖本领域 repository 接口，不以 `*store.Store` 作为跨领域公共 API。
- `internal/identity` 是业务服务消费平台身份的协议边界；业务包不得反向依赖平台 HTTP 实现。
- 平台可以代理业务 HTTP，但不得导入业务 application service 来绕过网络边界。
- 新表、迁移和后台任务必须标明所属服务；禁止从一个服务迁移目录修改其他服务数据库。

架构边界测试位于 `internal/architecture`，用于阻止入口、身份和 Store 初始化规则回退。它不能代替业务测试和部署验收。

## 下一步验收条件

- 急诊和急救分别拥有独立迁移目录、数据库账号和数据所有权清单。
- 共享 Store 中的平台与业务查询迁入各自 repository，实现层不再被所有 Handler 直接调用。
- 患者到院交接具有幂等键、状态机、重试和审计，不使用跨服务数据库事务。
- Token 缓存、超时、重试、日志关联、监控和密钥轮换具备生产方案。
- 旧 `cmd/server` 和兼容代理有明确下线指标，不永久维护两套内部调用路径。

详细执行状态见 [microservice-migration.md](microservice-migration.md)。
