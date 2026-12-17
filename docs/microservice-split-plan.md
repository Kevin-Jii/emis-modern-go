# EMIS 微服务拆分执行方案

> 状态：方案待确认（2026-12-17 审查后落盘，未开工）
> 审查范围：后端 `emis-Unified-go`、前端 `modern-monorepo`
> 关联文档：[微服务迁移说明](microservice-migration.md)、[服务边界](service-boundaries.md)、[项目架构](architecture.md)、[权限模型](permissions.md)

## 0. 结论先行

本项目**不需要从零拆分**。当前已是「粗粒度服务」的中间形态：四个独立进程、四套独立数据库、一套统一认证服务。剩余工作是把「假独立」变成「真独立」：

1. 急诊、急救仍共用同一份巨型代码（`internal/httpapi` + `internal/store` + `internal/model`），靠路径前缀中间件分流，改一处两处都要回归部署。
2. platform 同时承担认证、网关代理、文件、通知、知识库、管理端，职责过载且是全链路单点。
3. 每个业务请求同步调一次 token introspection，无本地验签、无缓存，platform 抖动会放大到全部业务服务。

目标形态保持**四个粗粒度服务**，不继续细拆；网关职责从 platform 剥离到 nginx；前端全程零改动（同源 `/api` 不变，路由在网关层分发）。

明确不做：

- 不把急诊内部模块（挂号/分诊/工作站等）拆成独立服务，避免分布式事务。
- 不上 Kubernetes、服务网格、gRPC；服务间继续 HTTP + JSON，以 OpenAPI 为契约。
- 不拆仓库。代码边界干净之后拆仓是纯机械工作，现在拆只会拖慢迁移。
- 不预先引入消息队列。患者交接、通知先用 Outbox + 幂等 HTTP，量上来再评估。

## 1. 现状审查（2026-12-17）

### 1.1 已经做对的，不重做

| 项 | 现状 |
| --- | --- |
| 进程与端口 | `cmd/platform` 8921、`cmd/emergency` 8922、`cmd/firstaid` 8923、`cmd/aesthetic` 8924，独立入口 |
| 数据库 | `emis_auth` / `emis_emergency` / `emis_firstaid` / `emis_aesthetic` 四库，独立迁移目录（`migrations/`、`migrations/emergency`、`migrations/firstaid`、`migrations/aesthetic`），Compose 有独立 MySQL 实例与迁移作业 |
| 统一认证 | platform 签发 Ed25519 JWT，发布 `/.well-known/jwks.json`，提供 `POST /oauth2/introspect`；业务服务用 `internal/identity.RemoteVerifier` 远程验 token，不直连平台库 |
| 医美样板 | `internal/aesthetic` + `internal/aestheticapi` + `internal/aestheticstore` 三包完全独立；`cmd/aesthetic/main.go` 有优雅停机、全套 HTTP 超时、就绪探针；附件走平台文件服务客户端，只存 `fileId` |
| 前端 | `modern-monorepo` 五应用（vue3-web 急诊、doctor-remote、first-aid-web、dynamic-form-web、aesthetic-web）+ 共享包（ui-wc、ui-vue、plugin-contract/runtime、dynamic-form-vue）；全部同源 `/api` 转发到 platform 8921；`emis-frontend.conf` 已按应用分 nginx server 块 |
| 文档 | `docs/microservice-migration.md` 五步迁移说明、`docs/service-boundaries.md` 服务边界、表所有权以 `internal/migration/ownership.go` 为准 |

### 1.2 还没拆干净的，本方案要解决的

