# EMIS 生产部署 Runbook（systemd 单进程 → Podman Compose 五服务）

现状（2026-12-17 盘点）：生产为 `emis-go.service` 单进程旧版二进制（2026-07-29），
监听 127.0.0.1:8921，单库 `emis_auth`，nginx 六个前端端口全部转发到 8921。
服务器无 Docker，只有 Podman 4.9.4 + podman-compose 1.0.6；2 核 / 3.5GiB / 磁盘剩约 7.7G，
与 Nova POS、tower-go 等共机，操作时不要影响它们。

目标：platform(8921) / emergency(8922) / firstaid(8923) / aesthetic(8924) / forms(8900) 五容器，
MySQL 第一期沿用宿主机实例。整体方案见 `docs/microservice-split-plan.md`。

## 0. 备份（不可跳过）

```bash
mkdir -p /opt/backup/emis-$(date +%F)
mysqldump --single-transaction --routines --triggers emis_auth \
  > /opt/backup/emis-$(date +%F)/emis_auth.sql
cp -a /opt/emis-go /opt/backup/emis-$(date +%F)/emis-go-dir
cp /etc/nginx/conf.d/emis-frontend.conf /opt/backup/emis-$(date +%F)/
ls -lh /opt/backup/emis-$(date +%F)/
```

确认备份文件非空后再继续。回滚依赖这份备份 + 旧 systemd 服务。

## 1. 构建镜像（Mac 上）

```bash
cd emis-Unified-go
EMIS_IMAGE_TAG=$(date +%Y%m%d) ./deploy/build-images.sh
```

本机有 podman/docker 时产物是镜像 tar（`dist/images/emis-*-<tag>.tar`）；
没有时脚本自动只编译二进制并打部署包 `dist/images/emis-bundle-<tag>.tar.gz`
（二进制 + migrations + deploy 配置），上传到服务器 `/opt/emis/` 后在服务器打包镜像。

## 2. 服务器准备

```bash
mkdir -p /opt/emis && cd /opt/emis
# 镜像 tar 路线（另需把仓库 deploy/ 下四个文件 scp 到 /opt/emis/deploy/）:
for f in emis-*-*.tar; do podman load -i "$f"; done
mkdir -p deploy  # scp docker-compose.prod.yml docker-compose.migrate.yml config.prod.example.yaml .env.prod.example 到这里
# 或部署包路线（<tag> 换成实际标签，包内自带 deploy/ 目录）:
tar -xzf emis-bundle-<tag>.tar.gz
for svc in platform emergency firstaid aesthetic migrate; do
  podman build -f deploy/Dockerfile.prebuilt --build-arg SERVICE=$svc -t emis/$svc:<tag> .
done
podman images | grep emis

# 以下统一在 /opt/emis/deploy 目录操作（compose 与配置同目录，相对路径对齐）
cd /opt/emis/deploy
cp config.prod.example.yaml config.prod.yaml
cp .env.prod.example .env.prod
chmod 600 .env.prod
# 容器以固定 uid 10001 非 root 运行，config 归它所有才能读（root 仍可编辑）:
chown 10001:10001 config.prod.yaml && chmod 600 config.prod.yaml
```

填配置：

- `config.prod.yaml`：DSN 改为 EMIS 专用账号（见下），`dev_password`/`dev_captcha` 改掉开发值。
- `.env.prod`：`EMIS_IMAGE_TAG` 与构建标签一致；
  `EMIS_AUTH_SIGNING_PRIVATE_KEY` 填 `openssl rand -base64 32` 的输出；
  `EMIS_AUTH_INTROSPECTION_SERVICE_TOKEN` 填 `openssl rand -hex 32` 的输出。
  两值只填服务器文件，不进仓库、不发聊天。

数据库账号与建库（MySQL root 登录执行，口令自定并与 DSN 一致）：

```sql
CREATE DATABASE IF NOT EXISTS emis_emergency CHARACTER SET utf8mb4;
CREATE DATABASE IF NOT EXISTS emis_firstaid  CHARACTER SET utf8mb4;
CREATE DATABASE IF NOT EXISTS emis_aesthetic CHARACTER SET utf8mb4;
CREATE USER IF NOT EXISTS 'emis'@'%' IDENTIFIED BY 'CHANGE_ME';
GRANT ALL PRIVILEGES ON emis_auth.*      TO 'emis'@'%';
GRANT ALL PRIVILEGES ON emis_emergency.* TO 'emis'@'%';
GRANT ALL PRIVILEGES ON emis_firstaid.*  TO 'emis'@'%';
GRANT ALL PRIVILEGES ON emis_aesthetic.* TO 'emis'@'%';
FLUSH PRIVILEGES;
```

注意：容器经 `host.containers.internal` 连宿主机 MySQL，来源地址是容器网段，
所以账号 host 用 `%`；MySQL 3306 当前全网监听，迁移完成后应收紧到内网/容器网段。

