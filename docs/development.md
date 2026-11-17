<!--
文件名称：development.md
功能说明：记录本地开发环境、常用命令、代码生成和验证流程。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 开发与部署

## 快速启动

需要 Go 1.26+、Docker 和 Docker Compose。完整本地服务拓扑：

```bash
cp .env.example .env
# 替换 .env 内所有 change-me 值
make services-up
```

`services` profile 启动平台 MySQL、急诊/急救/医美三套独立 MySQL、三套业务迁移作业和四个 Go 进程。只启动四套数据库而不启动 Go 进程时，使用 `--profile databases`。

```bash
curl http://127.0.0.1:8921/healthz
curl http://127.0.0.1:8922/healthz
curl http://127.0.0.1:8923/healthz
curl http://127.0.0.1:8924/healthz
make services-logs
```

平台 `8921` 是浏览器和旧客户端的统一入口，按原路径代理急诊 `8922`、急救 `8923` 和医美 `8924`。只启动平台数据库仍使用 `docker compose up -d mysql`。

初始化开发账号为 `admin`。Compose 将 `EMIS_AUTH_DEV_PASSWORD` 写入容器运行配置；直接运行时读取配置文件的 `auth.dev_password`。生产环境不得继续使用开发密码。

## 独立进程

不使用 Compose 运行 Go 服务时，可一键启动四个进程：

```bash
make run-all
```

或执行 `./scripts/start-services.sh`。启动后进程会以前台方式运行，按 Ctrl+C 或执行 `make stop-all` 停止。日志写在 `tmp/services/`。若要分别启动，开四个终端执行：

```bash
make run-platform
make run-emergency
make run-firstaid
make run-aesthetic
```

默认端口及覆盖变量如下：

| 服务 | 默认端口 | 端口变量 | DSN 变量 |
| --- | ---: | --- | --- |
| 平台 | 8921 | `EMIS_PLATFORM_PORT` | `EMIS_PLATFORM_MYSQL_DSN` |
| 急诊 | 8922 | `EMIS_EMERGENCY_PORT` | `EMIS_EMERGENCY_MYSQL_DSN` |
| 急救 | 8923 | `EMIS_FIRSTAID_PORT` | `EMIS_FIRSTAID_MYSQL_DSN` |
| 医美 | 8924 | `EMIS_AESTHETIC_PORT` | `EMIS_AESTHETIC_MYSQL_DSN` |

业务进程还需要 `EMIS_AUTH_INTROSPECTION_URL=http://127.0.0.1:8921/oauth2/introspect` 和与平台一致的 `EMIS_AUTH_INTROSPECTION_SERVICE_TOKEN`。平台反向代理地址可通过 `EMIS_EMERGENCY_URL`、`EMIS_FIRSTAID_URL`、`EMIS_AESTHETIC_URL` 覆盖。

## 热更新

```bash
./scripts/dev.sh
```

脚本仍面向 `cmd/server` 兼容入口，同时监听 Go、Templ 和 Tailwind CSS。进行服务边界开发时优先分别运行四个新入口；后续再为多进程增加专用热更新配置。

手动生成页面和样式：

```bash
templ generate
cd frontend
npm run css:build
```

## 配置与目录

- 配置文件：[config/config.yaml](../config/config.yaml)
- 配置示例：[config/config.example.yaml](../config/config.example.yaml)
- 平台数据库基线：[migrations/001_init.sql](../migrations/001_init.sql)
- 急诊数据库基线：[migrations/emergency/001_baseline.sql](../migrations/emergency/001_baseline.sql)
- 急救数据库基线：[migrations/firstaid/001_baseline.sql](../migrations/firstaid/001_baseline.sql)
- 医美数据库基线：[migrations/aesthetic/001_baseline.sql](../migrations/aesthetic/001_baseline.sql)
- 页面模板：[frontend/views](../frontend/views)
- 样式源：[frontend/styles/index.css](../frontend/styles/index.css)
- 静态资源：[frontend/static](../frontend/static)
- 开发热更新：[scripts/dev.sh](../scripts/dev.sh)、[.air.toml](../.air.toml)