1. **急诊/急救共用巨型包**：`internal/httpapi` 103 个 Go 文件（`server.go` 68KB、`ui.go` 71KB），`internal/store` 84 个文件（`store.go` 单文件 110KB），共用 `internal/model`（43 文件）与 `internal/config`。两个进程跑同一份代码，靠 `internal/httpapi/profile.go` 的 `serviceBoundaryMiddleware` 按路径前缀拦截/代理。
2. **路由归属靠手写前缀清单**：`serviceForPath` 维护急诊/急救/医美前缀列表，未登记的新路由默认落到 platform，存在静默错路由风险。
3. **introspection 单点与延迟**：每个业务请求同步调 platform introspection，无 JWKS 本地验签、无缓存；三个业务服务共用同一个 `X-EMIS-Service-Token`，泄漏一个等于全部泄漏；`RemoteVerifier` 未透传 `X-Request-ID`，跨服务日志串不起来。
4. **platform 职责过载**：认证 + 业务反向代理（`proxyBusinessRequest`）+ 项目文件服务 + 通知中心 + 知识库 + Templ 管理端挤在一个进程。
5. **运行时不一致**：`internal/servicehost/host.go` 启动的 platform/emergency/firstaid 无优雅停机、HTTP Server 只有 `ReadHeaderTimeout`；`/healthz` 只报活，不查数据库与认证依赖（医美已有就绪探针，其余没有）。
6. **部署仍是开发编排**：`docker-compose.yml` 用 `golang:1.26` 镜像挂源码 `go run`，无生产镜像；`cmd/server` 统一进程兼容入口未下线；生产是否已真正完成分库切流待确认（见第 4 步）。
7. **跨服务协作未闭环**：急救→急诊患者交接无 Outbox/幂等 API；急诊对项目字典、部门目录、人员候选的只读查询和危急值通知写入尚无平台 API（现为降级/空结果）；动态表单表（`first_aid_dynamic_forms`、`first_aid_dynamic_form_records`）现位于急救库、由急救进程提供，但其定位已拍板为**平台共享能力**（见第 7 节），归属与实现不一致。
8. **配置未隔离**：四服务共用同一 `Config` 结构与配置文件，业务服务能读到签名私钥等平台配置项（靠约定不使用，无强制隔离）。

### 1.3 当前路由归属（源自 `profile.go: serviceForPath`）

| 归属 | 路径规则 |
| --- | --- |
| firstaid | `/api/v1/dynamic-forms*`、`/firstaid/*`、`/cdr/firstaid/*`、项目级 `/first-aid*`、`/dynamic-forms*`、`/dynamic-form-records*` |
| emergency | `/emis/*`、`/cdr/emis/*`、项目级 `/application-center*`（除 applications/catalog/copies 归 platform）、`/emergency-homepage`、`/emergency-coordination`、`/timeline-maintenance`、`/gradeforms`、`/base-data`、`/nursing-management`、`/personnel-maintenance`、`/notification-maintenance`、`/quality`、`/registration-edit`、`/pre-triage`、`/room-observation`、`/patient-operations`、`/document-center`、`/patients`、`/triage-room`、`/triage`、`/equipment`、`/nurse-workstation`、`/doctor-workstation`、`/registrations`、`/consultation-registration` |
| aesthetic | 项目级 `/aesthetic*` |
| platform | 其余全部（含 `/api/v1/auth*`、`/api/v1/projects` 本身、菜单、文件、通知、知识库、登录页、JWKS、introspection） |

## 2. 目标形态

```text
浏览器 / 旧客户端 / 桌面端
        │  同源 /api（URL 不变，前端零改动）
        ▼
   nginx（网关：按路径分发，替代 platform 内置代理）
        ├─ 认证/项目/菜单/文件/通知/知识库/登录/JWKS/introspection → emis-platform  8921 → emis_auth
        ├─ 急诊前缀、/emis/*                                       → emis-emergency 8922 → emis_emergency
        ├─ 急救/动态表单前缀                                        → emis-firstaid  8923 → emis_firstaid
        └─ 项目级 /aesthetic/*                                      → emis-aesthetic 8924 → emis_aesthetic

业务服务验 token：JWKS 本地验签（缓存）为主，introspection（短缓存）兜底实时权限
跨服务调用：幂等 HTTP API + Outbox，不跨库查询、不跨库事务、只存外部稳定 ID
```

服务职责定版：

| 服务 | 职责 | 不再承担 |
| --- | --- | --- |
| platform | 登录、Token 签发/JWKS/introspection、用户/组织/项目/角色/权限/菜单、SSO、项目文件服务、通知中心、知识库、Templ 管理端、桌面端 API、**动态表单平台（共享能力，见第 7 节）** | 业务请求代理 |
| emergency | 院内急诊全部业务（动态表单的消费方） | — |
| firstaid | 院前急救（动态表单的消费方；表单表迁出至平台） | 动态表单提供方职责 |
| aesthetic | 医美门诊（已达标，作为样板） | — |

## 3. 执行步骤

每步独立验收、独立回滚；前一步未验收不进入下一步。工时为单人估算，不含联调等待。

### 第 0 步：基线冻结（约 0.5 天）

