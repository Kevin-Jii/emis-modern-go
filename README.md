# EMIS 主身份认证平台后端

这是 EMIS 的统一身份认证与项目管理单体应用，使用 Go + MySQL。页面由 Templ 在 Go 服务端渲染，HTMX/Alpine.js 负责局部交互，Tailwind CSS 负责样式；旧 SSO 和 JSON API 仍保留兼容。

## 快速启动

需要本机安装 Go 1.26+、Docker 和 Docker Compose。

```bash
docker compose up -d mysql
go mod tidy
go run ./cmd/server
```

开发环境热更新：

```bash
./scripts/dev.sh
```

该命令会同时监听 Go、Templ 和 Tailwind CSS。Go 代码或生成的 Templ 代码变化会自动重新编译并重启服务；Templ 模板和 CSS 变化会自动生成对应文件。脚本会优先使用本机 `air`，未安装时自动通过 `go run github.com/air-verse/air` 使用固定版本，不需要手动修改 `go.mod`。

如果 `8921` 已被其他服务占用，可以使用备用端口：

```bash
EMIS_AUTH_PORT=8931 ./scripts/dev.sh
```

默认服务地址：`http://127.0.0.1:8921`

默认开发账号：`admin / admin123`

访问页面：

```text
http://127.0.0.1:8921/login
```

健康检查：

```bash
curl http://127.0.0.1:8080/healthz
```

配置文件为 [config/config.yaml](/Volumes/Application%20projects/project/emis-Unified-go/config/config.yaml)，示例模板为 [config/config.example.yaml](/Volumes/Application%20projects/project/emis-Unified-go/config/config.example.yaml)。数据库表结构位于 [migrations/001_init.sql](/Volumes/Application%20projects/project/emis-Unified-go/migrations/001_init.sql)。

## 新平台 API

- `POST /api/v1/auth/login`
- `GET /api/v1/auth/me`
- `POST /api/v1/auth/logout`
- `GET /api/v1/portal/menus`
- `GET|POST /api/v1/projects`
- `PUT|DELETE /api/v1/projects/{projectId}`
- `GET /api/v1/projects/{projectId}/session`
- `GET|POST /api/v1/projects/{projectId}/menus`
- `PUT|DELETE /api/v1/projects/{projectId}/menus/{menuId}`
- `GET /api/v1/projects/{projectId}/patients`
- `GET /api/v1/projects/{projectId}/patients/fields`
- `GET /api/v1/admin/resources`
- `GET|POST /api/v1/admin/{resource}`
- `PUT|DELETE /api/v1/admin/{resource}/{id}`

完整的 OpenAPI 3 文档见 [docs/openapi.yaml](/Volumes/Application%20projects/project/emis-Unified-go/docs/openapi.yaml)。服务启动后可访问 `http://127.0.0.1:8921/swagger/` 使用 Swagger UI，原始规范地址为 `http://127.0.0.1:8921/docs/openapi.yaml`；实际地址会根据当前监听端口打印到控制台。统一管理资源支持 `campuses`、`users`、`roles`、`departments`、`dictionaries`、`dictionary-items`、`files`、`configs`、`logs`；审计日志只读。

院区配置页面 `/campuses` 及 `campuses` 管理资源仅超级管理员可用。院区 `code` 是后端随机生成的唯一 8 位纯数字，不能由前端填写或在更新时覆盖。一个院区通过 `campus_projects` 绑定多个项目，只有绑定到启用院区且当前用户拥有项目权限的项目才会显示在工作台。新增项目的 `code` 和 `systemId` 也由后端自动生成，后续更新不会修改这些标识。

### 分层 RBAC 与权限域

权限域严格分为两类：

- `system:{resource}:{action}`：认证平台权限，用于全局用户身份、院区配置、项目接入、系统配置、字典、文件和审计等平台资源。
- `project:{resource}:{action}`：项目管理权限，只在当前 `project_id` 生效，用于项目角色和部门。

`*:*:*` 只授予平台超级管理员。平台开发者角色拥有 `system:projects:*` 与 `system:project-menus:*`，可维护项目接入和项目菜单，但不能维护院区。项目管理员自动获得当前项目的 `project:*:*`，只能把项目已有菜单分配给角色，不会获得认证平台权限。科主任、护士长等角色通过 `roles.parent_role_id` 和 `role_delegations` 形成委托链；拥有 `can_delegate` 的角色只能维护自己的下级角色，并且只能下放自己已有的菜单权限、操作位和部门数据范围。

业务权限码由后端生成：

```text
{project_id}:{MODULE_CODE}:{permission_mask}
```

