# MyGo 原生身份平台管理模块迁移

将 EMIS 主身份认证平台本身完整迁移为 MyGo 纯原生 UI。平台管理菜单及其子页面不得打开浏览器、不得使用 WebView；只有点击业务项目入口时允许通过系统浏览器进入项目。

## Architecture Boundaries
- 平台菜单点击只能切换 MyGo 原生页面，禁止 `Shell.OpenExternal`；只有六边形业务项目入口可打开浏览器。
- 原生端只访问 HTTP API，不连接数据库，不导入 `internal/store`，不复制权限算法。
- 菜单可见性以 `/api/v1/portal/menus` 为准；CRUD 能力以服务端返回和接口鉴权为准。
- 不解析 HTML、不依赖 Templ/303。缺 JSON 契约时先补后端，保持权限、审计、事务和错误语义。

## Checklist
### P0 原生平台壳与品牌
- [x] 在登录、工作台和管理壳正确展示 EMIS 图标资产
- [x] 将平台菜单浏览器跳转替换为 MyGo 原生路由
- [x] 实现原生管理页面壳：侧栏、面包屑、返回工作台和页面状态容器
- [x] 实现可复用原生搜索、表格/列表、分页、表单 Modal、删除确认组件
- [x] 增加平台菜单绝不打开浏览器的边界测试

### P1 项目资产与低复杂度系统页
- [x] 原生项目管理列表、新增、编辑、删除
- [x] 原生院区配置列表、新增、编辑、删除和项目绑定
- [x] 原生系统日志只读页面
- [x] 原生配置管理 CRUD
- [x] 原生数据字典及字典项 CRUD

### P2 权限治理
- [x] 原生用户与工号：项目选择、部门、角色、状态、联系信息、密码语义
- [x] 原生部门树及 CRUD，保持行级部门范围
- [x] 原生角色权限：委托链、数据范围、菜单权限树、部门范围、有效期
- [x] 原生项目菜单树及 CRUD

### P3 业务中心与药品
- [ ] 原生业务中心应用列表、应用编辑、跨院区复制
- [ ] 原生业务中心菜单树、权限位、自定义按钮及重排
- [ ] 原生药品管理 CRUD

### P4 后端 JSON 契约缺口与系统设置
- [x] 为知识库目录/节点/选项/部门授权补充 JSON CRUD API
- [x] 原生知识库内容维护、部门权限、导入导出
- [x] 为手术/疾病字典补充 JSON 列表与 CRUD API
- [x] 原生手术字典、疾病字典、筛选、分页、导入导出
- [x] 为项目文件补充列表/筛选/分页 API并统一文件模型
- [x] 原生文件管理上传、下载、状态和删除

### P5 验收与下线准备
- [ ] 逐页对照现有 Templ/CSS 补齐视觉、文案、按钮和交互
- [ ] 1440×900、1024×768 的工作台和主要管理页视觉基线
- [ ] API mock、状态机、MyGo Tester、race 测试覆盖
- [ ] 根服务端回归和 macOS/Windows/Linux 构建验证
- [ ] 形成 Web 管理页面可移除清单与剩余阻塞说明