- 把 1.3 的路由归属表写成测试：枚举全部已注册路由，断言每条都有明确归属；新增路由未登记归属时 CI 直接失败，消灭静默错路由。
- 记录四服务接口清单、各接口 p95 延迟、introspection 调用量，作为后续切流对照基线。
- 生产现状盘点（2026-12-17 服务器实测，纠正此前「systemd 四服务」的说法）：生产只有一个 EMIS 进程——`emis-go.service`（User=root，WorkingDirectory=/opt/emis-go/bin，ExecStart=/opt/emis-go/bin/emis-go），仅监听 127.0.0.1:8921，8922–8924 无进程。即生产跑的是统一进程形态（与 `cmd/server` 一致），四服务拆分**尚未在生产落地**，分库切流大概率也未发生（单 MySQL 实例 3306，待第二轮盘点确认库名）。nginx `emis-frontend.conf` 六个 server 块（18705/18706/18710/18711/18712/18921）全部 proxy 到 8921，与仓库内版本不完全一致（服务器多了 18705、无医美 18713），以服务器为准。服务器无 Docker，只有 Podman 4.9.4 + podman-compose 1.0.6 且无容器在跑——「迁 Docker Compose」实际是迁 Podman Compose，需按 podman-compose 1.0.6 的语法子集写（healthcheck/depends_on condition 等支持有限，落地前实测）。同机还跑 Nova POS、tower-go、RustFS、PostgreSQL、Redis 等，Compose 迁移不得影响它们。配置在 `/opt/emis-go/config/config.yaml`。
- 因此顺序修正：Compose 迁移不是「把四个 systemd 服务装进容器」，而是**第一次在生产把单进程拆成四容器**，与第 4 步分库切流绑定，必须先影子验证再切 nginx upstream；医美路由在统一进程下会转发到未监听的 8924，生产医美当前是否可用待确认。
- 第二轮盘点（2026-12-17）：生产二进制为 2026-07-29 构建的旧版（22MB、stripped），早于 8 月的四服务拆分代码——`/healthz` 返回旧标识 `emis-auth-platform`、`/.well-known/jwks.json` 为 404（无 JWKS/introspection），即生产代码落后仓库约 4 个月。数据库只有 `emis_auth` 一套，经公网 IP 连本机 MySQL；`auto_migrate: true`；未配置签名私钥。流量极低（日志以扫描器探活为主、偶有登录），属演示/测试级负载，迁移窗口宽松。机器 2 核 / 3.5GiB 内存 / 磁盘 40G 已用 80%（剩 7.7G），与 Nova POS、tower-go 等共机：镜像构建不在服务器上做（Mac 交叉编译 linux/amd64 二进制 + 仅运行时的瘦镜像，离线导入），容器资源设限额，MySQL 第一期继续用宿主机实例、容器经 `host.containers.internal` 连接（落地时实测连通性，不通则暂用现 DSN 地址）。

验收：归属测试覆盖全部路由；基线数据落档。
回滚：纯新增测试与记录，无回滚需求。

### 第 1 步：认证契约硬化（约 2–3 天）

先做这步，后面每一步都受益。改动集中在 `internal/identity`、`internal/platformauth` 与 platform 的 introspection/JWKS 接口。

1. **JWKS 本地验签**：`RemoteVerifier` 改为本地验签为主——启动时拉取 JWKS、按 `kid` 缓存公钥、遇到未知 `kid` 刷新一次；验签通过且未过期直接放行。
2. **introspection 降为兜底**（缓存 60 秒，已拍板 2026-12-17）：仅当业务需要实时权限/数据范围（菜单授权位、数据范围）时调用，结果按 token 哈希缓存 60 秒——即权限回收最长延迟 60 秒生效，写入 `docs/permissions.md`；管理员、财务等高危权限不走缓存、强制实时校验。缓存需防击穿（同 token 并发请求合并为一次 introspection），失败结果只缓存 5 秒。platform 不可达时，已缓存的身份可陈旧续用最长 5 分钟（期间告警），超时后 fail-closed；introspection 调用超时 2 秒、最多重试 1 次，不放大 platform 故障。
3. **服务间凭据用内网 mTLS**（已拍板 2026-12-17）：替代共享 `X-EMIS-Service-Token`。内部 CA 签发每服务一张客户端证书，服务身份写证书 SAN（如 `emis-emergency.internal`），platform 的 introspection 与服务间接口只接受持有效客户端证书的连接，并按证书身份限流、审计、单独吊销。证书有效期建议 90 天，轮换必须自动化（启动时检查剩余有效期、双证书并行期），到期监控告警提前 14 天；本地开发提供一键生成开发证书的脚本。浏览器与旧客户端不走 mTLS，仍经 nginx 网关以 Bearer Token 接入；网关到业务服务的转发可同样启用 mTLS。过渡期保留服务 token 作为回退，mTLS 全量验证后删除。
4. **aud 按服务区分**：JWT `aud` 写入目标服务，业务服务校验 `aud` 与自身匹配，防止 token 跨服务误用。
5. **密钥轮换 Runbook**：双 `kid` 并行期（新私钥签发、旧公钥保留至旧 token 全部过期），演练一次并记录。
6. **切断 model 耦合**：`internal/identity` 定义自己的 `Principal` 类型，不再返回 `model.User`；业务包只依赖 `identity` 契约。
7. **透传请求 ID**：introspection 与后续所有跨服务调用带 `X-Request-ID`。