`frontend` 不是 Vue SPA，只保留 Templ 页面、Tailwind 样式和 Go embed 静态资源。独立 Vue 3 业务前端位于其他工作区，通过 JSON API 接入。

平台的项目文件服务由 `files` 配置段控制：

```yaml
files:
  storage_dir: var/platform-files
  max_upload_bytes: 26214400
  upload_ttl_minutes: 15
```

`storage_dir` 是文件内容的本地存储目录，已被 `.gitignore` 排除；Compose 中挂载为 `emis-platform-files` 卷。`max_upload_bytes` 限制单文件大小（默认 25 MB），`upload_ttl_minutes` 是上传意图的有效期。当前只有本地磁盘实现，正式对象存储仍待接入。

## 桌面客户端

`desktop/` 是身份平台的原生桌面客户端。它是独立的 Go module（`emis-desktop`），与根模块没有 `go.work` 关联：

| 项 | 值 |
| --- | --- |
| Go 工具链 | 1.27.4（根模块为 1.26；Go 会按 `desktop/go.mod` 自动下载对应工具链） |
| UI 框架 | MyGo `v0.9.0`，纯原生 UI，无 WebView；通过 `go tool mygo` 调用，无需全局安装 |
| 应用标识 | `cn.emis.identity.desktop`，版本 `0.1.0`（`desktop/mygo.json`） |
| 平台地址 | 环境变量 `EMIS_PLATFORM_URL`，默认 `http://127.0.0.1:8921` |

所有命令都在 `desktop/` 目录下执行，并需要平台服务已启动。在仓库根目录也可以执行 `make run-desktop`，效果与 `go tool mygo dev` 相同：

```bash
cd desktop
go tool mygo doctor          # 检查开发环境
go tool mygo dev             # 开发构建，改动后自动重建
go test -race ./...          # 单元、交互和视觉基线测试
go tool mygo build -platform darwin/arm64
go tool mygo build -platform windows/amd64 -skip-installer
go tool mygo build -platform linux/amd64
```

构建产物写入 `desktop/build/<平台>/`：macOS 为 `.app` 和 `.dmg`，Windows 为 `.exe`，Linux 为可执行文件、`tar.gz`、`deb`、`rpm` 和 `PKGBUILD`。Windows 安装包依赖 NSIS，非 Windows 机器上用 `-skip-installer` 跳过。产物可重复生成，目前没有被 `.gitignore` 排除，提交前注意不要把它们加入版本库。

客户端的安全与边界约定：

- 只调用平台 HTTP API，不连接数据库，不导入服务端 `internal` 包，不复制权限算法。
- 登录 Token 只保存在系统安全存储（macOS Keychain、Windows Credential Manager、Linux Secret Service）；安全存储不可用时拒绝持久登录。密码不落盘，只在用户数据目录的 `login-preferences.json` 中记住工号。
- 平台管理菜单在客户端内原生渲染，不打开浏览器。只有业务项目入口通过系统浏览器打开，目前沿用 URL 携带 `access_token` 的兼容方式，集中在 `desktop/launcher.go`；待服务端提供一次性 launch code 后在该文件替换。
- 通知使用用户级 SSE `/api/v1/notifications/stream`，断线后回退为 REST 同步并在 60 秒后重连。

视觉基线保存在 `desktop/testdata/`，覆盖登录和工作台在 `1440×900`、`1024×768` 两个视口下的截图，布局约定见 [视觉契约](../desktop/docs/visual-contract.md)。测试默认与基线比对，确认界面变更后用 `UPDATE_VISUAL_BASELINES=1 go test ./...` 更新；日常验证时不得设置该变量。

迁移进度（截至 2026-11-17）：

