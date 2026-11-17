# MyGo 原生登录与工作台迁移

只使用 MyGo 纯原生 UI 1:1 还原现有 EMIS 登录、身份认证和工作台；保留现有业务逻辑、后端、数据库和业务页面。

## Goals
- 新增隔离的 desktop MyGo 原生模块
- 视觉契约同步现有 login/dashboard
- 接入现有认证和项目 API
- 安全管理会话并可进入既有业务项目
- 建立可重复的单元/UI/构建验证

## Checklist
- [x] 提取登录/工作台视觉契约和资产
- [x] 创建 desktop 独立 Go module 与 MyGo 壳
- [x] 实现 API client、DTO、错误映射和测试
- [x] 实现原生登录视图和交互
- [x] 实现会话恢复与退出
- [x] 实现原生工作台、六边形项目入口和分页
- [x] 实现现有业务项目启动适配
- [x] 添加 MyGo view 测试与截图/视觉基线验证
- [x] 接入服务端权限过滤的平台管理菜单
- [x] 实现原生账户菜单、个人资料与修改密码认证交互
- [x] 补齐工作台顶栏通知入口、列表、筛选与已读交互
- [x] 实现通知实时刷新与连接降级语义
- [x] 运行服务端回归、desktop 测试和跨平台构建验证

## Verification
- Iteration 1: `cd desktop && go test ./...` 通过（MyGo 壳、API mock tests、视觉令牌测试）。
- 视觉契约：`desktop/docs/visual-contract.md`；共享几何/颜色令牌：`desktop/internal/visual/tokens.go`。
- MyGo 固定为 v0.9.0，`desktop/go.mod` 使用隔离 Go 1.27.4 工具链，未创建根 `go.work`，未改服务端模块。
- API client 已覆盖登录、身份恢复、项目列表、退出，Bearer 头、HTTP/响应体双层 401/403 和无效响应。
- Iteration 2: 已实现 MyGo 原生响应式双栏登录、密码显隐、拖动验证、记住工号、中文校验/加载状态；密码不落盘。
- Iteration 2: 已实现异步登录/恢复/退出状态机；令牌仅使用 MyGo `Secrets`（macOS Keychain / Windows Credential Manager / Linux Secret Service），安全存储不可用时拒绝持久登录。
- Iteration 2: 工作台首版已接入真实用户和项目状态，含 76px 顶栏、在线状态、空状态和底部身份状态；六边形路径、分页和启动动作待下一轮。
- Iteration 2 verification: `cd desktop && go test -race ./... && go tool mygo build` 通过；生成 macOS arm64 `.app` 与 `.dmg`。
- Iteration 3: 使用 `Element.Draw` + `Painter.FillPath` 实现 144×154 原生六边形，含 8px 间距、32px 行重叠、76px 半格错位、8 项/页和原 Web 相同的优先槽位映射。
- Iteration 3: 项目按钮具备六边形命中区域、键盘按钮语义、上一页/下一页状态；启动通过系统默认浏览器，URL 仅允许 HTTP(S)，保留既有 query 并集中在 `desktop/launcher.go`。
- Iteration 3: 保留现有业务零改动要求，当前仍沿用 `access_token` query 兼容策略；代码中已明确安全债务，待后端一次性 launch code 能力可用后只替换 launcher。
- Iteration 3: 新增槽位/分页/启动 URL/浏览器错误测试，并保存 `desktop/testdata/login-1440x900.png` 与 `workbench-1440x900.png`；默认测试逐 PNG 字节比较，显式 `UPDATE_VISUAL_BASELINES=1` 才可更新。
- Iteration 3 verification: `cd desktop && go test -race ./... && go tool mygo build` 通过；macOS arm64 `.app` / `.dmg` 已重新生成。
- Iteration 4: 复核发现底部管理菜单是工作台 1:1 必需部分；已接入 `GET /api/v1/portal/menus`，只渲染服务端权限过滤结果，并通过系统浏览器兼容打开现有管理页面。
- Iteration 4: 新增 `1024×768` 登录/工作台视觉基线；现有四张 PNG 均执行默认字节级 golden 回归。
- Iteration 4: 根模块 `go test ./...`、desktop `go test -race ./...` 全通过；成功构建 macOS arm64 `.app/.dmg`、Windows amd64 `.exe`（本机无 NSIS，明确跳过 installer）、Linux amd64 二进制、tar.gz、deb、rpm 与 PKGBUILD。
- Iteration 4 review: 粗粒度原清单虽已满足，但对照现有工作台仍缺账户头像/菜单、个人资料、修改密码和通知入口，因此新增明确未完成项，不提前宣告完成。
- Iteration 5: API client 接入 `PUT /api/v1/auth/profile` 与 `PUT /api/v1/auth/password`，保留服务端校验和业务错误消息；新增请求/响应 mock 覆盖。
- Iteration 5: 原生工作台增加账户首字头像和 Popover 菜单，支持修改个人信息、修改密码、退出登录；两个 Modal 均有本地必要校验、异步提交、服务端错误显示和成功反馈，密码字段提交后立即清空且不持久化。
- Iteration 5: 新增账户菜单/Modal 的真实 MyGo Tester 交互测试和状态机测试；更新 1440×900、1024×768 工作台基线，`cd desktop && go test -race ./...` 全通过。
- Iteration 6: 审计确认身份平台存在独立用户级通知契约（不是项目维护 API）；原生端接入 `/api/v1/notifications`、单条已读和全部已读，保持服务端用户身份边界。
- Iteration 6: 新增顶栏消息中心、未读/全部切换、分类筛选、摘要、空/加载/错误状态、单条及全部已读、相对目标安全解析和系统浏览器启动；未声称 SSE 已连接。
- Iteration 6: 新增通知 API mock 和 MyGo Tester 交互测试，更新两张工作台视觉基线；desktop race suite 及外部监控完整命令均通过。
- Iteration 7: API client 接入用户级 SSE `/api/v1/notifications/stream`，Bearer 认证、Content-Type/状态校验、摘要事件解析、单事件大小限制和 Context 取消均有测试；长连接禁用普通 HTTP 总超时。
- Iteration 7: 登录/恢复成功后启动订阅，摘要事件通过 `Window.Update` 更新；断线后立即 REST 同步并显示“实时连接重试中 · 已降级为定时同步”，60 秒后重连；退出、回登录页和窗口关闭均取消订阅。
- Iteration 7: 新增 SSE parser/cancellation 与 App 启停生命周期测试，`go test -race ./...` 通过；外部监控最终命令再次完整通过并重新生成三平台产物。