验收：停掉 platform 后，已登录用户在缓存期内业务接口仍可用；密钥轮换不停机；吊销单个服务凭据不影响其他服务。
回滚：验签策略开关切回纯 introspection。

### 第 2 步：代码物理拆分（主体，约 2–4 周）

按医美三包样板（`<domain>` / `<domain>api` / `<domain>store`）搬迁。原则：**每次只搬一个域、只做机械移动、不改行为**，`go test ./...` 与 `go vet ./...` 全绿再搬下一个。

**2a 急救先行（最小，已有 application service）**

- `internal/httpapi/first_aid*.go` → `internal/firstaidapi`
- `internal/store/first_aid*.go` → `internal/firstaidstore`
- `internal/model/first_aid*.go` → 归入 `internal/firstaid`
- `cmd/firstaid` 改为独立装配（参照 `cmd/aesthetic/main.go`），不再走 `servicehost` + profile

**2b 急诊按域逐个搬**（建议顺序：小域热身 → 大域）

- 顺序参考：equipment → triage/群伤 → registrations → nurse/doctor workstation → document-center → patient-operations → personnel-maintenance → 其余
- 每域同步拆 `store`：`store.Store` 的该域方法迁入域 repository，Handler 依赖域 application service，不再直连巨型 Store
- `internal/model` 随域归位，剩余的才是 platform 的 model

**2c platform 收尾**

- 搬完后 `internal/httpapi` 剩余部分即 platform 自身（auth、admin、files、notifications、knowledge-base、ui、application-center 的平台部分），改名或保留均可，但不得再 import 业务域包
- 删除 `profile.go` 的 `serviceBoundaryMiddleware` 与 `Profile` 概念：每服务只注册自己的路由
- `internal/servicehost` 拆为各服务自己的装配，或保留为纯启动工具（配置/日志/停机）且不 import 业务包

**2d 配置隔离**

- `internal/config` 拆为每服务自己的配置结构；业务服务配置中删除签名私钥、平台文件目录等无关项
- 每服务独立配置文件/环境变量前缀，秘密只经环境注入

**2e 架构边界测试扩围**

- 扩 `internal/architecture/boundaries_test.go`：禁止跨服务 import（如 emergency 域包不得 import platform 的 store/httpapi，业务包不得 import `platformauth` 私钥相关代码），CI 强制

验收：改急诊代码时，急救、医美、platform 的构建依赖图中没有被改的包；任一服务可单独构建、单独部署、单独回滚；`profile.go` 已删除。
回滚：每域一个独立提交/PR，出问题 revert 该域即可，不影响已搬完的域。

### 第 3 步：网关剥离（约 1–2 天）

把 `serviceForPath` 规则翻译为 nginx location，前端与旧客户端 URL 不变。项目级路径需正则匹配项目 ID，示意：

```nginx
# 医美
location ~ ^/api/v1/projects/[0-9]+/aesthetic(/|$) {
    proxy_pass http://127.0.0.1:8924;
}
# 急救 + 动态表单
location ~ ^/api/v1/projects/[0-9]+/(first-aid|dynamic-forms|dynamic-form-records)(/|$) {
    proxy_pass http://127.0.0.1:8923;
}
location /api/v1/dynamic-forms { proxy_pass http://127.0.0.1:8923; }
location /firstaid/            { proxy_pass http://127.0.0.1:8923; }
# 急诊（前缀清单与 1.3 对齐，逐条登记）
location ~ ^/api/v1/projects/[0-9]+/(patients|triage|registrations|equipment|nurse-workstation|doctor-workstation|document-center|pre-triage|room-observation|patient-operations|base-data|gradeforms|quality|nursing-management|personnel-maintenance|notification-maintenance|registration-edit|consultation-registration|emergency-homepage|emergency-coordination|timeline-maintenance|application-center)(/|$) {
    proxy_pass http://127.0.0.1:8922;
}
location /emis/ { proxy_pass http://127.0.0.1:8922; }
# 其余全部归 platform
location /api/ { proxy_pass http://127.0.0.1:8921; }
```

