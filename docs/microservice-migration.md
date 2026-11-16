# 微服务迁移说明

## 决策

项目采用“模块化单体到粗粒度服务”的渐进迁移，不进行一次性重写。代码暂时保留在一个仓库中，但服务必须具备独立入口、配置、身份边界、迁移责任和部署生命周期。

当前交付建立了可运行的服务边界，尚未完成所有业务代码和数据的物理迁移。每一步的实际状态如下（截至 2026-11-16）。

## 五步执行状态

| 步骤 | 已落地 | 后续工作 |
| --- | --- | --- |
| 1. 边界治理 | 新增服务 profile、共享宿主、业务 `OpenBusiness` 和架构边界测试；新增业务应经 application service/repository | 逐个消除 HTTP Handler 对巨型 Store 的直接调用；拆分全局 model 和 Store 实现 |
| 2. 平台认证协议 | 平台签发 Ed25519 JWT，发布 JWKS 和 `/oauth2/introspect`；业务使用远程身份验证器和服务凭据 | 增加密钥轮换、本地 JWKS 验签缓存、凭据轮换和可观测性 |
| 3. 急救独立运行 | `cmd/firstaid` 在 8923 独立启动；平台保留原路径代理；业务进程不执行平台迁移或 Seed；独立库 `emis_firstaid`、`migrations/firstaid`、Compose 迁移作业和最小权限账号；存量数据用 `cmd/split-shared-db` 拷出 | 实现患者交接 Outbox/API 和数据回填 |
| 4. 急诊独立运行 | `cmd/emergency` 在 8922 独立启动；平台保留原路径代理；业务进程不执行平台迁移或 Seed；独立库 `emis_emergency`、`migrations/emergency`、Compose 迁移作业和最小权限账号；存量数据用 `cmd/split-shared-db` 拷出 | 继续把共享 Store 拆到领域 repository；用平台 API/事件补齐字典、部门目录、人员候选和危急值通知；收紧服务路由 |
| 5. 医美独立服务 | `cmd/aesthetic` 在 8924 独立启动，接入平台身份协议和项目文件服务；独立 `migrations/aesthetic`（001–015）和数据库编排；门店与组织、客户、预约、咨询方案、订单收款与退款、治疗与知情同意、随访、日结、报表和 Excel 导入 API | 上线前按 [切换 Runbook](aesthetic/cutover-runbook.md) 通过全量演练和核对门槛；库存采购、营销自动化、独立会员体系和绩效提成属于后续领域 |

因此，步骤 3 和 4 的独立数据库切片已经落地，四个进程各自连接自己的数据库。共享 Store 代码、患者交接 Outbox、JWKS 本地缓存等仍未完成。步骤 5 的首期 API 已落地，代码落地不等于已完成上线切换。

### 急诊与急救的独立库基线

`migrations/emergency` 和 `migrations/firstaid` 各有一份 `001_baseline.sql`，记录历史共享库迁移全部执行后服务自有表的最终结构，并作为新库 Goose 台账的第 1 版。`project_id`、`user_id`、`department_id` 和 `role_id` 只作为外部稳定标识保存，不建跨库外键；平台表以及菜单、权限 Seed 留在根 `migrations`。

Makefile 提供 `emergency-migrate-*` 和 `firstaid-migrate-*`；Compose 的 `services` / `databases` profile 会启动 `mysql-emergency`、`mysql-firstaid` 及对应迁移作业。急诊和急救进程通过 `EMIS_EMERGENCY_MYSQL_DSN` / `EMIS_FIRSTAID_MYSQL_DSN` 或 `mysql.service_databases` 打开自己的库，启动路径仍强制使用 `OpenBusiness`。

存量数据搬迁：

1. 先备份共享库（通常仍名为 `emis_auth`），再为新库执行对应服务的 `make *-migrate-up`。
2. 使用 `go run ./cmd/split-shared-db --source ... --emergency ... --firstaid ...` 按表清单复制数据。工具不会修改或删除源库；目标表已有行时必须显式加 `--force` 才会先清空目标表。
3. `audit_logs` 不复制：历史审计留在平台库，新的服务审计写入各自库的 `audit_logs`。
4. 拷贝后会尝试从源库的 `users` / `departments` 回填急诊 `personnel_staff_profiles` 的 `employee_no`、`department_name`、`role_keys`。依赖 `projects` 或 `patients` 的配置回填仍未自动补齐，需要后续迁移或平台 API。
5. 平台继续对 `emis_auth` 执行根目录历史迁移，因此旧共享库中可能残留已搬出的业务表；不要自动 DROP，确认业务切换后再人工清理。