## 3. 影子验证（不动现网流量）

先在影子端口拉起五容器，验证新代码能连库、能登录、业务接口通。
注意：新代码对 `emis_auth` 的表结构预期新于现网旧库，**影子验证不要直接连现网库写数据**，
用备份恢复一份影子库（`emis_auth_shadow` 等）验证，或在维护窗口内直接走第 4 步。

```bash
cd /opt/emis/deploy
PLATFORM_PORT=28921 EMERGENCY_PORT=28922 FIRSTAID_PORT=28923 AESTHETIC_PORT=28924 FORMS_PORT=28900 \
  podman compose --env-file .env.prod -f docker-compose.prod.yml up -d
podman ps
for p in 28921 28922 28923 28924 28900; do curl -s http://127.0.0.1:$p/healthz; echo; done
curl -s http://127.0.0.1:28921/.well-known/jwks.json; echo
```

验收：五服务 healthz 正常、JWKS 有输出、用真实账号登录成功、
急诊/急救/医美各打开一个列表页无 5xx。看日志：`podman logs emis-platform` 等。

## 4. 正式切换（维护窗口）

现网流量极低，窗口可短。顺序：

1. 停旧单进程：`systemctl stop emis-go`（先不 disable，保留回滚）。
2. 分库：把急诊/急救表从 `emis_auth` 复制到独立库（不删源数据）：

   ```bash
   # 在 Mac 或服务器上用仓库代码执行，DSN 按实际填写
   go run ./cmd/split-shared-db \
     --source 'emis:CHANGE_ME@tcp(127.0.0.1:3306)/emis_auth?charset=utf8mb4&parseTime=true&loc=Local' \
     --emergency 'emis:CHANGE_ME@tcp(127.0.0.1:3306)/emis_emergency?charset=utf8mb4&parseTime=true&loc=Local' \
     --firstaid 'emis:CHANGE_ME@tcp(127.0.0.1:3306)/emis_firstaid?charset=utf8mb4&parseTime=true&loc=Local'
   ```

3. 跑迁移（四库各一次，改 `.env.prod` 里 `GOOSE_DBSTRING` 的库名后重复执行）：

   ```bash
   cd /opt/emis/deploy
   podman compose --env-file .env.prod -f docker-compose.migrate.yml run --rm migrate up
   ```

4. 正式端口拉起：

   ```bash
   podman compose --env-file .env.prod -f docker-compose.prod.yml up -d
   for p in 8921 8922 8923 8924 8900; do curl -s http://127.0.0.1:$p/healthz; echo; done
   ```

   nginx 无需改动（仍转发 8921，由 platform 反向代理业务服务）。
5. 前端逐个端口验收：18705/18706/18710/18711/18712/18921 登录与核心页面。

## 5. 回滚

任一步失败且短时间修不好：

```bash
cd /opt/emis/deploy
podman compose --env-file .env.prod -f docker-compose.prod.yml down
systemctl start emis-go
curl -s http://127.0.0.1:8921/healthz
```

若迁移已改动 `emis_auth` 结构且旧二进制不兼容，用第 0 步备份恢复后再启旧服务。
旧服务稳定运行一周、确认无回滚需要后，再 `systemctl disable emis-go` 并归档 `/opt/emis-go`。

## 6. 日常运维

```bash
podman ps                                  # 状态
podman logs -f emis-platform               # 日志（其余服务同理）
podman compose --env-file .env.prod -f docker-compose.prod.yml restart platform
```

发新版：Mac 上换新标签构建 → 上传 tar → `podman load` → 改 `.env.prod` 的
`EMIS_IMAGE_TAG` → `podman compose ... up -d`（只重建变化的服务）。
磁盘紧张，旧镜像定期 `podman image prune`，保留当前与上一版。

## 7. GitHub Actions + GHCR 自动化（已选定路线）

`.github/workflows/build-images.yml`：push 到 main/master 先跑 `go vet` + `go test`，
通过后矩阵构建六镜像推 GHCR（`ghcr.io/<owner>/<repo>/<service>:latest` 与 `:sha-<短哈希>`，
打 `v*` 标签时多一个版本标签）。仓库 Settings → Actions → General 需允许
workflow 写 packages（默认 `GITHUB_TOKEN` 已在 workflow 里声明 `packages: write`）。

服务器首次接入（一次性）：

先把仓库 `deploy/` 下四个文件放到服务器（之后 compose 更新时同步覆盖）:

```bash
ssh <server> 'mkdir -p /opt/emis/deploy'
scp deploy/docker-compose.prod.yml deploy/docker-compose.migrate.yml deploy/config.prod.example.yaml deploy/.env.prod.example \
  <server>:/opt/emis/deploy/
```

