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

## 行级数据范围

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