权限掩码使用 `BIGINT UNSIGNED` 保存，当前标准位为：查询 `1 << 0`、新增 `1 << 1`、修改 `1 << 2`、删除 `1 << 3`、导出 `1 << 4`、导入 `1 << 5`、审核 `1 << 6`。二进制显示至少保留四位，例如仅查询为 `0001 / 1`、新增加查询为 `0011 / 3`、当前标准全权限为 `1111111 / 127`。自定义按钮使用 `{project_id}:{MODULE_CODE}:{CUSTOM_ACTION}`，完整编码不由前端填写。

角色授权保存在 `role_menu_permissions`，部门绑定保存在 `role_departments`，委托关系保存在 `role_delegations`。`roles.data_scope` 支持 `ALL`、`DEPARTMENT_TREE`、`DEPARTMENT`、`CUSTOM`、`SELF`；角色、用户角色关系、菜单授权和委托关系均支持生效与失效时间。写操作成功后继续记录到 `audit_logs`。

### 院区、项目与权限隔离

`campuses.campus_id` 是院区 ID，`campus_projects` 只负责院区与项目的绑定。`projects.project_id` 是项目权限边界；`project_menus`、`roles`、`departments` 和相关授权表都按项目隔离。认证平台菜单与权限由 `platform_menus`、`permissions`、`role_permissions` 管理；项目菜单与按钮由 `project_menus`、`role_menu_permissions` 管理，两套授权不会混用。

工作台点击项目会在新浏览器标签页打开业务项目，并携带 `access_token`、`project_id` 和 `systemid`。业务项目可调用 `GET /api/v1/projects/{projectId}/session` 获取当前登录用户在该项目内的角色、菜单、路由、按钮权限码和数据范围。

部门管理按项目维护最多三级结构。页面通过部门树选择上级部门，一级部门的 `parentId=0`；三级部门不能再添加下级，编辑时不能选择当前部门或其子孙节点，后端会重复校验深度和循环关系。

`auto_migrate: true` 时，Go 服务会补齐院区项目绑定、项目作用域、角色层级、时间策略和权限位字段；完整的新库结构仍以 [migrations/001_init.sql](/Volumes/Application%20projects/project/emis-Unified-go/migrations/001_init.sql) 为准。

### 单体前端

默认页面路由由 Go 服务直接提供：`/login`、`/dashboard`、`/logout`。页面模板位于 [frontend/views](/Volumes/Application%20projects/project/emis-Unified-go/frontend/views)，静态资源位于 [frontend/static](/Volumes/Application%20projects/project/emis-Unified-go/frontend/static)，启动 `go run ./cmd/server` 时前后端同时部署。

平台底部菜单来自 `platform_menus` 表，初始化 SQL 位于 [migrations/001_init.sql](/Volumes/Application%20projects/project/emis-Unified-go/migrations/001_init.sql)。新增或调整菜单后无需改模板，菜单会按当前用户的 `permission_code` 自动过滤；“院区配置”入口额外强制要求超级管理员身份。

页面样式源文件位于 `frontend/styles/index.css`。手动生成 Templ 和 Tailwind 资源：

```bash
templ generate
cd frontend
npm run css:build
```

## 旧 EMIS 兼容接口

当前 `emis-Unified` 使用的基础认证接口可以直接访问：

- `POST /cdr/emis/sso/getToken.json`
- `POST /cdr/emis/sso/check.json`
- `POST /cdr/emis/sso/exit.json`
- `POST /cdr/emis/sso/getSystemPermission.json`
- `POST /cdr/emis/sso/getSsoSystemByEmpidAndSystemidDtoWbXt.json`
- `POST /cdr/emis/emrbase/freeLogin.json`
- `POST /cdr/emis/zgxx/queryZgxx.json`
- `POST /cdr/emis/nrsconsent/getEmpType.json`
- `POST /cdr/emis/ca/sign/createAuth.json`
- `POST /cdr/emis/ca/sign/authVerify.json`
- `POST /cdr/emis/ca/sign/saveAuthResult.json`
- `POST /cdr/emis/emg/getemplistbypage.json`
- `POST /cdr/emis/emg/getemplistbypageEmgDatAsc.json`
- `POST /cdr/emis/emg/getLqEmgListByPageAndConditons.json`
- `POST /cdr/emis/emg/pageLgLqPatient.json`

旧接口会根据 `systemid` 找到项目，并从 `project_menus` 生成现有前端需要的 `data.menuDTO.menuList` 和 `buttonList`。

## 当前边界

患者列表已作为第一个业务领域接入：接口和字段契约见 [docs/patient-list.md](/Volumes/Application%20projects/project/emis-Unified-go/docs/patient-list.md)，查询权限使用 `{project_id}:PATIENT:{permission_mask}`，数据行继续受角色数据范围限制。其余患者详情、医嘱、护理和报表接口仍属于后续领域服务，不在本次列表接口范围内。

`dev_password` 和明文模拟账号只用于本地启动。生产环境需要替换为正式密码管理、验证码、Token/Redis 会话、对象存储和医院统一身份源。