注意 `application-center/applications` 等三个子路径归 platform，需在急诊规则之前单独登记；最终清单以第 0 步的路由归属表为准逐条核对，不凭记忆写。

执行方式：nginx 新规则与 platform 内置代理双跑一周，比对两边日志的路由结果一致后再切流量；切完删除 platform 的 `proxyBusinessRequest`。

验收：停掉 platform 代理后四类请求仍正确分发；platform 停机时业务接口的已登录请求不受代理影响。
回滚：nginx 配置切回全部转 8921。

### 第 4 步：数据切流核验（0.5 天核查，或一个切流窗口）

取决于第 0 步确认的生产现状，二选一：

- **已切流**：只做核查——四库行数/校验和对账、每服务独立 DB 账号且最小权限（运行账号无 DDL、迁移账号单独保管）、生产关闭 `auto_migrate`、`emis_auth` 中残留业务表清单与清理计划。
- **未切流**：备份共享库 → 各服务迁移作业建库 → `go run ./cmd/split-shared-db` 拷数（工具不删源库）→ 行数/校验和对账 → 低峰窗口切各服务 DSN → 观察一个发布周期 → 人工清理 `emis_auth` 残留业务表（禁止自动 DROP）。

验收：四服务各连各库，任一服务 DB 账号无权访问其他服务的库；备份可恢复演练通过一次。
回滚：DSN 切回共享库（源库未删，窗口期内可回退）。

### 第 5 步：跨服务协作补齐（约 1–2 周）

1. **患者交接（急救 → 急诊）**：急救侧写 Outbox 表（与业务同事务），投递器以全局交接 ID 幂等调用急诊交接 API；失败指数退避重试、超限进死信并告警；急诊消费端按交接 ID 幂等落库；全程审计。禁止跨库事务。
2. **平台只读 API**：项目字典、部门目录、人员候选由 platform 提供只读接口，业务侧带短缓存调用，替代现在的降级/空结果；接口按服务凭据鉴权。
3. **危急值通知**：急诊经 platform 通知写入 API（或 Outbox 事件）发通知，不再直写平台表。
4. **动态表单平台化**（已拍板：平台共享能力，每个项目可调用，并封装独立组件库供第三方医院使用，详见第 7 节）：表单定义/记录表从急救库迁入平台（独立 schema 或独立库 `emis_forms`），接口归 platform，急诊/急救/医美均为消费方；路由归属表与 nginx 规则同步把 dynamic-forms 前缀改归 platform。
5. **报表**：经 Outbox/CDC/ETL 进只读分析库，不跨业务库联表；涉及收费/退款/结算时另建财务服务，不塞进现有四服务。

验收：交接全链路幂等（重复投递不产生重复患者）；platform 只读 API 上线后急诊无降级空结果；动态表单接口与数据归 platform，急诊/急救经平台接口读写表单与记录。
回滚：交接投递器可暂停，Outbox 数据不丢，恢复后继续投递。

### 第 6 步：生产化（约 1 周）

1. **systemd → Docker Compose 迁移**（已拍板，可提前到第 1 步并行，不依赖代码拆分——先把现有二进制原样装进容器）：
   - 仓库现状：无 Dockerfile、无 systemd unit 文件（只在服务器上），现有 `docker-compose.yml` 是开发编排（挂源码 `go run`）。新建生产资产：每服务独立 Dockerfile（多阶段构建、非 root、镜像内只有本服务二进制与迁移文件）、`docker-compose.prod.yml`（与开发 compose 分开，不共用）。
   - Compose 服务划分：platform/emergency/firstaid/aesthetic 四个应用服务 + nginx 网关 + 迁移作业（profile 触发、跑完退出）；数据库二选一并写明：沿用现有 MySQL 实例只迁应用（风险最低、推荐先行），或四套 MySQL 一并容器化（需数据卷迁移与停机窗口，另行排期）。
   - 配置与秘密：每服务独立 env 文件（权限 600、不进仓库），签名私钥、DSN、服务凭据只经 env 注入；平台文件存储、日志用命名卷并纳入备份。
   - 健康与重启：每服务 healthcheck（`/readyz`，见下条）、`restart: unless-stopped`、日志轮转（json-file max-size/max-file）、资源限额。
   - 切换方式：Compose 先在非生产端口并行拉起并连同一套库做影子验证（注意 `auto_migrate` 必须关、避免双写任务重复执行），核对健康检查与关键接口后，nginx upstream 一次切换；systemd 服务保留一周作为回滚（切回 upstream + 拉起 systemd），确认无回退再下线 unit。
   - `cmd/server` 不进 Compose：盘点确认其真实流量归属后，流量迁到 platform/业务服务，观察期满随第 7 步删除入口；若盘点发现它承接了四服务未覆盖的路径，先补齐归属再切换，禁止带病下线。