## Final Verification
- Exact monitor-rerunnable command: `set -euo pipefail; cd '/Volumes/Application projects/project/emis-Unified-go'; go test ./...; (cd desktop && go test -race ./... && go tool mygo build -platform darwin/arm64 && go tool mygo build -platform windows/amd64 -skip-installer && go tool mygo build -platform linux/amd64)`
- Working directory: /Volumes/Application projects/project/emis-Unified-go
- Relevant environment variables: none required (`EMIS_PLATFORM_URL` only affects runtime; `UPDATE_VISUAL_BASELINES` must remain unset during verification)
- Required preserved artifacts: `desktop/` module, `desktop/testdata/*.png`, `desktop/resources/*`; build outputs are reproducibly regenerated under `desktop/build/`
- Result: PASS on 2026-11-14 after Iteration 7 realtime changes. Root suite and desktop race suite passed; macOS arm64 `.app/.dmg`、Windows amd64 `.exe`、Linux amd64 binary/tar.gz/deb/rpm/PKGBUILD were regenerated and preserved under `desktop/build/`.

## Notes
- 其他业务逻辑不改。
- 先与现有 Templ 页面并行，不删除旧 UI。
- 1:1 指布局、尺寸、颜色、层级、内容和交互一致；不同操作系统字体栅格化允许平台差异。
- Iteration 1 已完成基础三项。
- Iteration 2 已移除模板验证壳；`EMIS_PLATFORM_URL` 可覆盖默认平台地址 `http://127.0.0.1:8921`。
- 工作台项目卡已改为 Painter/Path 原生六边形并完成分页。
- 完整服务端回归、跨平台构建、1024×768 基线和平台管理菜单已完成。
- 通知数据契约与权限边界已确认，原生通知按钮、面板、筛选、已读交互和测试已完成。
- 用户级 SSE 实时刷新、60 秒重连/REST 降级、停止生命周期与 race 测试已完成。
- 最终外部可重复命令已在本轮从仓库根目录执行成功；所需源码、视觉基线、资源与三平台构建产物均已保留。

## Iteration 6 Reflection
- 已完成：原生端核心身份工作台已覆盖登录、会话、项目入口、管理菜单、账户设置和通知中心；跨三平台构建在本轮变更后再次通过。
- 有效做法：先审计路由和服务端 handler，区分用户级通知 API 与项目维护 API，避免错误引入 project ID 或复制权限逻辑；闭合态 golden 加打开态 UI Tester 的组合覆盖有效。
- 待改进：通知中心第一版曾把普通请求成功误写成“实时通知已连接”，审查后已纠正为“通知服务已连接”；状态文案必须与真实能力严格一致。
- 当前阻塞：没有外部阻塞，但原生端尚未消费 SSE，也没有 60 秒自动刷新，因此与 Web 实时交互仍有差距。
- 调整：不因完整构建通过而提前结束；下一轮先完成生命周期安全的通知实时刷新与降级，再执行最终验收。

## Iteration 5 Reflection
- 已完成：登录、会话、项目蜂窝入口、管理菜单和账户资料/密码交互已形成端到端原生闭环；desktop race 测试持续通过。
- 有效做法：继续复用服务端既有 API 与权限过滤结果，MyGo 只维护展示和短生命周期表单状态；API、状态机、真实 UI Tester、PNG golden 四层验证能及时发现回归。
- 待改进：早期清单粒度偏粗，直到对照完整 `dashboard.templ` 才暴露账户和通知缺口；最终验收必须以视觉契约逐区域核对，而不能只看功能清单。
- 当前阻塞：通知接口目前看起来是项目域能力，需确认身份平台工作台通知中心是否存在独立数据 API，避免客户端复制或误用业务项目通知。
- 调整：下一轮先做通知契约审计，再决定原生读取 API 或仅还原现有静态入口；完成后重跑任务文件中的外部可重复最终命令。