## 过渡部署

```mermaid
flowchart TB
    Platform[emis-platform] --> PlatformDB[(emis_auth 平台库)]
    EmergencyMigration[急诊迁移作业] --> EmergencyDB[(emis_emergency)]
    Emergency[emis-emergency] --> EmergencyDB
    FirstAidMigration[急救迁移作业] --> FirstAidDB[(emis_firstaid)]
    FirstAid[emis-firstaid] --> FirstAidDB
    AestheticMigration[医美迁移作业] --> AestheticDB[(emis_aesthetic)]
    Aesthetic[emis-aesthetic] --> AestheticDB
```

- 平台库迁移只能由平台部署前迁移作业（或本地平台进程的 `auto_migrate`）执行。根目录 `migrations/` 仍只作用于 `emis_auth`。
- 急诊、急救、医美各自使用独立 DSN、账号、迁移目录和 Goose 台账。业务应用进程不承担迁移职责，启动路径强制使用 `OpenBusiness`（医美同样由迁移作业负责）。
- 生产禁止四个进程共用高权限数据库账号。至少为平台迁移、平台运行、急诊运行、急救运行和医美迁移分别配置最小权限账号。

## 生产门槛

上线多进程前至少满足：

1. 使用秘密管理系统注入稳定的 `EMIS_AUTH_SIGNING_PRIVATE_KEY` 和随机的 `EMIS_AUTH_INTROSPECTION_SERVICE_TOKEN`。
2. 为平台和业务配置 TLS、请求超时、连接池、健康探针、结构化日志、指标和告警。
3. 平台代理与业务服务传递同一个 `X-Request-ID`，日志能够串联一次跨服务请求。
4. introspection 失败采取明确的 fail-closed 策略；超时和有限重试不会放大平台故障。
5. 数据迁移先备份、校验、双读或影子比对，再切流；不得在业务高峰直接搬表。
6. 急救到急诊的患者交接具备全局交接 ID、幂等处理、重试、死信处理和审计记录。

## 表所有权

平台库（默认名 `emis_auth`）保留身份、授权和项目元数据：`users`、`user_roles`、`roles` 及角色授权表、`permissions`、`platform_menus`、`project_menus`、`projects`、`campuses`、`campus_projects`、`departments`、`auth_tokens`、`configs`、`files`、`dict_types`、`dict_data`、`project_dictionary_*`、`project_business_application*`、`user_notifications`、`knowledge_base*`、`department_knowledge_bases`、`emis_module`、`emis_route`，以及平台自己的 `audit_logs`。

急诊库 `emis_emergency` 拥有：`patients`、挂号与预检相关表、分诊超时规则、群伤、设备、护士/医生工作站记录、文书中心、评分表、基础数据、人员排班、质量指标、登记修改与转归、留观床位、会诊登记、健康宣教、药品与医嘱目录、急诊协同和时间轴定义，以及服务本地 `audit_logs`。

急救库 `emis_firstaid` 拥有：`first_aid_patients`、`first_aid_encounters`、`first_aid_encounter_events`、`first_aid_dynamic_forms`、`first_aid_dynamic_form_records`，以及服务本地 `audit_logs`。动态表单仍由急救进程提供，急诊通过平台代理访问，不直连急救库。

医美库 `emis_aesthetic` 的表所有权见 `migrations/aesthetic`。跨服务引用只保存 `project_id`、`user_id`、`department_id`、`role_id` 等稳定外部标识，禁止新建跨库外键。

完整表清单以 `internal/migration/ownership.go` 和各服务 baseline 为准。

## 后续工作

1. 用平台 API 或事件补齐急诊对项目字典、部门目录和人员候选的只读查询，以及危急值通知写入。
2. 继续把共享 `internal/store` 拆到各领域 repository，避免业务 Handler 直接依赖巨型 Store。
3. 通过 Outbox 或 CDC 向只读报表库发布业务事实，财务报表不反查业务库。
4. 实现急救到急诊的患者交接 Outbox/API。
5. 观察至少一个发布周期后再下线 `cmd/server` 兼容入口和不再使用的代理路径。
