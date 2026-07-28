<!--
文件名称：architecture.md
功能说明：说明模块化单体的运行分层、数据边界、依赖方向和后续拆分原则。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 项目架构

## 定位

`emis-Unified-go` 是 EMIS 的统一身份认证、项目接入和权限治理后端。它以 Go 单体服务为运行边界，管理端页面由 Templ 服务端渲染，独立业务前端通过 JSON API 接入，旧 EMIS/RuoYi 客户端通过兼容接口继续使用。

当前单体是模块化单体，不是把认证和急诊业务视为同一个领域。平台与业务的责任、数据归属和后续拆分路径见 [service-boundaries.md](service-boundaries.md)。

架构图源文件和渲染图片位于：

- [project-architecture.mmd](diagrams/project-architecture.mmd)
- [project-architecture.png](assets/project-architecture.png)

![EMIS 项目架构图](assets/project-architecture.png)

## 运行时分层

| 层 | 位置 | 职责 |
| --- | --- | --- |
| 启动层 | `cmd/server/main.go` | 加载配置、打开 Store、创建 HTTP Server、监听端口 |
| HTTP 入口 | `internal/httpapi/server.go` | 路由分发、CORS、异常恢复、JSON/页面/兼容接口响应 |
| 页面层 | `internal/httpapi/ui.go`、`frontend/views` | 登录、工作台、平台菜单、项目菜单和管理资源页面 |
| API 层 | `internal/httpapi/server.go`、`patients.go` | 认证、项目会话、菜单、管理资源和患者列表接口 |
| 授权层 | `internal/authz` | Casbin RBAC、项目权限位、自定义动作和行级数据范围 |
| 数据层 | `internal/store` | MySQL 查询、事务、审计日志、迁移和用户权限装载 |
| 发布资源 | `frontend/embed.go`、`docs/embed.go` | 将静态资源和 OpenAPI 文档随 Go 服务发布 |

## 接入方向

- 管理端浏览器访问 Templ 页面和 HTMX 局部更新接口。
- 独立 Vue 3 前端使用 `/api` 代理访问认证、项目会话和业务接口。
- 旧客户端访问 `/cdr/emis/*`、`/emis/*` 和 `/auth/*` 兼容入口。
- 工作台打开业务项目时，在新标签页携带 `access_token`、`project_id` 和 `systemid`。

## 数据边界

- `campuses` 表示院区，`projects` 表示业务项目，`campus_projects` 表示绑定关系。
- `project_id` 是项目菜单、项目角色、部门、按钮权限和患者行级范围的隔离边界。
- `platform_menus`、`permissions`、`role_permissions` 属于认证平台；`project_menus`、`role_menu_permissions` 属于业务项目，两套菜单和授权不能混用。
- `patients` 的 `department_id` 和 `owner_user_id` 只用于后端行级授权，不直接返回给前端。
- `migrations/001_init.sql` 是新库结构基线；Goose 统一维护 `goose_db_version`，并兼容接管旧 `schema_migrations` 台账。`auto_migrate` 与独立迁移命令复用同一执行器。

## 扩展原则

新增业务模块时，先确定项目归属、字段契约、查询接口、业务权限码和数据范围，再接入 `internal/store`、API 路由、OpenAPI 和对应前端。不要把业务菜单写死在 Templ 或独立前端中。
