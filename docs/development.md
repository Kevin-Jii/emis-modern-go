<!--
文件名称：development.md
功能说明：记录本地开发环境、常用命令、代码生成和验证流程。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 开发与部署

## 快速启动

需要 Go 1.26+；使用仓库内 MySQL 容器时还需要 Docker 和 Docker Compose。

```bash
docker compose up -d mysql
go mod download
make migrate-up
go run ./cmd/server
```

默认服务地址为 `http://127.0.0.1:8921`，健康检查为：

```bash
curl http://127.0.0.1:8921/healthz
```

初始化开发账号为 `admin`，密码读取本地配置的 `auth.dev_password`。生产环境不得继续使用开发密码。

## 热更新

```bash
./scripts/dev.sh
```

脚本同时监听 Go、Templ 和 Tailwind CSS。Air、Templ 和 Tailwind 变化会触发对应的重新生成或重启。端口被占用时先停止旧进程；运维明确需要时再使用 `EMIS_AUTH_PORT` 覆盖端口。

手动生成页面和样式：

```bash
templ generate
cd frontend
npm run css:build
```

## 配置与目录

- 配置文件：[config/config.yaml](../config/config.yaml)
- 配置示例：[config/config.example.yaml](../config/config.example.yaml)
- 数据库基线：[migrations/001_init.sql](../migrations/001_init.sql)
- 页面模板：[frontend/views](../frontend/views)
- 样式源：[frontend/styles/index.css](../frontend/styles/index.css)
- 静态资源：[frontend/static](../frontend/static)
- 开发热更新：[scripts/dev.sh](../scripts/dev.sh)、[.air.toml](../.air.toml)

`frontend` 不是 Vue SPA，只保留 Templ 页面、Tailwind 样式和 Go embed 静态资源。独立 Vue 3 业务前端位于其他工作区，通过 JSON API 接入。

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

迁移命令默认读取 `config/config.yaml` 中的 `mysql.dsn` 和 `mysql.migration_dir`。临时连接其他数据库时可覆盖环境变量：

```bash
GOOSE_DBSTRING='user:password@tcp(127.0.0.1:3306)/emis_auth?charset=utf8mb4&parseTime=true&loc=Local' \
GOOSE_MIGRATION_DIR="$PWD/migrations" \
go run ./cmd/migrate status
```

新迁移必须通过 `make migrate-create name=...` 创建，并同时填写 `-- +goose Up` 与 `-- +goose Down`。历史 `001` 到当前旧格式迁移保持原文不变，适配层会在内存中按 forward-only 迁移执行，避免破坏旧 `schema_migrations` 的 SHA-256 校验。首次连接旧库时，工具会校验原台账并将已执行版本导入 `goose_db_version`；曾经重命名的迁移会通过唯一 SHA-256 安全匹配当前文件。并发执行由 MySQL advisory lock 串行化。

历史目录中存在少量重复文件编号，适配层会按原文件执行顺序生成稳定的内部版本，并在后续编号空档处恢复原编号。`001-077` 历史文件清单已锁定；后续编号必须通过 `make migrate-create` 自动递增，并以 `make migrate-status` 输出的 Goose 版本为准。不要直接对 `migrations/` 执行裸 `goose` 命令，因为裸命令不会加载历史格式和重复编号适配。

历史 forward-only 迁移不允许回滚。`make migrate-down`、`make migrate-down-to` 和 `make migrate-redo` 只对包含真实 `Down` 段的新迁移开放。

`auto_migrate: true` 会在服务启动时复用同一个 Goose 管理器。生产部署建议先独立执行 `make migrate-up`，确认完成后再启动或滚动服务。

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

已接入认证、平台动态菜单、院区/项目、项目菜单、分层角色委托、通用管理资源 CRUD、项目会话和患者只读查询。患者详情、医嘱、护理、报表、医院 MPI、正式对象存储和正式统一身份源仍属于后续接入范围。

生产环境还需要替换开发密码、验证码、Token/Redis 会话、对象存储和医院统一身份源配置。