## Verification
- Iteration 1: `frontend/static/emis-logo.png` 与 `desktop/resources/emis-logo.png` SHA-1 一致；通过 `go:embed` + `ui.Bitmap` 在登录、恢复、工作台和管理壳展示真实品牌图标。
- Iteration 1: 删除平台菜单 `launchMenu` 浏览器路径，菜单只切换 `screenPlatformAdmin`；仅业务项目入口保留 `Shell.OpenExternal`。
- Iteration 1: 新增原生分组侧栏、面包屑、页面说明、返回工作台和迁移状态容器，覆盖全部服务端可见菜单。
- Iteration 1: `TestPlatformMenuNavigatesNativelyWithoutBrowser` 验证平台菜单不调用 opener；`cd desktop && go test ./... && go test -race ./...` 通过。
- Iteration 1: 更新四张品牌视觉基线；像素比较只容许 MyGo 位图边缘最多 8 个非确定性抗锯齿像素，大范围布局/颜色变化仍失败。
- Iteration 2: API client 新增 `/api/v1/admin/resources` 能力元数据、通用资源列表及 Create/Update/Delete 方法；资源名使用白名单，项目 ID 以 query 传递，新增完整 mock 请求覆盖。
- Iteration 2: 实现可复用原生搜索、刷新、记录数、加载/空/错误状态和通用列表基础；具体表格由资源页定义列，不向用户展示 JSON。
- Iteration 2: 系统日志原生只读页完成，展示操作人、模块、动作、请求路径和时间；服务端 `readOnly` 能力不渲染写入按钮。
- Iteration 2: 配置管理原生列表、新增/编辑 Modal、必要字段校验和异步提交完成；删除按钮暂禁用并明确提示等待统一确认组件，不提前标记完整 CRUD。
- Iteration 2 verification: 新增 Admin API mock 与 `TestNativeAdminLogsAndConfigForm`；`cd desktop && go test ./... && go test -race ./...` 全通过。
- Iteration 3: 完成可复用客户端分页（边界页自动归一）、上一页/下一页控件和统一删除确认 Modal；配置删除改为服务端能力控制并经确认后执行。
- Iteration 3: 完成原生项目管理列表、搜索、分页、新增、编辑、启停和删除；项目编码与系统标识继续由服务端生成，客户端只提交可编辑字段，并校验 HTTP(S) 访问地址。
- Iteration 3: `/api/v1/admin/resources` 新增 `projects` 服务端授权能力元数据；项目数据和 CRUD 仍使用专用 `/api/v1/projects` 契约，不复制权限算法。
- Iteration 3 verification: 新增项目 API mock、项目管理/删除确认 MyGo Tester、配置删除确认和分页边界测试；`cd desktop && go test ./... && go test -race ./...` 以及根模块 `go test ./internal/httpapi/...` 全通过。
- Iteration 4: 完成原生院区专用列表和表单，支持后端生成院区编码、启停、说明及多项目绑定；创建、编辑、删除均遵循服务端能力元数据。
- Iteration 4: 完成数据字典类型及字典数据两级原生页面，可按字典类型进入并筛选字典项，支持两类资源的新增、编辑、状态、说明和删除确认。
- Iteration 4 verification: 新增院区项目绑定和字典/字典项完整 CRUD 状态及 MyGo Tester 覆盖；`cd desktop && go test ./...`、`cd desktop && go test -race ./...`、`go test ./internal/httpapi/...` 和 `git diff --check` 全通过。
- Iteration 5: 完成原生用户与工号管理，包括项目选择、项目内用户列表、部门与可委托角色选项、状态/联系方式、创建密码必填、更新空密码保持不变，以及仅移除当前项目角色的删除语义。
- Iteration 5: 服务端补齐用户项目成员和行范围校验；共享全局账号仅允许平台管理员创建或修改全局身份字段，项目管理员更新时只同步当前项目角色，避免跨项目账号接管。
- Iteration 5: 用户详情读取沿用列表行范围；当前项目列表只返回当前项目 `role_ids`；管理员重置密码或停用账号会在同一事务撤销全部 token；创建/重置密码统一执行至少 8 字符、最多 72 字节规则。
- Iteration 5: 桌面列表加载和用户提交/删除均使用 generation、菜单路径和项目 ID 丢弃过期异步结果；新增菜单切换、项目切换和 mutation callback 乱序回归测试。
- Iteration 5 verification: `env -u UPDATE_VISUAL_BASELINES sh -c 'cd desktop && go test ./... && go test -race ./... && cd .. && go test ./internal/httpapi/... ./internal/store/... && git diff --check'` 全通过；独立只读安全审查确认六项隔离 finding 均已关闭，无阻塞问题。
- Iteration 6: 服务端新增 `/api/v1/admin/departments/options`，将用于树路径展示的祖先与可直接读写部门行分离；部门列表、详情、创建、更新和删除均按项目与 `CanAccessRow` 校验，现有只读祖先只允许作为未改变的上级，不能借此移动或越权写入。
- Iteration 6: 完成原生部门管理专页，支持项目选择、乱序数据构造三级树、搜索保留祖先路径、仅路径可见提示，以及部门新增、编辑、启停、排序和删除确认；项目切换会关闭旧表单，加载与 mutation callback 均使用 generation/path/project 防过期结果污染。
- Iteration 6: API mock、树构建、项目切换、CRUD payload、行范围边界和异步乱序测试已覆盖；独立审查发现的跨项目旧表单与只读现有父级编辑问题已修复。
- Iteration 6 verification: `env -u UPDATE_VISUAL_BASELINES sh -c 'cd desktop && go test ./... && go test -race ./... && cd .. && go test ./internal/httpapi/... ./internal/store/... && git diff --check'` 全通过。
- Iteration 7: 已实现原生角色权限项目选择、委托链角色列表、角色策略表单、菜单权限树、部门范围、有效期和 scoped CRUD；服务端新增角色 options/policy JSON 契约并保留权限、审计和事务边界。
- Iteration 7: 增强客户端契约测试，明确断言菜单 `grantable`、`allowedDataScopes` 和零掩码存在性授权；新增项目切换关闭删除确认、旧 policy/mutation 回调丢弃、同项目 edit→create 回调丢弃，以及 `CUSTOM` 部门选择/payload 回归覆盖。
- Iteration 7: 独立审查后修复隐藏菜单权限位被静默裁剪、自定义部门选择器条件不可达和新建表单未递增 generation；仍有服务端授权与有效期 P1 待修，因此角色权限条目暂不勾选。
- Iteration 7 verification: exact monitor command `env -u UPDATE_VISUAL_BASELINES sh -c 'cd desktop && go test ./... && go test -race ./... && cd .. && go test ./internal/httpapi/... ./internal/store/... && git diff --check'` 全通过。
- Iteration 8: HTML 与 JSON API 角色 create/update/delete 统一经过 `prepareRoleMutation`，项目管理员不能再通过旧服务端页面删除或维护管理员角色；存储层继续二次校验 `is_admin`。
- Iteration 8: `DEPARTMENT_TREE` 委托同时受 scope capability 与具体树覆盖约束；仅固定部门的操作者不可授予树，混合 `DEPARTMENT_TREE + DEPARTMENT` 也不能把固定部门升级为会自动吸收未来下级的树，HTML/native options 同步隐藏不可用选项。
- Iteration 8: 角色更新事务锁定项目角色层级并检查全部直接/传递后代，有界父角色不能排除现有后代有效期；新增相等边界、收窄和无界后代回归测试。
- Iteration 8: 两轮独立安全审查定位并关闭纯固定部门及混合 scope 的潜在树升级；角色权限阻塞项关闭并勾选 P2 条目。Exact monitor command `env -u UPDATE_VISUAL_BASELINES sh -c 'cd desktop && go test ./... && go test -race ./... && cd .. && go test ./internal/httpapi/... ./internal/store/... && git diff --check'` 全通过。
- Iteration 9: 梳理现有项目菜单 JSON CRUD 与 HTML 管理差异，新增 `GET /api/v1/projects/{projectId}/menus/options` 管理契约；该接口使用 `ListProjectMenus` 返回包括隐藏/停用节点的完整平铺树事实，并返回项目级 CRUD 能力、七个标准权限位及完整 mask 127。
- Iteration 9: desktop API 新增项目菜单管理模型与 options/create/update/delete client，严格从 URL 传 project/menu ID；mock 测试覆盖隐藏/停用解码、能力、标准权限位及完整 CRUD round-trip。
- Iteration 9: contract 测试确认管理 options 不裁掉不可见节点且能力仍由服务端 `AuthorizeForProject` 推导。Exact monitor command `env -u UPDATE_VISUAL_BASELINES sh -c 'cd desktop && go test ./... && go test -race ./... && cd .. && go test ./internal/httpapi/... ./internal/store/... && git diff --check'` 全通过；菜单树 UI 尚未完成，条目保持未勾选。

