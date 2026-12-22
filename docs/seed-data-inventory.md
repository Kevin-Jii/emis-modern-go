# EMIS 种子数据清单与清库重建顺序

> 盘点范围：后端迁移 `migrations/`（platform 根目录 + emergency/firstaid/aesthetic/forms 子目录）中的 INSERT 种子，
> 以及运行时代码种子（`internal/store/store.go` 的 `Seed` / `finalizeAuthorizationSeed` / `ensurePatientMenu`、
> 手术/疾病字典自动初始化、护理打印内置模板）。
> 注意：本文基于 VM 克隆盘点，克隆迁移到 platform 090 / emergency 004 / firstaid 002 / aesthetic 016 / forms 003；
> Mac 上更新的迁移（如 101 菜单 layout 种子）清库前须按同样口径复核一遍。
> **本文只做清单，不执行清库。**

> **2026-12-21 种子路径修复**：项目（2001705/manager/first-aid-web/dynamic-form-web）
> 与平台管理员角色已前置种入迁移 001（在 003 起菜单/应用种子之前），
> Store.Seed 项目/角色插入改 ON DUPLICATE KEY 幂等（防与 001/077 冲突）；
> 新增迁移 102 对账补种（项目/院区绑定/种子角色/permissions 行/
> campus:summary:read 汇总角色/049+054 应用菜单补种/空 permission_module
> 对齐/管理员 RBAC 行/layout 自愈），存量库跑 102 即可自愈，
> 清库重建按原顺序跑全迁移即可，不再依赖 Seed 时序。

## 一、结论先行

1. **种子几乎全在 platform 库**（emis_auth）：菜单、应用中心、院区、项目、字典、知识库、权限。
   emergency / firstaid / forms 三个业务库迁移**没有任何 INSERT 种子**（纯建表+加列），清掉重跑迁移即恢复。
   aesthetic 库只有 2 处种子（门店平台映射、组织基础），且是条件插入，清库可丢。
2. **管理员账号不在迁移里，在运行时代码里**：`Store.Seed` 仅当 `users` 表为空时自动创建
   部门「急诊管理中心」+ 用户 `admin`（密码取配置 `dev_password`，为空默认 `admin123`）+
   平台管理员角色（project_id=0, role_key=admin）+ 4 个示例项目 + 院区绑定。
   所以清库后**只要 users 表为空并重启 platform，管理员会自动回来**；反之 users 非空时不会补建。
3. **平台菜单、示例院区在迁移 001**，重跑迁移自动恢复，不用手工保留。
4. 真正清库会丢且**不会自动回来**的是运营期积累数据：真实用户/角色授权、院区与项目绑定、
   菜单院区标签、字典/知识库内容、文书模板、动态表单定义、业务数据。清前必须备份（见第五节）。

## 二、按库清单

### 1. platform 库（emis_auth，根目录 migrations/001–090+）

