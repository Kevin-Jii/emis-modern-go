# 服务边界

## 当前形态

仓库采用 monorepo 和渐进拆分策略。平台、急诊、急救、医美已经拥有独立进程、端口和独立数据库，但不把“可独立启动、已分库”等同于“微服务迁移已经完成”：急诊与急救仍过渡共享部分 Store 实现；医美已在独立数据库上提供首期门诊 API，存量数据迁移和上线切换的门槛见 [医美切换 Runbook](aesthetic/cutover-runbook.md)。

| 服务 | 入口与端口 | 拥有的能力 | 数据现状 |
| --- | --- | --- | --- |
| `emis-platform` | `cmd/platform`，8921 | 登录、Token、用户、组织、项目、角色、权限、菜单、SSO、JWKS、introspection、项目文件服务、业务代理 | 只连接平台库 `emis_auth`；负责平台迁移和平台 Seed |
| `emis-emergency` | `cmd/emergency`，8922 | 到院登记、预检分诊、医生/护士工作站、留观、群伤、设备和急诊协同 | 独立库 `emis_emergency` 与 `migrations/emergency`；不运行平台迁移或 Seed |
| `emis-firstaid` | `cmd/firstaid`，8923 | 院前患者、任务、转运和到院交接相关 API | 独立库 `emis_firstaid` 与 `migrations/firstaid`；不运行平台迁移或 Seed |
| `emis-aesthetic` | `cmd/aesthetic`，8924 | 门店与组织、客户、预约、咨询方案、订单收款与退款、治疗与知情同意、随访、日结、经营报表和 Excel 导入 | 独立 `emis_aesthetic` 数据库和 `migrations/aesthetic` 迁移 |

`cmd/server` 是旧统一进程兼容入口。新能力必须归入明确服务，不再以扩充统一进程为默认方案。

独立仓库 [emis-desktop](https://github.com/Kevin-Jii/emis-desktop) 的原生桌面客户端不是服务，而是平台的另一个前端：它只调用平台 HTTP API，不连接数据库，不导入 `internal/store`，也不复制权限算法。菜单可见性以 `GET /api/v1/portal/menus` 为准，增删改能力以 `GET /api/v1/admin/resources` 和接口鉴权为准。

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

四个服务各自拥有独立数据库。平台身份表只能由平台写入；急诊和急救业务表分别位于 `emis_emergency` 和 `emis_firstaid`；业务服务禁止执行平台迁移、默认管理员 Seed、权限投影或兼容结构修复，也禁止直接查询平台表或其他服务的表。详细表清单见 [microservice-migration.md](microservice-migration.md) 和 `internal/migration/ownership.go`。

医美从第一天执行以下约束：

- 使用独立数据库、独立账号、独立 DSN 和 `migrations/aesthetic`。
- 不引用共享库外键，不直接查询平台用户表。
- `user_id`、`project_id` 和后续 `mpi_patient_id` 只作为外部稳定标识。
- 身份和项目访问通过 introspection，跨业务交互通过幂等 API 或事件契约。
- 附件和导入文件走平台项目文件服务，医美库只保存平台 `fileId`、SHA-256、用途和业务关联。

急诊和急救已经按相同规则拆库。报表系统应消费 Outbox、CDC 或 ETL 形成只读分析库，不直接跨业务库联表；若承担收费、退款、结算或会计分录，则另建财务交易服务。

## 代码依赖规则

- HTTP Handler 负责协议解析、认证、参数校验和响应映射，业务规则进入 `internal/<domain>` application service。
- application service 依赖本领域 repository 接口，不以 `*store.Store` 作为跨领域公共 API。
- `internal/identity` 是业务服务消费平台身份的协议边界；业务包不得反向依赖平台 HTTP 实现。
- 平台可以代理业务 HTTP，但不得导入业务 application service 来绕过网络边界。
- 新表、迁移和后台任务必须标明所属服务；禁止从一个服务迁移目录修改其他服务数据库。
- 桌面客户端缺少 JSON 契约时先补平台 API，不解析 HTML，也不依赖 Templ 页面的重定向行为。

架构边界测试位于 `internal/architecture`，用于阻止入口、身份和 Store 初始化规则回退。它不能代替业务测试和部署验收。

## 下一步验收条件

- 共享 Store 中剩余的跨领域查询继续迁入各自 repository，实现层不再被所有 Handler 直接调用。急诊侧对项目字典、部门目录、人员候选和危急值通知改为平台 API 或事件，而不是降级或空结果。
- 患者到院交接具有幂等键、状态机、重试和审计，不使用跨服务数据库事务。
- Token 缓存、超时、重试、日志关联、监控和密钥轮换具备生产方案。
- 旧 `cmd/server` 和兼容代理有明确下线指标，不永久维护两套内部调用路径。

详细执行状态见 [microservice-migration.md](microservice-migration.md)。