2. **启动装配统一**：platform/emergency/firstaid 补齐优雅停机与全套 HTTP 超时（抄 `cmd/aesthetic/main.go` 的标准）。
3. **探针分工**：`/healthz` 只报进程存活；新增 `/readyz` 查数据库连通与认证依赖（JWKS 可达或缓存有效），负载均衡/编排只摘除未就绪实例。
4. **可观测性**：每服务暴露请求量/延迟/错误率指标与 introspection 调用量；结构化日志带 `service`、`request_id`、`project_id`；关键告警（5xx 率、introspection 失败率、Outbox 死信、就绪探针失败）。
5. **迁移独立作业**：部署流水线中迁移先于服务发布执行，服务进程不承担迁移职责（`auto_migrate` 仅限本地开发）。
6. **限流与超时预算**：网关层对每服务设连接/读超时；服务间调用统一超时与重试预算，禁止无界重试。

验收：任一服务可独立发版、独立回滚、独立扩缩；杀掉任一业务服务不影响其他服务与登录。
回滚：镜像 tag 回退。

### 第 7 步：下线兼容层与前端收尾（约 2–3 天）

1. 观察一个完整发布周期无回退后，删除 `cmd/server` 统一进程、删除 profile 相关残留代码与旧代理路径。
2. 前端抽 `packages/api-client`：五应用统一请求层、token 注入、401 处理、项目上下文，消除各应用各写一份的漂移风险。
3. 登录跳转不再把 `access_token` 放在 URL 参数中，改为一次性 code 换 token（code 短时效、单次使用），token 只存 `sessionStorage` 或 httpOnly Cookie。
4. OpenAPI 按服务拆分发布（platform/emergency/firstaid/aesthetic 各一份），前端类型从契约生成。

验收：仓库中无统一进程入口；前端五应用共用同一请求层；地址栏不再出现 token。
回滚：前端为静态资源，回退上一版本构建即可。

## 4. 顺序与依赖

```text
第 0 步 基线 ──→ 第 1 步 认证硬化 ──→ 第 2 步 代码拆分 ──→ 第 3 步 网关剥离 ──→ 第 7 步 下线兼容层
                                      │                        │
第 4 步 数据核验（可与第 2 步并行） ───┘                        │
第 5 步 跨服务协作（依赖第 1、2 步） ────────────────────────────┘
第 6 步 生产化（可与第 2 步后半并行，镜像部分依赖第 2 步）
```

总工时估算：约 5–8 周单人（第 2 步占大头）。每步结束停下验收，确认后再进入下一步。

## 5. 待拍板事项

1. ~~生产现状~~ 已盘点（2026-12-17）：生产为单进程统一形态（emis-go.service，仅 8921），四服务与分库均未落地；待第二轮盘点确认二进制版本、实际连接的库名、医美生产可用性。
2. ~~动态表单归属~~ 已拍板（2026-12-17）：平台共享能力 + 独立组件库供第三方医院调用，代码需加密/反逆向处理，见第 7 节。
3. ~~introspection 短缓存窗口~~ 已拍板（2026-12-17）：60 秒，高危权限强制实时校验，platform 故障时陈旧续用最长 5 分钟，见第 1 步。
4. ~~服务间凭据~~ 已拍板（2026-12-17）：内网 mTLS，内部 CA、每服务独立证书、90 天自动轮换，见第 1 步。
5. ~~生产部署形态~~ 已拍板（2026-12-17）：由 systemd 迁移到 Docker Compose，见第 6 步。
6. ~~动态表单第三方交付形态~~ 已拍板（2026-12-17）：私有化部署到医院内网，离线授权文件 + 混淆构建，见 7.4。仍待定：授权计费口径（按医院/年、按表单数还是按项目数）与宽限期天数。

