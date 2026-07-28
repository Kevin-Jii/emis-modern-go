<!--
文件名称：README.md
功能说明：说明项目定位、架构、权限模型、快速启动方式和主要开发入口。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# EMIS 主身份认证平台后端

EMIS 统一身份认证、项目接入和权限治理单体服务。项目使用 Go + MySQL，管理端由 Templ 服务端渲染，独立业务前端通过 JSON API 接入，旧 EMIS/RuoYi 客户端通过兼容接口继续使用。

## 项目架构

![EMIS 项目架构图](docs/assets/project-architecture.png)

架构图源文件：[docs/diagrams/project-architecture.mmd](docs/diagrams/project-architecture.mmd)。分层职责和数据边界见 [docs/architecture.md](docs/architecture.md)。

## 权限流程

![EMIS 权限流程图](docs/assets/permission-flow.png)

权限图源文件：[docs/diagrams/permission-flow.mmd](docs/diagrams/permission-flow.mmd)。权限域、项目隔离、权限位、行级数据范围和委托规则见 [docs/permissions.md](docs/permissions.md)。

## 快速启动

需要 Go 1.26+；使用仓库内 MySQL 容器时还需要 Docker 和 Docker Compose。

~~~bash
docker compose up -d mysql
go mod download
make migrate-up
go run ./cmd/server
~~~

默认服务地址：http://127.0.0.1:8921

健康检查：

~~~bash
curl http://127.0.0.1:8921/healthz
~~~

开发热更新：

~~~bash
./scripts/dev.sh
~~~

数据库迁移由 Goose `v3.27.3` 集中管理。常用命令：

~~~bash
make migrate-status
make migrate-validate
make migrate-up
make migrate-create name=add_example
~~~

`auto_migrate: true` 时服务启动也会调用同一套 Goose 管理器；部署环境建议先独立执行 `make migrate-up`。旧库会自动校验并接管原 `schema_migrations` 台账，历史 SQL 文件不需要修改。

端口被旧进程占用时先停止旧进程；运维明确需要时再使用 EMIS_AUTH_PORT 覆盖端口。

## 常用地址

- 登录页：http://127.0.0.1:8921/login
- Swagger UI：http://127.0.0.1:8921/swagger/
- OpenAPI：http://127.0.0.1:8921/docs/openapi.yaml
- 健康检查：GET /healthz

身份门户中的业务项目包含急诊综合系统、急救中心和动态表单平台。急诊与急救通过项目级 `/dynamic-forms` 和 `/dynamic-form-records` 接口复用动态表单能力。

初始化开发账号为 admin，密码读取本地配置的 auth.dev_password。生产环境不得继续使用开发密码。

## 文档

- [项目架构](docs/architecture.md)：运行时分层、接入方向、数据边界和扩展原则。
- [服务边界](docs/service-boundaries.md)：当前模块化单体、平台/业务职责和后续服务拆分顺序。
- [权限模型](docs/permissions.md)：权限域、菜单按钮、业务权限位、行级数据范围和委托授权。
- [API 与前端接入](docs/api.md)：认证、SSO 项目入口、项目会话、管理资源和兼容接口。
- [开发与部署](docs/development.md)：配置、热更新、工具链、目录和提交前验证。
- [患者列表契约](docs/patient-list.md)：患者查询字段、权限边界和旧接口兼容。
- [项目业务字典契约](docs/project-dictionaries.md)：系统/院区字典隔离、批量查询、权限和 Vue 兼容结构。
- [项目人员目录契约](docs/project-users.md)：项目成员检索、真实角色、时间策略和免密登录边界。
- [分诊超时规则契约](docs/triage-timeout-rules.md)：共享规则、权限位、版本冲突、事务审计和 Vue Adapter。
- [群伤事件契约](docs/mass-casualty-events.md)：事件、协调和人员资源，行级范围、乐观锁、统计及 MPI/HIS 急诊建档边界。
- [急诊协同模块](docs/emergency-coordination.md)：患者流转、候诊分诊、绿色通道、危急值、抢救和转归六类优先模块。
- [急救中心前端接口](docs/api.md#急救中心管理系统)：first-aid-web 启动、动态表单定义与记录 REST。
- [设备台账与租借维修契约](docs/equipment-management.md)：权限隔离、双 version 状态变更、事务审计和 MPI 查询边界。
- [医生工作站契约](docs/doctor-workstation.md)：共享医嘱/费用、三组权限、状态机、乐观锁和事务审计。
- [会诊登记契约边界](docs/consultation-registration.md)：旧版会诊审签接口、项目 REST 边界和当前 `501 NOT_IMPLEMENTED` 阻塞。
- [后端迁移状态](docs/backend-migration-status.md)：旧 Vue API 分析、模块迁移进度、外部依赖和剩余项。
- [挂号表单 REST 契约](docs/api.md#挂号表单资源)：5 个登记菜单的资源路径、字段、权限位与子资源。
- [OpenAPI 规范](docs/openapi.yaml)：机器可读的 API 定义。

嵌入页面打印模块（`not_menu_iframe_print`）的旧版契约只有父页面注入 DOM 后的浏览器打印，没有可验证的服务端打印数据接口。对应 capability REST 接口在权限通过后固定返回 `501 MODULE_UNAVAILABLE`，前端继续接收同源父窗口的 HTML；不会生成或返回业务打印数据。

## 关键目录

~~~text
cmd/server/       服务启动入口
internal/authz/   Casbin 与业务权限判断
internal/dictionary/ 项目业务字典 service 与 repository 契约
internal/equipment/ 设备台账、租借、维修和 MPI 查询 application service
internal/nurseworkstation/ 医生与护士共享的医嘱、费用及工作站记录 service
internal/registration/ 挂号、注射和流调 application service 契约
internal/triage/ 预检分诊规则、群伤事件/协调/人员及外部建档 application service
internal/userdirectory/ 项目人员目录 service 与 repository 契约
internal/httpapi/ HTTP、页面和兼容接口
internal/integration/ MPI、HIS、LIS、PACS、CA 和打印类型契约
internal/store/   MySQL 存储和审计
internal/migration/ Goose 迁移、旧台账接管和并发锁
frontend/views/   Templ 页面
frontend/static/  Go embed 静态资源
docs/             架构、权限、API 和开发文档
migrations/       数据库初始化与兼容迁移
cmd/migrate/      集中迁移命令入口
~~~

## 提交前验证

~~~bash
golangci-lint run
go test ./...
go vet ./...
go mod verify
~~~

旧 Vue 业务接口迁移还需在 `/Volumes/Application projects/project/emis-Unified` 执行 `node --test tools/*.test.mjs` 与 `npm run build`；导航 SQL 只生成供人工审核，不由验证命令执行。
