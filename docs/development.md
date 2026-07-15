# 开发与部署

## 快速启动

需要 Go 1.26+；使用仓库内 MySQL 容器时还需要 Docker 和 Docker Compose。

```bash
docker compose up -d mysql
go mod download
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

## 工具链

全局开发工具：

```bash
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
go install github.com/air-verse/air@latest
go install github.com/a-h/templ/cmd/templ@latest
go install github.com/swaggo/swag/cmd/swag@latest
go install github.com/google/wire/cmd/wire@latest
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