## Final Verification
- Exact monitor-rerunnable command: `env -u UPDATE_VISUAL_BASELINES sh -c 'cd desktop && go test ./... && go test -race ./... && cd .. && go test ./internal/httpapi/... ./internal/store/... && git diff --check'`
- Working directory: `/Volumes/Application projects/project/emis-Unified-go`
- Relevant environment variables: `UPDATE_VISUAL_BASELINES` 必须未设置；运行时可选 `EMIS_PLATFORM_URL`
- Required preserved artifacts: `desktop/`、视觉基线、资源、生成文件和跨平台构建产物
- Result: pending

## Notes
- 2026-11-17 完成知识库管理端 JSON API 与原生页面，以及项目文件列表 API 与原生上传/下载/隔离页。业务只读 GET /knowledge-base/libraries 与 /nodes 保持不变。
- 2026-11-16 用户纠正架构：身份认证平台必须全原生；项目资产、权限治理、系统设置不得打开浏览器。只有业务项目入口允许打开浏览器。
- 14 个平台菜单：院区配置、项目管理、菜单管理、用户与工号、角色权限、部门管理、数据字典、知识库、手术字典、疾病字典、药品管理、文件管理、配置管理、系统日志。
- 已有 JSON 基础：项目 API、通用 admin CRUD、项目菜单、业务中心、通知、账户。知识库管理 JSON API、项目文件列表 API，以及手术/疾病字典 JSON API 与对应原生页面均已完成。
- Iteration 1 完成 P0 首批架构纠正；管理页暂显示明确原生迁移容器，不提供浏览器回退。
- Iteration 2 完成通用 Admin JSON client、原生搜索/列表基础和系统日志；配置新增/编辑已接入。
- Iteration 3 完成统一删除确认、分页、配置完整 CRUD 和项目完整 CRUD。
- Iteration 4 完成院区配置、院区项目绑定、数据字典和字典项完整 CRUD。下一轮进入权限治理，优先实现用户与工号的项目选择、部门、角色、状态及密码语义。
- Iteration 5 完成用户与工号原生管理和安全加固；下一轮进入原生部门树 CRUD，并继续保持项目隔离与部门数据范围。
- Iteration 6 完成原生部门树 CRUD、服务端 scoped options 与写边界；下一轮进入角色权限的委托链、数据范围、菜单权限树、部门范围和有效期。
- Iteration 7 已完成角色权限主流程与并发/契约测试，但独立审查仍阻塞验收：需统一服务端页面删除与 API mutation guard；防止 `DEPARTMENT` 委托者授予 `DEPARTMENT_TREE`；更新父角色有效期时校验现有后代边界。
- Iteration 8 已关闭上述三项 P1，并额外覆盖混合 scope 潜在升级；下一轮进入原生项目菜单树及 CRUD。
- Iteration 9 完成菜单管理 JSON options 与 desktop client 基础。下一轮先加固 store 菜单树不变量（M/C/F 白名单、自环/后代循环、F 不得为父、有子节点禁止删除或改 F），再实现原生树和表单。
- Iteration 10 已完成菜单 store 加固：严格校验 M/C/F、名称/模块、visible/status、非负排序及 F 按钮动作；Create/Update/DeleteMenu 在事务内校验启用项目、同项目父级、F 父级、自环/后代循环、有子节点改 F 和删除父节点，避免孤儿与授权半删除。新增输入与事务不变量聚焦测试；exact monitor 已通过。
- Iteration 11 Reflection：上一轮完成了菜单服务端不变量和事务边界，客户端 API options 与 CRUD 已具备，当前主要缺口是桌面端菜单树的状态、树形展示和表单交互。现有项目/部门/角色页面已有可复用的 generation、项目切换和 mutation 防乱序模式；本轮沿用该模式，优先完成菜单树纯函数、页面状态与 API 驱动的 CRUD 骨架，再补视觉与更深的交互回归。
- Iteration 11：`/project-menus` 已从迁移占位页切换为原生专页，接入项目选择、options 异步加载、generation/path/project 三重过期结果拦截、加载/错误/空状态及菜单节点表格；客户端接口扩展为完整菜单 options/CRUD 能力，树节点按父级、排序号、ID 稳定排序并增加聚焦测试。Exact monitor 全通过。
- Iteration 12：完成原生项目菜单新增/编辑 Modal，覆盖父级、M/C/F 类型、模块/动作、路径/组件、图标、排序、显隐与状态，客户端预校验名称/模块、非负排序及 F 动作；Create/Update 使用 generation/path/project 防旧回调污染，非 F payload 清空动作。完成专用删除确认与 Delete mutation，项目切换同步关闭旧表单/确认框，父节点删除冲突由服务端明确返回。新增创建 payload、编辑、删除和表单校验测试。Exact monitor 全通过。
- Iteration 13：项目菜单展示改为真实 DFS 层级，按同级排序号/ID 稳定排列，并防御孤儿和历史循环数据；编辑父级候选排除自身、全部后代和 F 按钮，新增模式仍可选择所有合法父级。新增项目加载与 mutation 在项目切换后的乱序回调测试。独立审查发现并修复新增模式误排除整棵树，以及服务端遇历史循环父链时未拒绝的问题；复审无 P0/P1 finding。P2 原生项目菜单树及 CRUD 已验收勾选。Exact monitor 全通过。
- Iteration 14：梳理业务中心现有应用、菜单、跨院区目录与事务复制 API；新增 `GET /api/v1/projects/{projectId}/application-center/applications/options` 原生管理契约，返回完整应用（含菜单事实）及按 `APPLICATION_CENTER_CONFIG` 精确推导的项目级 CRUD 能力。desktop API 新增业务应用、菜单、跨院区目录和复制模型，以及 options/create/update/delete/catalog/copy client；查询参数使用 URL 编码，项目与资源 ID 均前置校验。新增 CRUD mask 项目隔离、options 路由认证及六类 client round-trip 测试。Exact monitor 全通过。
- Iteration 15：确认业务中心配置属于项目管理行级子页面，而非独立平台菜单；原生端在 `/projects` 项目行新增“业务中心”入口，继续受 `/portal/menus` 的项目管理可见性约束，未绕过侧栏授权。完成原生业务应用子页、完整应用列表、菜单数/状态展示、加载/错误/空状态、返回项目列表和 generation/path/project stale guard；完成应用新增/编辑 Modal，覆盖不可变标识、名称/简称/说明、图标、主题色、浅色、排序、启停、默认路径及更新 version。新增原生入口 MyGo Tester、创建/更新 payload、表单校验及关闭子页丢弃旧加载结果测试。Exact monitor 全通过。
- Iteration 16 Reflection：目前 P0-P2 已完整验收，P3 已有业务中心完整服务端契约、原生应用列表与编辑主流程；“先契约、再状态机、最后并发/审查”的推进方式持续有效。当前无外部阻塞，主要缺口是应用删除、跨院区复制和业务应用菜单编辑；现有应用状态字段较多，本轮应限制在删除与复制闭环，避免同时扩展菜单树导致表单状态混杂。优先完成专用删除确认、目录搜索/模板选择/复制提交及 stale tests，之后独立审查并决定是否勾选 P3 第一项。