| 类别 | 表 | 来源迁移 | 内容 | 清库后恢复方式 |
|---|---|---|---|---|
| 院区 | campuses | 001 | 示例院区 code=00000001 | 重跑迁移自动恢复 |
| 院区-项目绑定 | campus_projects | 001、077、085 + 运行时 Seed | 示例院区绑急诊/manager/急救/动态表单/医美项目 | 迁移+Seed 自动恢复示例绑定；真实院区绑定需重配 |
| 平台菜单 | platform_menus | 001、064、067、069 | 院区配置/项目管理/菜单管理/用户/角色/部门/字典/文件/配置/日志 + 知识库/手术疾病字典/药品 | 重跑迁移自动恢复，**必须保留类** |
| 权限码 | permissions、role_permissions | 001、064、069 + finalizeAuthorizationSeed | 平台权限码、developer 角色两条通配权限 | 迁移+启动自动恢复 |
| 项目菜单 | project_menus | 003、012、014–023、026、043、045、046、055、058、060、063、070、073–076、078、080、082、084–086 等 37 处 | 急诊各模块菜单（登记/分诊/群伤/绿色通道/护士站/医生站/护理/文书/通知/时间轴等） | 重跑迁移自动恢复（依赖项目 system_id 匹配） |
| 应用中心 | project_business_applications | 049、050、054、061、074、084 | 预检分诊/评分表单/留观/协同/医美等业务应用 | 重跑迁移自动恢复 |
| 应用菜单 | project_business_application_menus | 049、050、054、055、058、060、061、063、074、075、084 等 16 处 | 应用内菜单/目录/按钮（含急诊首页大屏、预检登记的 layout 种子在更新迁移中） | 重跑迁移自动恢复 |
| 角色-菜单授权 | role_menu_permissions | 058、060、061、073–075、084 等 12 处 | 种子菜单的默认授权 | 重跑迁移自动恢复；真实角色授权需重配 |
| 项目 | projects | 077 + 运行时 Seed | 急救/动态表单项目（迁移）、急诊综合/项目管理/急救中心/动态表单（Seed） | 迁移+Seed 自动恢复示例项目；base_url 需按环境改 |
| 角色 | roles | 084 + 运行时 Seed/finalize | 医美角色（迁移）；平台管理员 admin、平台开发者 developer（运行时） | 启动自动恢复 |
| 字典 | project_dictionary_types/items、dict_types/dict_data | 007、070 | 项目字典、医嘱字典类型与数据 | 重跑迁移恢复种子部分；运营维护的字典内容丢失 |
| 知识库 | knowledge_bases、knowledge_base_nodes | 067 + 运行时 Ensure | 手术字典/疾病字典库与根节点 | 迁移+访问时自动初始化；字典条目内容丢失 |
| 旧路由 | emis_module、emis_route | 002、019 | 老系统模块/路由兼容 | 可清（历史兼容，新部署可不保留） |
| 业务规则种子 | triage_timeout_rules、quality_indicator_*、registration_*、room_observation_beds | 008、045、046、056 | 分诊超时规则、质控指标、登记结局、留观床位 | 重跑迁移恢复默认规则；床位等现场数据需重配 |
| 动态表单 | dynamic_form_global_survivors_081（临时表） | 081 | 全局表单定义迁移中间表 | 可清；表单定义本身在 forms 库/平台表，见下 |
| 时间轴模板 | timeline_definitions | 087 | 演示时间轴模板 | 可清（演示数据） |
| 医美对账临时表 | aesthetic_project_target、erroneous_aesthetic_roles | 085 | 医美项目范围对账中间表 | 可清 |

运行时代码种子（不在迁移里，清库后靠启动/访问自动恢复）：

| 种子 | 触发条件 | 内容 |
|---|---|---|
| `Store.Seed` | users 表为空时 platform 启动 | 部门「急诊管理中心」、admin 用户（密码=dev_password 或 admin123）、平台管理员角色、4 示例项目、示例院区绑定 |
| `finalizeAuthorizationSeed` | 每次 platform 启动 | admin 角色置 is_admin/ALL 数据范围、developer 角色+两条通配权限、部门编码回填 |
| `ensurePatientMenu` | platform 启动 | 急诊项目（system_id=2001705）患者列表菜单 |
| 手术/疾病字典 Ensure | 访问字典接口/建项目 | 每项目手术、疾病字典库与根节点 |
| 护理打印内置模板 | 护理打印且无用户模板 | NURSING_* 默认文书模板（用户自建模板优先） |

### 2. emergency 库（migrations/emergency/001–004）

无 INSERT 种子。001 基线建表、002 院区列、003/004 文书编辑器列。
清库重跑迁移即恢复结构；患者/登记/分诊/文书记录与模板等运营数据全部丢失，需备份。

### 3. firstaid 库（migrations/firstaid/001–002）

