<!--
文件名称：architecture.md
功能说明：说明渐进式多服务架构的运行拓扑、数据边界、依赖方向和拆分原则。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 项目架构

## 定位

`emis-Unified-go` 是 EMIS 统一身份平台和医疗业务服务 monorepo。管理端页面由 Templ 服务端渲染，独立业务前端通过 JSON API 接入，旧 EMIS/RuoYi 客户端通过平台的兼容路径继续使用。身份平台的原生桌面客户端在独立仓库 [emis-desktop](https://github.com/Kevin-Jii/emis-desktop)，与 Templ 管理端并行。

项目已具备四个独立运行入口和四套独立数据库。平台、急诊和急救仍过渡复用部分共享代码（尤其是 `internal/store`）；医美从第一天使用独立迁移目录和数据库，并已拥有自己的 application service、repository 和 HTTP 边界。平台与业务的责任、数据归属和后续拆分路径见 [service-boundaries.md](service-boundaries.md) 和 [microservice-migration.md](microservice-migration.md)。

架构图源文件和渲染图片位于：

- [project-architecture.mmd](diagrams/project-architecture.mmd)
- [project-architecture.png](assets/project-architecture.png)

![EMIS 项目架构图](assets/project-architecture.png)

## 运行拓扑

```mermaid
flowchart LR
    Client[管理端和业务前端] --> Platform[平台 :8921]
    Desktop[原生桌面客户端] -->|JSON API 与 SSE| Platform
    Platform -->|原急诊路径| Emergency[急诊 :8922]
    Platform -->|原急救路径| FirstAid[急救 :8923]
    Platform -->|医美路径| Aesthetic[医美 :8924]
    Emergency -->|POST /oauth2/introspect| Platform
    FirstAid -->|POST /oauth2/introspect| Platform
    Aesthetic -->|POST /oauth2/introspect| Platform
    Aesthetic -->|项目文件元数据| Platform
    Platform --> PlatformDB[(平台库 emis_auth)]
    Platform --> Files[(项目文件存储)]
    EmergencyMigration[急诊迁移作业] --> EmergencyDB[(急诊库 emis_emergency)]
    Emergency --> EmergencyDB
    FirstAidMigration[急救迁移作业] --> FirstAidDB[(急救库 emis_firstaid)]
    FirstAid --> FirstAidDB
    AestheticMigration[医美迁移作业] --> AestheticDB[(医美库 emis_aesthetic)]
    Aesthetic --> AestheticDB
```

平台保留原 URL 并反向代理业务请求，避免拆分时同步改造所有前端。路径归属由 `internal/httpapi/profile.go` 的 `serviceForPath` 判定：平台进程把急诊、急救和医美路径转发给对应服务，业务进程对不属于自己的路径返回 `404 SERVICE_ROUTE_NOT_FOUND`。业务服务不签发身份，通过 `Authorization: Bearer` 接收用户 Token，并携带 `X-EMIS-Service-Token` 请求平台 introspection。平台同时发布 `/.well-known/jwks.json`，为后续本地 JWT 校验和密钥轮换提供协议边界。

## 运行时分层

| 层 | 位置 | 职责 |
| --- | --- | --- |
| 启动层 | `cmd/platform`、`cmd/emergency`、`cmd/firstaid`、`cmd/aesthetic` | 加载服务配置、装配依赖、监听独立端口 |
| 桌面客户端 | 独立仓库 `emis-desktop` | MyGo 原生登录、工作台、通知和平台管理页面；只调用平台 HTTP API |
| HTTP 入口 | `internal/httpapi/server.go` | 路由分发、CORS、异常恢复、JSON/页面/兼容接口响应 |
| 服务边界 | `internal/httpapi/profile.go` | 按路径判定服务归属，平台反向代理，业务进程拒绝越界路径 |
| 页面层 | `internal/httpapi/ui.go`、`frontend/views` | 登录、工作台、平台菜单、项目菜单和管理资源页面 |
| API 层 | `internal/httpapi/server.go`、`patients.go` | 认证、项目会话、菜单、管理资源和患者列表接口 |
| 授权层 | `internal/authz` | Casbin RBAC、项目权限位、自定义动作和行级数据范围 |
| 身份协议 | `internal/platformauth`、`internal/identity` | Ed25519 Token、JWKS、平台 introspection 与业务身份验证 |
| 服务宿主 | `internal/servicehost` | 平台、急诊和急救共享启动装配；按 profile 选择 Store 和身份验证器 |
| 文件服务 | `internal/platformfiles`、`internal/httpapi/platform_files.go` | 项目级上传意图、内容上传、SHA-256 校验、下载和隔离 |
| 医美服务 | `internal/aestheticapi`、`internal/aesthetic`、`internal/aestheticstore` | 医美 HTTP 边界、application service 和独立库 repository；不经过 `servicehost` 与共享 Store |
| 数据层 | `internal/store`、`internal/aestheticstore` | 各进程打开自己的 DSN；平台独占平台库迁移、Seed 与兼容初始化；急诊/急救/医美使用独立迁移目录 |
| 发布资源 | `frontend/embed.go`、`docs/embed.go` | 将静态资源和 OpenAPI 文档随 Go 服务发布 |

## 接入方向

- 管理端浏览器访问 Templ 页面和 HTMX 局部更新接口。
- 独立 Vue 3 前端继续以平台为统一入口；平台按原路径代理到业务进程。
- 旧客户端访问 `/cdr/emis/*`、`/emis/*` 和 `/auth/*` 兼容入口。
- 工作台打开业务项目时，在新标签页携带 `access_token`、`project_id` 和 `systemid`。
- 桌面客户端使用与 Web 相同的认证、项目、平台菜单、管理资源和通知接口。平台管理页面在客户端内原生渲染，只有业务项目入口会通过系统浏览器打开，并沿用上一条的 URL 参数约定。

## 数据边界

- `campuses` 表示院区，`projects` 表示业务项目，`campus_projects` 表示绑定关系。
- `project_id` 是项目菜单、项目角色、部门、按钮权限和患者行级范围的隔离边界。
- `platform_menus`、`permissions`、`role_permissions` 属于认证平台；`project_menus`、`role_menu_permissions` 属于业务项目，两套菜单和授权不能混用。
- `patients` 的 `department_id` 和 `owner_user_id` 只用于后端行级授权，不直接返回给前端。
- `migrations/001_init.sql` 是平台库（默认名 `emis_auth`）的结构基线；只允许平台进程或平台迁移作业执行。历史根目录迁移不再向急诊/急救独立库施加变更。
- 急诊和急救进程连接各自的独立库，`OpenBusiness` 强制关闭自动迁移，且不执行平台 Seed 或兼容写入。
- `migrations/aesthetic`、`migrations/emergency`、`migrations/firstaid` 分别是医美、急诊、急救独立数据库的迁移目录，均从 `001_baseline.sql` 起步，使用独立 DSN、账号和 `goose_db_version` 台账。业务应用进程不执行这组迁移。
- 项目文件的元数据保存在平台的 `files` 表，内容保存在 `files.storage_dir` 指定的目录。业务服务只保存平台 `fileId`、SHA-256 和业务关联，不写平台文件表。
- 服务之间不得新建跨库外键，也不得直接写入其他服务拥有的数据；跨边界引用使用稳定 ID，后续通过幂等 API 或事件完成同步。

## 扩展原则

新增业务模块时，先确定服务归属、数据库所有权、字段契约、业务权限码和数据范围，再接入 application service、repository、API 路由、OpenAPI 和对应前端。Handler 不应直接扩散 Store 调用；跨服务能力通过显式接口或事件契约交互。不要把业务菜单或授权判断写死在 Templ 或独立前端中。