| 范围 | 状态 |
| --- | --- |
| 登录、会话恢复与退出、工作台六边形项目入口、账户资料与修改密码、通知中心 | 已完成 |
| 项目管理、院区配置、数据字典与字典项、配置管理、系统日志 | 已完成原生页面 |
| 用户与工号、部门管理、角色权限、项目菜单、业务中心应用与跨院区复制、药品管理 | 已完成原生页面 |
| 业务中心应用菜单树、权限位、自定义按钮及重排 | 已完成原生页面 |
| 手术字典、疾病字典 | 已完成原生页面 |
| 知识库、文件管理 | 已完成原生页面 |

未迁移的管理页面在客户端内显示迁移状态，不回退到浏览器。迁移完成前 Templ 管理端继续保留，是这些页面的可用入口。

## 结构化日志

服务端和迁移命令统一使用 Zap。默认配置输出 JSON 到标准输出，错误输出通道使用标准错误：

```yaml
logging:
  level: info
  encoding: json
  development: false
  output_paths:
    - stdout
  error_output_paths:
    - stderr
```

本地调试可将 `encoding` 改为 `console`，或通过 `EMIS_LOG_LEVEL=debug` 临时覆盖日志级别。文件输出可在 `output_paths` 中填写文件路径，父目录必须提前存在。

HTTP 访问日志包含 `request_id`、`method`、`path`、`status`、`duration`、`response_bytes`、`client_ip` 和 `user_agent`。请求会透传合法的 `X-Request-ID`，否则自动生成；日志不会记录查询参数、请求体或认证头。

## 数据库迁移

项目固定使用 Goose `v3.27.3`，统一入口是 `cmd/migrate`，日常通过 Make 命令调用：

```bash
make migrate-status
make migrate-version
make migrate-validate
make migrate-up
make migrate-up-one
make migrate-up-to version=78
make migrate-create name=add_example
```

平台库迁移命令默认读取 `config/config.yaml` 中的 `mysql.dsn` 和 `mysql.migration_dir`。临时连接其他数据库时可覆盖环境变量：

```bash
GOOSE_DBSTRING='user:password@tcp(127.0.0.1:3306)/emis_auth?charset=utf8mb4&parseTime=true&loc=Local' \
GOOSE_MIGRATION_DIR="$PWD/migrations" \
go run ./cmd/migrate status
```

新迁移必须通过 `make migrate-create name=...` 创建，并同时填写 `-- +goose Up` 与 `-- +goose Down`。历史 `001` 到当前旧格式迁移保持原文不变，适配层会在内存中按 forward-only 迁移执行，避免破坏旧 `schema_migrations` 的 SHA-256 校验。首次连接旧库时，工具会校验原台账并将已执行版本导入 `goose_db_version`；曾经重命名的迁移会通过唯一 SHA-256 安全匹配当前文件。并发执行由 MySQL advisory lock 串行化。

历史目录中存在少量重复文件编号，适配层会按原文件执行顺序生成稳定的内部版本，并在后续编号空档处恢复原编号。`001-077` 历史文件清单已锁定；后续编号必须通过 `make migrate-create` 自动递增，并以 `make migrate-status` 输出的 Goose 版本为准。不要直接对 `migrations/` 执行裸 `goose` 命令，因为裸命令不会加载历史格式和重复编号适配。

历史 forward-only 迁移不允许回滚。`make migrate-down`、`make migrate-down-to` 和 `make migrate-redo` 只对包含真实 `Down` 段的新迁移开放。

`auto_migrate: true` 时，平台、急诊、急救和医美在启动时会先确保自己的数据库存在（`CREATE DATABASE IF NOT EXISTS`，字符集 utf8mb4），再执行该服务自己的迁移目录。业务进程不会跑平台迁移、Seed、权限投影或兼容写入。MySQL 账号需要具备 `CREATE` 权限。库已存在且已迁移时，启动只会跳过已执行版本。不需要从旧共享库拷贝数据，空库即可直接启动；也可以继续用 `make *-migrate-up` 单独执行迁移。

急诊、急救和医美使用独立迁移目录和数据库：