无 INSERT 种子。清库重跑迁移恢复结构；院前患者就诊数据丢失。
注意：动态表单旧表曾在此库，forms 独立后旧表保留回滚，清库前确认不再需要。

### 4. aesthetic 库（migrations/aesthetic/001–016）

| 表 | 来源 | 说明 |
|---|---|---|
| aesthetic_store_platform_mappings | 012 | 门店-平台映射种子（条件插入） |
| aesthetic_organizations | 014 | 组织基础种子 |

其余纯建表/加列。客户/预约/订单等运营数据清库丢失，需备份。

### 5. forms 库（migrations/forms/001–003）

无 INSERT 种子。动态表单定义与填报记录清库丢失——**表单定义是运营资产，清前单独导出/备份**。

## 三、必须保留 vs 可清

**必须保留（系统能登录能管的基础，清后靠自动恢复也要确认到位）**

- 管理员账号与平台管理员角色：靠 Seed 自动重建，前提 users 表为空 + dev_password 已配置；
  清后第一件事改 admin 密码。
- platform_menus 平台菜单、permissions 权限码：迁移重建。
- 示例院区与项目绑定：迁移+Seed 重建，之后改成真实院区/项目与 base_url。

**可清（清后自动恢复或本就是演示/兼容数据）**

- 全部 project_menus / 应用中心菜单种子（迁移重建）。
- emis_module、emis_route 旧路由兼容、timeline 演示模板、081/085 临时对账表。
- emergency/firstaid/forms/aesthetic 业务库结构（迁移重建）。

**清了就没、必须先备份再决定**

- 真实用户、角色、角色-菜单授权、部门、用户院区归属、菜单/角色/部门院区标签。
- 数据字典、知识库、手术/疾病字典、药品等平台七类数据内容。
- 文书模板、动态表单定义（forms 库）、文件管理元数据（文件本体在 platform-files 卷）。
- 五库全部业务数据（患者、客户、订单、填报记录、审计日志）。

## 四、清库后重建顺序

1. **备份**：五库 mysqldump + platform-files 卷 + 服务器 config/.env.prod/certs 目录，校验备份可恢复。
2. **停服务**：五服务容器停（platform 最后停/最先起），避免清库期间写入。
3. **删库重建**：drop 五库后按各库迁移目录分别跑 migrate
   （platform 根目录、emergency/firstaid/aesthetic/forms 各子目录，**切勿混目录**，
   混跑根迁移到业务库会因种子引用平台表失败——2026-12-17 切换时已实测）。
   顺序：platform → emergency → firstaid → aesthetic → forms。
4. **起 platform**：触发 Seed（建 admin/示例项目）+ finalizeAuthorizationSeed；
   登录验证 admin、平台菜单、示例院区。
5. **改基础配置**：admin 改密码；项目 base_url 改生产地址；建真实院区并绑项目；
   按院区三级顺序配置：院区绑项目 → 菜单打标签 → 用户配归属 → 角色/部门打限定 → 汇总单独授权。
6. **起业务服务**：emergency/firstaid/aesthetic/forms force-recreate，healthz 全绿；
   注意 aud 含 emis-forms，forms 上线后用户需重新登录。
7. **恢复运营资产**（如需）：导入字典/知识库/文书模板/动态表单定义备份，核对文件卷。
8. **验收**：登录跳板、急诊首页大屏/预检全屏、护理打印、编辑器、院区切换隔离。

## 五、清库前检查单

- [ ] 五库备份完成并抽查可恢复（表数/行数）
- [ ] platform-files 卷、certs、config/.env.prod 已备份
- [ ] dev_password 已确认（决定清后 admin 初始密码）
- [ ] Mac 最新迁移（090 之后，如 101 菜单 layout）已纳入重跑范围
- [ ] 动态表单定义、文书模板、字典内容是否需要导出保留已拍板
- [ ] 停机窗口与通知已安排（清库期间五服务不可用）