```bash
# 在 GitHub 生成仅 read:packages 权限的 PAT（classic），服务器上登录 GHCR
podman login ghcr.io -u <github-username>   # 密码处粘贴 PAT
# .env.prod 里设置（全小写）:
#   EMIS_IMAGE_PREFIX=ghcr.io/<owner>/<repo>
#   EMIS_IMAGE_TAG=sha-<短哈希>
cd /opt/emis/deploy
podman compose --env-file .env.prod -f docker-compose.prod.yml pull
podman compose --env-file .env.prod -f docker-compose.prod.yml up -d
```

之后发版两种方式：

- 手动：改 `.env.prod` 的 `EMIS_IMAGE_TAG` 为新 `sha-<短哈希>`，执行上面 pull + up -d 两条。
- 一键：GitHub 仓库 Actions 页手动运行 build-images 并勾选 deploy，
  workflow 构建后 SSH 到服务器自动更新标签、拉镜像、重启并逐端口健康检查。
  需先在仓库 Settings → Secrets 配置：`EMIS_DEPLOY_HOST`、`EMIS_DEPLOY_USER`、
  `EMIS_DEPLOY_SSH_KEY`（专用部署密钥，公钥加到服务器 authorized_keys），
  非 22 端口再加 `EMIS_DEPLOY_PORT`；并建 production environment 做人工审批。

回滚：`.env.prod` 的 `EMIS_IMAGE_TAG` 改回上一版 `sha-<短哈希>`，pull + up -d 即可，
旧镜像在 GHCR 上保留，不依赖服务器本地缓存。

## 8. 第 3 步 nginx 网关灰度（分发片段启用）

`deploy/nginx-emis-locations.conf` 是按 route_ownership 登记表生成的分发片段
（段清单由 `TestNginxGatewaySegmentsMatchOwnership` 校验，改路由先改登记表）：
急诊段→8922、急救段/动态表单→8923、医美→8924、其余→8921，
application-center 平台子路径规则在急诊规则之前，通知 SSE 关缓冲。
启用后请求直达业务服务，不再经 platform 内置代理（代理保留作回滚）。

灰度步骤（逐端口，一次一个前端 server 块）：

```bash
# 1. 备份现网配置
cp /etc/nginx/conf.d/emis-frontend.conf /etc/nginx/conf.d/emis-frontend.conf.bak-$(date +%F)
# 2. 把片段插入目标 server 块，替换原 location /api/ 转发（静态 location 不动），
#    通用 proxy 头按片段头部注释补齐；access log 临时加 $upstream_addr
nginx -t && nginx -s reload
# 3. 验证（以灰度端口为例，未带 token 业务接口应 401 而非 404/502）
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:18921/api/v1/projects/1/patients
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:18921/api/v1/projects/1/first-aid/patients
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:18921/api/v1/projects/1/application-center/applications
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:18921/api/v1/notifications/stream
# 4. 浏览器登录走一遍急诊/急救/医美页面，查 access log $upstream_addr 分发符合预期
```

无异常再逐端口重复；全部端口切完并稳定一周后，再删 platform 内置代理。

回滚：目标 server 块切回 `location /api/ { proxy_pass http://127.0.0.1:8921; }`
（或恢复备份文件），`nginx -t && nginx -s reload`，秒级生效，不影响容器。

## 9. mTLS 证书轮换（90 天服务证书）

服务证书有效期 90 天，CA 3650 天。`deploy/renew-mtls-certs.sh` 检查四张
服务证书剩余天数，少于 14 天（`RENEW_THRESHOLD_DAYS` 可调）时自动备份旧
证书到 `certs/backup-<时间戳>/` 并保留 CA 重签；不自动重启，只打印重启
命令。`--check-only` 只检查、需轮换时退出码 3，可接告警。

```bash
cd /opt/emis/deploy
./renew-mtls-certs.sh ./certs            # 检查，需要时轮换
./renew-mtls-certs.sh --check-only ./certs
# 轮换后重启加载新证书并验证
chown -R 10001:10001 certs
podman compose --env-file .env.prod -f docker-compose.prod.yml restart
for p in 8921 8922 8923 8924 8900; do curl -s http://127.0.0.1:$p/healthz; echo; done
```

cron 每周检查一次（自动轮换、日志留档；重启仍人工确认后执行，避免
无人值守时五服务同时重启）：

```cron
# 每周一 03:30 检查 mTLS 证书，临近到期自动备份重签
30 3 * * 1 cd /opt/emis/deploy && ./renew-mtls-certs.sh ./certs >> /var/log/emis-mtls-renew.log 2>&1
```

装 cron 后留意日志出现「轮换完成」即需尽快按上面命令重启；旧证书备份
确认新证书稳定一周后再删。CA 剩余不足 365 天脚本会警告，需另行规划
整套重建（新 CA 逐服务换信任），不在自动轮换范围内。