```bash
export GOOSE_DBSTRING='emis_emergency:password@tcp(127.0.0.1:3308)/emis_emergency?charset=utf8mb4&parseTime=true&loc=Local'
make emergency-migrate-status
make emergency-migrate-up

export GOOSE_DBSTRING='emis_firstaid:password@tcp(127.0.0.1:3309)/emis_firstaid?charset=utf8mb4&parseTime=true&loc=Local'
make firstaid-migrate-status
make firstaid-migrate-up

export GOOSE_DBSTRING='emis_aesthetic:password@tcp(127.0.0.1:3307)/emis_aesthetic?charset=utf8mb4&parseTime=true&loc=Local'
make aesthetic-migrate-status
make aesthetic-migrate-up
```

三个业务库的版本都从各自 `001_baseline.sql` 独立起步，不与根 `migrations` 的历史版本号或台账混用。应用进程不负责执行这组迁移。

将已有共享库中的急诊、急救数据复制到新库（不删除源库）:

```bash
go run ./cmd/split-shared-db \
  --source 'user:password@tcp(127.0.0.1:3306)/emis_auth?charset=utf8mb4&parseTime=true&loc=Local' \
  --emergency 'emis_emergency:password@tcp(127.0.0.1:3308)/emis_emergency?charset=utf8mb4&parseTime=true&loc=Local' \
  --firstaid 'emis_firstaid:password@tcp(127.0.0.1:3309)/emis_firstaid?charset=utf8mb4&parseTime=true&loc=Local'
```

目标库必须先完成对应服务的 `make *-migrate-up`。若目标表已有数据，需显式加 `--force` 才会先清空目标表再复制；源库始终保持原样。

## 生产认证配置

平台生产启动前必须提供稳定的 Ed25519 私钥和服务凭据：

```bash
# 生成 Base64 编码的 32 字节 seed；保存到密钥管理系统，不写入仓库。
openssl rand -base64 32

export EMIS_AUTH_SIGNING_PRIVATE_KEY='<base64-ed25519-seed>'
export EMIS_AUTH_INTROSPECTION_SERVICE_TOKEN='<random-service-credential>'
```

同一环境的所有业务服务使用相同 introspection 服务凭据。凭据只允许经秘密管理系统注入，不应出现在镜像、Compose 文件、日志或提交记录中。空私钥会触发临时开发密钥；空服务凭据只允许回环地址 introspection，二者都不符合生产部署要求。

## 工具链

全局开发工具：

```bash
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
go install github.com/air-verse/air@latest
go install github.com/a-h/templ/cmd/templ@latest
go install github.com/swaggo/swag/cmd/swag@latest
go install github.com/google/wire/cmd/wire@latest
go install github.com/pressly/goose/v3/cmd/goose@v3.27.3
```

运行时依赖 `samber/lo` 和 `go-playground/validator/v10` 已记录在 `go.mod`；当前尚未被业务代码直接引用。

## 更新架构图

修改 `docs/diagrams/*.mmd` 后，使用 Mermaid CLI 重新生成 README 引用的 PNG：

```bash
npx --yes @mermaid-js/mermaid-cli@11.16.0 -i docs/diagrams/project-architecture.mmd -o docs/assets/project-architecture.png -t neutral -b white
npx --yes @mermaid-js/mermaid-cli@11.16.0 -i docs/diagrams/permission-flow.mmd -o docs/assets/permission-flow.png -t neutral -b white
```

## 提交前验证

```bash
golangci-lint run
go test ./...
go vet ./...
go mod verify
```

修改 Templ 或样式后，再执行 `templ generate` 和 `npm run css:build`。

## 当前范围

已接入认证平台协议、平台代理、四个独立进程和四个独立数据库。患者到院交接事件、急诊对平台字典/人员目录的 API 化查询、医美完整业务、财务报表数据管道、医院 MPI、正式对象存储和正式统一身份源仍属于后续接入范围。

生产环境还需要替换开发密码、验证码、Token/Redis 会话、对象存储和医院统一身份源配置。