## 6. 风险提示

- **第 2 步是长跑**：搬域期间新功能尽量落在已搬完的域或 platform，避免一边搬一边改同一文件；确需改的，机械移动与语义改动分开提交。
- **路由清单是单点真相**：第 0 步的归属表同时是第 3 步 nginx 规则的来源，两处必须同源生成或同源核对，禁止各写一份。
- **权限实时性**：本地验签 + 短缓存意味着权限回收有最长一个缓存窗口的延迟，涉及高危权限（管理员、财务）时应强制走 introspection 实时校验。
- **不要提前拆仓/上编排平台**：边界未干净时拆仓只会把重构变成跨仓协调；编排平台解决的是规模问题，不是边界问题。

## 7. 动态表单平台化与第三方交付（2026-12-17 拍板）

定位：动态表单是**平台共享能力**，每个项目（急诊、急救、医美及后续业务）都能调用；同时封装为**独立组件库**，供第三方医院接入使用；交付代码需做加密/反逆向处理。

### 7.1 现状

- 前端已有组件包 `packages/dynamic-form-vue`（`@emis/dynamic-form-vue`，private，含设计器 `DynamicFormDesignerPage.vue` 约 76KB、预览/记录表/签名/评分等输入组件、schema 与 repository 适配层），及独立应用 `apps/dynamic-form-web`。
- 后端表单定义与记录表在急救库（`first_aid_dynamic_forms`、`first_aid_dynamic_form_records`），接口由急救进程提供，急诊经平台代理跨服务调用。
- 组件包当前依赖 workspace 内的 `@emis/ui-vue`、`@emis/plugin-contract` 与 Element Plus，尚不能脱离 monorepo 独立分发。

### 7.2 平台化改造（内部）

1. **数据与接口归 platform**：表单定义、版本、记录、附件关联迁入平台侧，建议独立库 `emis_forms`（或平台库独立 schema），按 `project_id` 隔离；急救库原表数据迁移后下线。迁移方式同第 4 步：拷数、对账、切流、观察、清理。
2. **接口契约独立成文**：表单定义 CRUD、发布/版本、记录提交/查询、字典引用、文件引用，全部走平台 API 并纳入 OpenAPI；急诊/急救/医美只经接口调用，不直连表单表。
3. **路由归属变更**：`dynamic-forms`、`dynamic-form-records` 前缀由 firstaid 改归 platform，同步更新第 0 步归属表与第 3 步 nginx 规则。
4. **权限模型**：表单定义按项目授权（谁能设计、谁能填报、谁能看记录），复用平台角色/权限位，不另建一套账号体系。

### 7.3 组件库独立分发（对外）

目标产物分三层，第三方按需取用：

| 层 | 产物 | 说明 |
| --- | --- | --- |
| 核心层 | `@emis/dynamic-form-core` | 框架无关：schema 定义、校验、联动/计算规则求值、数据序列化。无 Vue 依赖，可被任何前端或 Node 服务引用 |
| 组件层 | `@emis/dynamic-form-vue`（现有包改造） | 设计器 + 渲染器 + 记录表；切断对 workspace 包的依赖（ui-vue 组件内联或改为 peer 依赖），Vue/Element Plus 改 peerDependencies |
| 嵌入层 | Web Component / iframe 嵌入包 | 给非 Vue 的第三方系统：`<emis-dynamic-form>` 自定义元素或 iframe + postMessage 协议，宿主只传表单 ID、上下文与回调 |

分发渠道用私有 npm registry（如 Verdaccio 或云厂商私有源），按医院发独立访问令牌，可吊销；版本语义化，schema 格式版本与组件版本解耦并写兼容矩阵。

### 7.4 第三方医院接入模式

已拍板（2026-12-17）：**私有化部署到医院内网**。SaaS 托管不作为第三方交付形态（内部项目仍走平台接口）。

私有化交付包构成：

