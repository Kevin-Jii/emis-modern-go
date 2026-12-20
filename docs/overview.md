<!--
文件名称：README.md
功能说明：说明项目定位、架构、权限模型、快速启动方式和主要开发入口。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# EMIS 医疗业务平台与服务

EMIS 正在从模块化单体渐进迁移为粗粒度服务。当前仓库是 monorepo，包含统一身份平台、急诊、院前急救和医美四个独立进程；管理端由 Templ 服务端渲染，业务前端通过 JSON API 接入，旧 EMIS/RuoYi 客户端继续使用原路径。原生桌面客户端已迁至独立仓库 [emis-desktop](https://github.com/Kevin-Jii/emis-desktop)。

| 进程 | 入口 | 默认端口 | 当前职责 |
| --- | --- | ---: | --- |
| 平台 | `cmd/platform` | 8921 | 登录、用户、组织、项目、角色、权限、菜单、Token、JWKS、introspection、项目文件服务和业务反向代理 |
| 急诊 | `cmd/emergency` | 8922 | 院内急诊 API，独立数据库 `emis_emergency` |
| 急救 | `cmd/firstaid` | 8923 | 院前急救 API，独立数据库 `emis_firstaid` |
| 医美 | `cmd/aesthetic` | 8924 | 医美门诊 API（客户、预约、咨询方案、订单收款、治疗、随访、日结和 Excel 导入），独立数据库 `emis_aesthetic` |

`cmd/server` 暂时保留为统一进程兼容入口，不作为新的生产拆分目标。拆分状态和未完成项见 [微服务迁移说明](microservice-migration.md)。

身份平台的原生桌面客户端在独立仓库 [emis-desktop](https://github.com/Kevin-Jii/emis-desktop)（本地路径 `/Volumes/Application projects/project/emis-desktop`），使用 MyGo 原生 UI，不含 WebView。它只通过平台 HTTP API 工作，不连接数据库，也不导入服务端 `internal` 包。登录、工作台、通知和部分平台管理页面已可用，其余管理页面仍在迁移，Templ 管理端继续并行保留。构建、测试和当前进度见该仓库 README，以及本仓库 [开发与部署](development.md#桌面客户端)。

## 项目架构

![EMIS 项目架构图](assets/project-architecture.png)

架构图源文件：[diagrams/project-architecture.mmd](diagrams/project-architecture.mmd)。分层职责和数据边界见 [docs/architecture.md](architecture.md)。

## 权限流程

![EMIS 权限流程图](assets/permission-flow.png)

权限图源文件：[diagrams/permission-flow.mmd](diagrams/permission-flow.mmd)。权限域、项目隔离、权限位、行级数据范围和委托规则见 [docs/permissions.md](permissions.md)。

## 快速启动

需要 Go 1.26+、Docker 和 Docker Compose。先从示例创建本地环境文件并替换所有 `change-me` 值：

~~~bash
cp .env.example .env
make services-up
~~~

首次启动会初始化四套开发库：平台库 `emis_auth` 由平台进程（或平台迁移）执行根目录 `migrations/`；急诊、急救、医美分别由独立迁移作业执行 `migrations/emergency`、`migrations/firstaid`、`migrations/aesthetic`。检查四个服务：

~~~bash
curl http://127.0.0.1:8921/healthz
curl http://127.0.0.1:8922/healthz
curl http://127.0.0.1:8923/healthz
curl http://127.0.0.1:8924/healthz
~~~

浏览器和旧客户端仍以平台 `http://127.0.0.1:8921` 为统一入口。平台根据原 API 路径代理到对应业务进程，因此前端不需要立即改写已有 URL。查看日志和停止环境：

~~~bash
make services-logs
make services-down
~~~

只需要数据库时，平台库可执行 `docker compose up -d mysql`；四套库一起启动可执行 `docker compose --profile databases up -d`。不使用容器运行 Go 进程时，可执行 `make run-all` 或 `./scripts/start-services.sh` 一键启动四个服务，按 Ctrl+C 或 `make stop-all` 停止；也可以继续分别执行 `make run-platform`、`make run-emergency`、`make run-firstaid` 和 `make run-aesthetic`。启动前请先配置各服务的 DSN、introspection 地址和服务凭据。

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

`auto_migrate: true` 时，四个进程启动都会自动创建缺失的数据库，并执行各自的迁移目录。业务进程使用 `OpenBusiness`，不会执行平台迁移、Seed 或兼容写入。急诊、急救、医美分别使用 `migrations/emergency`、`migrations/firstaid`、`migrations/aesthetic`。若需要保留旧共享库中的业务数据，仍可用 `go run ./cmd/split-shared-db` 复制到新库，源库不会被删除。

生产环境必须显式配置 `EMIS_AUTH_SIGNING_PRIVATE_KEY`（Base64 编码的 32 字节 Ed25519 seed 或 64 字节私钥）和随机的 `EMIS_AUTH_INTROSPECTION_SERVICE_TOKEN`。未配置私钥时平台生成的临时密钥只适用于本地开发，重启后旧 Token 会失效。

## 常用地址

- 登录页：http://127.0.0.1:8921/login
- Swagger UI：http://127.0.0.1:8921/swagger/
- OpenAPI：http://127.0.0.1:8921/docs/openapi.yaml
- JWKS：http://127.0.0.1:8921/.well-known/jwks.json
- Token introspection：POST http://127.0.0.1:8921/oauth2/introspect
- 四个进程的健康检查：`GET /healthz`

身份门户中的业务项目包含急诊综合系统、急救中心和动态表单平台；医美门诊作为业务应用注册到每个启用的项目。急诊与急救通过项目级 `/dynamic-forms` 和 `/dynamic-form-records` 接口复用动态表单能力。

初始化开发账号为 admin，密码读取本地配置的 auth.dev_password。生产环境不得继续使用开发密码。

## 文档

- [项目架构](architecture.md)：运行时分层、接入方向、数据边界和扩展原则。
- [服务边界](service-boundaries.md)：当前多进程与独立数据库边界、身份协议和后续拆分条件。
- [微服务迁移说明](microservice-migration.md)：五阶段执行状态、四库拆分、表所有权和存量数据搬迁。
- [权限模型](permissions.md)：权限域、菜单按钮、业务权限位、行级数据范围和委托授权。
- [API 与前端接入](api.md)：认证、SSO 项目入口、项目会话、管理资源和兼容接口。
- [第三方授信与信息交换](third-party-exchange.md)：服务端 token、最小权限授信、幂等交换和安全边界。
- [开发与部署](development.md)：配置、热更新、工具链、独立桌面客户端入口、目录和提交前验证。
- [医美门诊交付契约](aesthetic/README.md)：字段字典、状态机、权限矩阵、财务口径、Excel 导入和切换 Runbook。
- [桌面客户端视觉契约](https://github.com/Kevin-Jii/emis-desktop/blob/main/docs/visual-contract.md)：原生登录与工作台的布局、尺寸、颜色和截图验收基线，源文件在独立仓库 `emis-desktop` 的 `docs/visual-contract.md`。
- [消息中心](notification-center.md)：REST 通知列表与已读状态、SSE 更新信号和 60 秒轮询降级。
- [模拟登录入口](imitate-login.md)与[第三方登录入口](third-login-for-szyyy.md)：旧版入口的 REST 保护边界，校验通过后固定返回 `501`，等待外部契约。
- [患者列表契约](patient-list.md)：患者查询字段、权限边界和旧接口兼容。
- [项目业务字典契约](project-dictionaries.md)：系统/院区字典隔离、批量查询、权限和 Vue 兼容结构。
- [项目人员目录契约](project-users.md)：项目成员检索、真实角色、时间策略和免密登录边界。
- [分诊超时规则契约](triage-timeout-rules.md)：共享规则、权限位、版本冲突、事务审计和 Vue Adapter。
- [群伤事件契约](mass-casualty-events.md)：事件、协调和人员资源，行级范围、乐观锁、统计及 MPI/HIS 急诊建档边界。
- [急诊协同模块](emergency-coordination.md)：患者流转、候诊分诊、绿色通道、危急值、抢救和转归六类优先模块。
- [急救中心前端接口](api.md#急救中心管理系统)：first-aid-web 启动、动态表单定义与记录 REST。
- [设备台账与租借维修契约](equipment-management.md)：权限隔离、双 version 状态变更、事务审计和 MPI 查询边界。
- [医生工作站契约](doctor-workstation.md)：共享医嘱/费用、三组权限、状态机、乐观锁和事务审计。
- [会诊登记契约边界](consultation-registration.md)：旧版会诊审签接口、项目 REST 边界和当前 `501 NOT_IMPLEMENTED` 阻塞。
- [后端迁移状态](backend-migration-status.md)：旧 Vue API 分析、模块迁移进度、外部依赖和剩余项。
- [挂号表单 REST 契约](api.md#挂号表单资源)：5 个登记菜单的资源路径、字段、权限位与子资源。
- [OpenAPI 规范](openapi.yaml)：机器可读的 API 定义。

嵌入页面打印模块（`not_menu_iframe_print`）的旧版契约只有父页面注入 DOM 后的浏览器打印，没有可验证的服务端打印数据接口。对应 capability REST 接口在权限通过后固定返回 `501 MODULE_UNAVAILABLE`，前端继续接收同源父窗口的 HTML；不会生成或返回业务打印数据。

## 关键目录

~~~text
cmd/platform/     统一身份平台和业务反向代理入口
cmd/emergency/    急诊独立进程入口
cmd/firstaid/     急救独立进程入口
cmd/aesthetic/    医美独立进程入口
cmd/server/       统一进程兼容入口
cmd/migrate/      集中迁移命令入口
cmd/split-shared-db/ 将共享库中的急诊/急救表复制到独立库（不删除源库）
internal/identity/ 业务服务消费的身份验证契约
internal/platformauth/ Ed25519 Token 与 JWKS
internal/platformfiles/ 项目级文件元数据、上传意图、校验和隔离
internal/servicehost/ 平台、急诊和急救的共享启动装配
internal/aesthetic/ 医美 application service、领域模型和平台文件客户端
internal/aestheticapi/ 医美服务 HTTP 边界
internal/aestheticstore/ 医美独立数据库的 repository 实现
internal/firstaid/ 院前急救 application service 契约
internal/domainerr/ 与持久化无关的应用边界错误
internal/architecture/ 架构边界测试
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
docs/aesthetic/   医美门诊交付契约
migrations/       平台库（emis_auth）的初始化和历史兼容迁移
migrations/aesthetic/ 医美独立数据库迁移
migrations/emergency/ 急诊独立库迁移（从 001_baseline 起步）
migrations/firstaid/   急救独立库迁移（从 001_baseline 起步）
~~~

## 提交前验证

~~~bash
golangci-lint run
go test ./...
go vet ./...
go mod verify
~~~

桌面客户端已不在本仓库。修改独立仓库 `emis-desktop` 后，在该仓库根目录执行 `go test -race ./...`。

旧 Vue 业务接口迁移还需在 `/Volumes/Application projects/project/emis-Unified` 执行 `node --test tools/*.test.mjs` 与 `npm run build`；导航 SQL 只生成供人工审核，不由验证命令执行。
