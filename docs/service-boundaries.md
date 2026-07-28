<!--
文件名称：service-boundaries.md
功能说明：记录服务相关的设计说明、使用约束与维护信息。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 服务边界

## 当前形态

当前项目采用模块化单体：一个 Go 进程、一个 HTTP 入口和一个数据库，但业务代码已经通过 application service 与 repository 接口分组。这样便于本地开发、事务处理和旧 EMIS 客户端兼容，不等于把所有代码视为一个业务模块。

```mermaid
flowchart LR
    FE[独立业务前端] --> AUTH[认证平台边界]
    FE --> API[EMIS 业务 API 边界]
    AUTH --> STORE[(共享 Store / MySQL)]
    API --> STORE
    AUTH -. Token、项目、菜单、权限 .-> API
```

## 责任归属

| 边界 | 当前代码 | 负责内容 | 不负责内容 |
| --- | --- | --- | --- |
| 认证平台 | `internal/authz`、`internal/httpapi/server.go` 的认证/项目/菜单逻辑 | 登录、Token、用户、角色、项目、菜单、权限、SSO | 挂号记录、患者业务明细、预检业务流程 |
| EMIS 业务 | `internal/registration`、`internal/triage`、`internal/equipment` | 挂号、犬伤、流调、预检、群伤、设备台账 | 签发身份、维护平台角色 |
| 持久化边界 | `internal/store` | MySQL 查询、事务、审计和迁移 | 解释 HTTP 请求、决定前端路由 |
| 外部系统边界 | `internal/integration` | MPI、HIS、LIS、PACS、CA、打印接口 | 生成医疗假数据 |

## 数据归属

平台表包括 `users`、`roles`、`projects`、`project_menus`、`role_menu_permissions` 和 Token/审计相关表。业务表包括 `patients`、登记主表与明细、`triage_timeout_rules`、群伤事件、协调记录和设备台账。

同一个数据库阶段仍允许共享连接，但每个新表必须声明归属模块，并使用 `project_id` 做业务隔离。业务模块不能通过前端菜单代替后端授权；每个业务 API 都必须重新校验 Token、项目、权限位和行级数据范围。

## 后续拆分顺序

### 阶段一：模块化单体（当前）

- 保持 `cmd/server` 一个部署单元。
- 新业务通过 `internal/<domain>` application service 暴露用例。
- HTTP handler 只做协议解析、认证和响应映射。
- repository 接口隔离 MySQL，便于测试和未来迁移。
- 迁移文件和启动兼容检查必须标明平台表或业务表。

### 阶段二：两个可独立部署的服务

```text
emis-auth
  登录、Token、用户、角色、项目、平台菜单、项目菜单

emis-emergency
  患者、挂号、预检、群伤、设备和医院外部系统适配
```

业务服务接收 `Authorization: Bearer <token>`，通过 JWT 公钥校验或认证平台 introspection 获取身份，再在本服务内执行项目权限和行级数据范围校验。前端不应直接访问业务数据库，也不应把权限判断交给浏览器。

### 阶段三：按压力和团队再拆分

只有当挂号、预检或设备等模块需要独立发布、独立扩容或独立故障隔离时，才继续拆成更多服务。拆分前需要准备网关、服务间认证、日志追踪、监控、超时重试、数据库所有权和跨服务一致性方案。

## 拆分验收条件

- 认证服务可以独立启动和发布。
- 业务服务不再直接依赖认证平台的业务表，只依赖 Token/身份协议。
- 每个服务拥有自己的迁移目录和数据库所有权。
- 前端只依赖稳定的认证 API、项目会话 API 和业务 REST API。
- 旧 `/auth/*`、`/emis/*` 兼容入口有明确的过渡期限，不与新服务永久共享内部实现。