| 件 | 形态 | 说明 |
| --- | --- | --- |
| 表单服务 | Docker 镜像（离线 tar 包） | 只含编译后二进制与内嵌迁移，不含源码；随包提供 docker-compose 与 systemd 两种部署方式、MySQL 初始化与备份脚本 |
| 组件库 | 离线 npm tarball / 内网私有源镜像 | 混淆构建产物（见 7.5），按医院水印；医院前端以依赖方式引入或经嵌入层接入 |
| 授权文件 | Ed25519 签名文件 | 离线校验，见下 |
| 文档 | API 契约、schema 格式、嵌入协议、部署/升级/备份手册 | 第三方拿到的全部交付面是接口与组件，不是源码 |

**离线授权设计**（医院内网通常无外网，禁止设计成必须回连我们的服务器）：

- 授权文件由我们离线签发（私钥只在我们手里），内含医院标识、授权功能范围（设计器/填报/记录/嵌入）、项目或表单数量上限、到期时间、授权版本；服务内嵌公钥验签，启动与每日定时校验。
- 到期策略：到期前 30 天起界面与日志告警；到期后进入宽限期（建议 30 天）只读可查、可导出数据，禁止新建/修改表单与新增记录；宽限期后停服但保留数据导出通道，避免医院数据被锁死引发纠纷。
- 防时钟回拨：服务记录最近一次校验时间与累计运行时长，系统时间明显倒退时按篡改处理进入宽限期；不做强机器绑定（医院虚拟机迁移、硬件更换是常态，强绑定只会制造故障工单），以医院标识水印 + 合同约束转授权。
- 续期与升级走离线包：新授权文件替换即生效；版本升级提供离线镜像包 + 自动迁移 + 回滚说明，升级前强制备份校验。
- 组件库授权与服务授权联动：组件运行时向本院表单服务校验授权状态（内网可达），无授权或过期降级为只读/水印模式；不回连外网。

### 7.5 加密与反逆向：先说清边界

**前端 JS 不存在真正的加密。** 浏览器要执行就必须能解密，密钥必然在客户端，任何「JS 加密」都只是混淆，专业人员都能还原。能做的是抬高逆向成本 + 把真正的价值留在服务端：

1. **核心逻辑服务端化（最有效）**：表单校验、联动/计算规则求值、版本发布、权限判断以服务端为准，组件只做渲染与交互；逆向组件最多得到一个渲染器，得不到引擎。设计器同理：草稿可本地编辑，发布与校验必须过服务端。
2. **组件库混淆构建**：对外包走独立构建流水线——代码压缩、标识符混淆、字符串加密、控制流平坦化（javascript-obfuscator 一类工具）、去除 source map 与注释、拆分 chunk；内部 monorepo 继续用未混淆版本开发调试。预期效果：挡住随手抄袭和低成本二次开发，挡不住有决心的专业逆向，不要对客户承诺「不可破解」。
3. **授权校验**：私有化部署用 Ed25519 签名的离线授权文件（绑定医院、到期时间、功能范围与数量上限），服务启动与定期校验，过期进宽限期只读、保留数据导出（细则见 7.4）；组件运行时向本院表单服务校验授权状态，无授权降级为只读/水印模式。
4. **后端二进制防护（私有化时）**：Go 二进制以 `-ldflags "-s -w"` 去符号，必要时用 garble 一类混淆器做标识符/字符串混淆；只交付 Docker 镜像不交付二进制文件；镜像内不含源码、迁移脚本以编译内嵌方式提供。
5. **水印与溯源**：每家医院的组件包与镜像内嵌不可见水印标识（构建时注入），泄漏后可溯源到交付对象；配合合同条款（禁止逆向、禁止转授权）构成法律层防护。
6. **不做的**：不做自研 JS 虚拟机/字节码方案（成本高、性能与兼容性差、仍可被动态调试还原）；不把任何密钥、签名私钥放进前端包。

### 7.6 落地顺序

1. 后端表单能力迁 platform（7.2），内部三项目切换到平台接口——随第 5 步一起做。
2. 组件包切断 workspace 依赖、core 层抽离、peer 依赖改造，内部五应用改走正式包版本验证。
3. 混淆构建流水线 + 离线授权签发/校验 + 私有化交付包（镜像离线包、组件离线包、部署/升级/备份手册），先以一家试点医院在内网完成部署、授权、升级、续期全流程演练。
4. 嵌入层（Web Component/iframe）按试点医院的系统形态决定是否做，不预先全做。

验收：内部项目经平台接口使用动态表单；试点医院在无外网环境下仅凭交付包完成部署、设计、填报、记录查询、授权续期与版本升级；对外包无 source map、经混淆、无授权或过期时按宽限期策略降级；泄漏包可溯源到医院。