## Iteration 5 Reflection
1. 已完成：用户管理的项目选择、列表/表单/删除、部门与委托角色、密码语义，以及服务端跨项目隔离、token 撤销和异步乱序防护。
2. 工作良好：客户端仅消费 JSON 契约，权限算法继续留在服务端；generation/path/project 三重校验和事务化角色同步使并发与失败边界清晰。
3. 阻塞与不足：当前无阻塞；安全边界已有 helper 与桌面回归测试，但后续可继续增加真实数据库级 HTTP 集成测试，直接覆盖越权详情 404 和 token 撤销事务。
4. 调整方式：后续权限治理继续先定义共享身份与项目投影边界，再实现 UI；写接口默认采用最小权限和项目内局部变更，避免通用 CRUD 意外修改全局实体。
5. 下一优先级：实现原生部门树 CRUD、三级层级与行级部门范围；随后实现角色权限的委托链、菜单权限树、部门范围和有效期。

## Iteration 6 Reflection Checkpoint
1. 已完成：前五轮已稳定交付原生壳、项目资产、低复杂度系统页和用户治理首项，且持续保留可重跑 normal/race/服务端验证链。
2. 工作良好：按“先服务端权限契约、再原生状态机、最后乱序与边界测试”推进，能较早发现项目隔离和共享实体风险。
3. 阻塞与不足：当前无外部阻塞；部门通用列表虽已有项目过滤和存储层三级校验，但原生端缺少 scoped options、树形表达和专用表单，通用 JSON 行展示不可验收。
4. 调整方式：本轮继续使用专用页面而非扩张通用 CRUD；服务端显式返回当前操作者可见部门及权限，客户端只负责项目切换、层级展示和提交 ID。
5. 下一优先级：补部门 options/行范围契约，完成项目选择与三级树 CRUD，再覆盖项目切换和 mutation callback 乱序。
