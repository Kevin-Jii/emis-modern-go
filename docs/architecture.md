<!--
文件名称：architecture.md
功能说明：说明渐进式多服务架构的运行拓扑、数据边界、依赖方向和拆分原则。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 项目架构

## 定位

`emis-Unified-go` 是 EMIS 统一身份平台和医疗业务服务 monorepo。管理端页面由 Templ 服务端渲染，独立业务前端通过 JSON API 接入，旧 EMIS/RuoYi 客户端通过平台的兼容路径继续使用。

项目已具备四个独立运行入口，但仍处于数据库和代码所有权的过渡期：平台、急诊和急救暂时复用部分代码与共享库，医美从第一天使用独立迁移目录和数据库。平台与业务的责任、数据归属和后续拆分路径见 [service-boundaries.md](service-boundaries.md) 和 [microservice-migration.md](microservice-migration.md)。

架构图源文件和渲染图片位于：

- [project-architecture.mmd](diagrams/project-architecture.mmd)
- [project-architecture.png](assets/project-architecture.png)

![EMIS 项目架构图](assets/project-architecture.png)

## 运行拓扑

```mermaid
flowchart LR
    Client[管理端和业务前端] --> Platform[平台 :8921]
    Platform -->|原急诊路径| Emergency[急诊 :8922]
    Platform -->|原急救路径| FirstAid[急救 :8923]
    Platform -->|医美路径| Aesthetic[医美 :8924]
    Emergency -->|POST /oauth2/introspect| Platform
    FirstAid -->|POST /oauth2/introspect| Platform
    Aesthetic -->|POST /oauth2/introspect| Platform
    Platform --> SharedDB[(过渡共享库)]
    Emergency --> SharedDB
    FirstAid --> SharedDB
    AestheticMigration[医美迁移作业] --> AestheticDB[(医美独立库)]
    Aesthetic -.后续业务访问.-> AestheticDB
```

平台保留原 URL 并反向代理业务请求，避免拆分时同步改造所有前端。业务服务不签发身份，通过 `Authorization: Bearer` 接收用户 Token，并携带 `X-EMIS-Service-Token` 请求平台 introspection。平台同时发布 `/.well-known/jwks.json`，为后续本地 JWT 校验和密钥轮换提供协议边界。

## 运行时分层

| 层 | 位置 | 职责 |
| --- | --- | --- |
| 启动层 | `cmd/platform`、`cmd/emergency`、`cmd/firstaid`、`cmd/aesthetic` | 加载服务配置、装配依赖、监听独立端口 |
| HTTP 入口 | `internal/httpapi/server.go` | 路由分发、CORS、异常恢复、JSON/页面/兼容接口响应 |
| 页面层 | `internal/httpapi/ui.go`、`frontend/views` | 登录、工作台、平台菜单、项目菜单和管理资源页面 |
| API 层 | `internal/httpapi/server.go`、`patients.go` | 认证、项目会话、菜单、管理资源和患者列表接口 |
| 授权层 | `internal/authz` | Casbin RBAC、项目权限位、自定义动作和行级数据范围 |
| 身份协议 | `internal/platformauth`、`internal/identity` | Ed25519 Token、JWKS、平台 introspection 与业务身份验证 |
| 服务宿主 | `internal/servicehost` | 平台、急诊和急救共享启动装配；按 profile 选择 Store 和身份验证器 |
| 数据层 | `internal/store` | 过渡共享库查询、事务和审计；平台独占迁移、Seed 与兼容初始化 |
| 发布资源 | `frontend/embed.go`、`docs/embed.go` | 将静态资源和 OpenAPI 文档随 Go 服务发布 |

## 接入方向

- 管理端浏览器访问 Templ 页面和 HTMX 局部更新接口。
- 独立 Vue 3 前端继续以平台为统一入口；平台按原路径代理到业务进程。
- 旧客户端访问 `/cdr/emis/*`、`/emis/*` 和 `/auth/*` 兼容入口。
- 工作台打开业务项目时，在新标签页携带 `access_token`、`project_id` 和 `systemid`。

## 数据边界

- `campuses` 表示院区，`projects` 表示业务项目，`campus_projects` 表示绑定关系。
- `project_id` 是项目菜单、项目角色、部门、按钮权限和患者行级范围的隔离边界。
- `platform_menus`、`permissions`、`role_permissions` 属于认证平台；`project_menus`、`role_menu_permissions` 属于业务项目，两套菜单和授权不能混用。
- `patients` 的 `department_id` 和 `owner_user_id` 只用于后端行级授权，不直接返回给前端。
- `migrations/001_init.sql` 是平台与过渡共享业务库的结构基线；只允许平台进程或独立迁移作业执行。
- 急诊和急救的独立进程暂时连接共享业务库，但 `OpenBusiness` 强制关闭自动迁移，且不执行平台 Seed 或兼容写入。
- `migrations/aesthetic/001_baseline.sql` 是医美独立数据库基线，使用独立 DSN、账号和 `goose_db_version` 台账。
- 服务之间不得新建跨库外键，也不得直接写入其他服务拥有的数据；跨边界引用使用稳定 ID，后续通过幂等 API 或事件完成同步。

## 扩展原则

新增业务模块时，先确定服务归属、数据库所有权、字段契约、业务权限码和数据范围，再接入 application service、repository、API 路由、OpenAPI 和对应前端。Handler 不应直接扩散 Store 调用；跨服务能力通过显式接口或事件契约交互。不要把业务菜单或授权判断写死在 Templ 或独立前端中。
