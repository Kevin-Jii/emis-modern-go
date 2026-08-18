<!--
文件名称：permissions.md
功能说明：说明权限域、项目隔离、操作位掩码、数据范围和授权委托规则。
Git 用户：Sigma <jeckwell@126.com>
记录时间：2026-07-29 03:22:48 +0800
-->

# 权限模型

## 权限流程图

流程图源文件和渲染图片位于：

- [permission-flow.mmd](diagrams/permission-flow.mmd)
- [permission-flow.png](assets/permission-flow.png)

![EMIS 权限流程图](assets/permission-flow.png)

## 权限域

- `SYSTEM`：全局用户身份、院区配置、项目接入、认证平台菜单、字典、文件和审计等平台资源，权限格式为 `system:{resource}:{action}`。
- `PROJECT`：指定 `project_id` 内的角色、部门、项目菜单和业务操作，管理权限格式为 `project:{resource}:{action}`。
- 超级管理员使用 `*:*:*`；项目管理员只获得当前项目的 `project:*:*`，不会获得认证平台权限。
- 平台开发者可维护 `system:projects:*` 和 `system:project-menus:*`，但不能维护仅限超级管理员的院区配置。

## 用户权限装载

每次通过 Token 恢复用户时，Store 会装载当前时刻有效的：

- 用户角色和角色层级；
- 平台权限和项目权限；
- 项目菜单按钮授权及权限掩码；
- 角色数据范围及部门绑定；
- 角色、用户角色、菜单授权和委托关系的 `valid_from` / `valid_until`。

项目权限按 `project_id` 分组，授权一个项目时不会把另一个项目的角色和菜单权限合并进来。

## 菜单与按钮

- 平台菜单来自 `platform_menus`，由 `/api/v1/portal/menus` 返回。
- 项目菜单来自 `project_menus`，由 `/api/v1/projects/{projectId}/session` 返回。
- 后端先过滤 `visible`、`status` 和当前用户可访问范围；目录、页面和按钮分别由 `M`、`C`、`F` 标识。
- 菜单目录编码用于导航，按钮权限必须读取 `buttonPermissions` 或项目权限集合，不能只根据菜单标题判断。

## 应用中心权限

项目应用中心来自 `project_business_applications` 和 `project_business_application_menus`，与认证平台 `platform_menus`、项目 RBAC `project_menus` 分开存储。应用目录读取要求当前用户是项目成员；应用内菜单的 `permission_module` 非空时，还要求该项目业务模块的 Query 位。

应用和应用内菜单配置统一使用业务模块 `APPLICATION_CENTER_CONFIG`：Query 查看全部启停配置，Create 新增应用或菜单，Update 修改并排序，Delete 删除。项目管理员自动通过；普通角色需要在项目权限中显式授予对应位。配置菜单只保存前端组件白名单键，不授予执行任意组件或外部地址的能力。

Create 位同时允许读取跨院区应用配置目录并复制到当前项目。该例外只覆盖应用、菜单树、按钮权限和来源院区/项目名称；患者、用户、角色及其他业务数据仍严格按项目隔离。复制生成新的目标项目 ID，权限模块和按钮编码在鉴权时使用目标 `project_id`，不会继承源院区角色授权。

## 业务权限位

业务权限由后端生成，格式为：

```text
{project_id}:{MODULE_CODE}:{binary_mask}
```

| 动作 | 位 | 十进制值 |
| --- | ---: | ---: |
| 查询 | `1 << 0` | 1 |
| 新增 | `1 << 1` | 2 |
| 修改 | `1 << 2` | 4 |
| 删除 | `1 << 3` | 8 |
| 导出 | `1 << 4` | 16 |
| 导入 | `1 << 5` | 32 |
| 审核 | `1 << 6` | 64 |

例如 `101:PATIENT:0011` 表示项目 101 的患者模块拥有查询和新增权限。自定义按钮不使用位掩码，格式为 `{project_id}:{MODULE_CODE}:{CUSTOM_ACTION}`，例如 `101:PATIENT:PRINT_LABEL`。

输液贴使用独立模块 `NURSE_INFUSION_LABEL`：Query 位查询 HIS 标签，Update 位调整处方排序，Export 位预览或提交打印。后端在排序和打印前按 `projectId`、部门范围和本人范围重新查询目标处方；浏览器传入处方号不能绕过行级权限。超级管理员仍按当前项目拥有全部操作位。

评分评估使用独立模块 `GRADEFORMS`：Query、Create、Update、Delete 分别控制量表列表/详情、新增、修改和删除。每条 `gradeform_records` 记录保存 `project_id`、真实患者 `emg_seq`、`department_id`、`owner_user_id` 和 `version`；后端在数据库查询和写入前同时应用项目与行级数据范围，前端传入患者序号或记录 ID 不能绕过范围校验。

## 行级数据范围

Document Center 的业务权限模块为 `DOCUMENT_CENTER`。权限码示例：`101:DOCUMENT_CENTER:0001`（查询）、`101:DOCUMENT_CENTER:0010`（新增）、`101:DOCUMENT_CENTER:0100`（修改），以及 `101:DOCUMENT_CENTER:PUBLISH`、`101:DOCUMENT_CENTER:PERMISSIONS`、`101:DOCUMENT_CENTER:RENDER` 三个自定义操作。请求还必须属于 URL 中的同一 `projectId`，服务端不会跨项目合并角色或读取模板、文书和渲染任务。

`roles.data_scope` 支持：

- `ALL`：当前项目全部数据；
- `DEPARTMENT_TREE`：指定部门及其子部门；
- `DEPARTMENT`：指定部门；
- `CUSTOM`：指定部门集合；
- `SELF`：当前用户本人负责的数据。

患者列表会在数据库查询阶段应用行级范围，不能先查询全部数据再由前端裁剪。

## 委托授权

角色通过 `parent_role_id` 和 `role_delegations` 形成委托链。拥有 `can_delegate` 的角色只能管理可达的下级角色，并且不能下放：

- 自己没有的菜单或操作位；
- 超出自己数据范围的部门；
- 超过父角色有效期的时间范围；
- 循环的父子角色关系。

角色授权表为 `role_menu_permissions`，部门绑定表为 `role_departments`，成功写操作记录到 `audit_logs`。

## 知识库部门权限

知识库维护使用平台权限 `system:knowledge-base:{action}`。知识库数据仍按 `project_id` 隔离，平台管理页面选择项目后才能维护分类、节点、选项和部门授权。

`read` 允许打开管理页面和导出知识库/节点选项，`update` 允许通过 Excel 覆盖现有知识库或节点选项，导入时创建新知识库或新节点还必须拥有 `create`。页面最多接受 8 个 XLSX 文件，导入和导出均写入审计日志。部门知识库绑定由 `update` 控制，服务端不接受跨项目的部门或知识库 ID。

业务读取不复用角色数据范围推导授权，而是读取显式关系表 `department_knowledge_bases`：普通用户只能使用与本人 `dept_id` 精确绑定的启用知识库，未绑定时默认拒绝；平台管理员和当前项目管理员可读取当前项目全部启用知识库。部门授权不能跨项目绑定，服务端写入前会同时校验部门和知识库的项目归属。
