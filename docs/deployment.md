# Docker Compose 网关部署

当前已在本机部署完整 Compose 栈，统一入口为 [https://localhost:9443](https://localhost:9443)。这是单机部署，证书由网关统一处理；生产上线仍需完成 [实现状态](implementation-status.md) 中的业务、安全与运维前置条件。

## 拓扑与访问边界

```mermaid
flowchart LR
    Browser[浏览器] -->|HTTPS 9443| Gateway[Nginx 网关]
    Gateway -->|专属 Unix Socket| Web[Vue 静态站点]
    Gateway -->|专属 Unix Socket| API[Go API]
    API -->|独立内部 TLS| DB[(PostgreSQL)]
    Worker[维护 Worker] -->|独立内部 TLS| DB
    Migration[迁移与空库初始化] -->|独立内部 TLS| DB
```

只有网关将端口发布到宿主机，管理台默认绑定 `127.0.0.1:9443`，另发布 Agent 注册 `127.0.0.1:9444` 与强制 mTLS `127.0.0.1:9445`。前端容器没有网络，API 不监听 TCP 端口，数据库位于 internal 私有网络；网关不加入数据库网络。网关与前端、API 分别共享专用 Socket 卷，访问限制在当前主机。

网站证书和私钥只挂载至网关的 `/run/secrets/gateway_cert` 和 `/run/secrets/gateway_key`。API 和前端不持有网站证书。数据库使用另行签发的内部证书和不同私钥，API 与 worker 仅挂载其公开 CA 来验证数据库连接。

API 只有在实际连接来自 Unix Socket 且网关标记 HTTPS 时才接受已终止的 TLS 上下文，伪造普通 TCP 请求的 X-Forwarded-Proto 不能绕过 HTTPS 要求。网关覆盖客户端提供的转发头；Secure Cookie、CSRF、Origin 和对象权限校验继续执行。普通 HTTP 字节仅通过本机 Socket 传递，不经过容器 TCP 网络。

此方案只适用于单机共享文件系统的 Compose。未来跨主机或 Kubernetes 部署，应将上游替换为受验证的 TLS 或 mTLS，而不是跨主机挂载 Socket 或直接开放明文端口。

## 一键启动与日常操作

需要 Docker Compose、Bash、OpenSSL、Python 3，不需要宿主机安装 Go 或 Node.js。

```bash
make deploy
```

该命令生成本地配置与证书、构建镜像并依次启动数据库、迁移、空库初始化、前端、API、worker 和网关。依赖健康检查会阻止数据库或 API 未就绪时过早开放网关。migrate、bootstrap、socket-init 成功退出为正常状态。

```bash
docker compose --env-file .env -f deploy/compose.yaml ps
docker compose --env-file .env -f deploy/compose.yaml logs --tail=100 gateway api
make stop
```

停止命令保留数据库卷。不要对需要保留的数据执行 `down -v`。重复部署不会重置现有用户或管理员密码，已有数据库卷会继续使用。

本地账号为 `admin`，初始密码保存于 `.local/admin-password`，不要提交或分享。浏览器需信任 `.local/certs/ca.crt` 后访问站点；脚本不会修改系统信任，不应通过关闭证书验证访问。开发 CA 和服务证书仅用于本地。

## 自定义域名 端口与证书

在私有 `.env` 中配置以下参数，再执行 `make deploy`：

| 参数 | 默认值或说明 |
| --- | --- |
| GATEWAY_BIND_ADDRESS | 127.0.0.1；需要对外服务时按网络策略改为指定地址或 0.0.0.0 |
| GATEWAY_HTTPS_PORT | 9443；生产通常使用 443 |
| PUBLIC_ORIGIN | https://localhost:9443；须准确包含实际域名及非默认端口 |
| GATEWAY_CERT_FILE | 默认 .local/certs/server.crt；自定义时建议填写证书链文件的绝对路径 |
| GATEWAY_KEY_FILE | 默认 .local/certs/server.key；自定义时填写私钥绝对路径 |

生产证书由企业或受信公有 CA 签发，主机名必须匹配。证书内容不进入镜像；私钥由文件或企业秘密管理系统提供。更新挂载的证书文件后验证 `nginx -t`，再 reload 或重新创建网关。开发 CA 私钥始终只保留在宿主机，不挂载到任何服务。

设置端口时同时调整 PUBLIC_ORIGIN。后端只允许准确配置的 HTTPS Origin，不支持通配来源。前后端仍可独立构建更新，只是统一由网关提供同源入口。

## 秘密与数据

`.local/compose` 为仅宿主用户可访问的目录，包含定向挂载的数据库 URL、公开 CA 和初始化密码副本。文件以容器可读方式挂载，解决 Linux Compose 文件型 secrets 不重映射 UID 的问题；外围目录保持 0700。数据库 URL 不放入容器环境变量和日志，网关不会挂载数据库凭据，初始化密码只挂载给一次性初始化服务。

运行账号和迁移账号当前仍使用开发库专用身份；生产需要分离身份、禁止应用使用超级用户，并限制审计记录为只追加。备份恢复、证书续期、依赖维护和告警仍由部署环境落实。

## 开发与验证

完整部署默认不开放数据库端口。宿主机 Go 开发或数据库集成测试可临时启用仅回环地址可用的覆盖配置：

```bash
make database
make integration
```

测试后执行以下命令撤掉开发端口，恢复默认拓扑：

```bash
docker compose --env-file .env -f deploy/compose.yaml up -d --wait
```

网关 smoke 需要宿主机 Node.js，仍会严格验证本地证书：

```bash
SMOKE_ORIGIN=https://localhost:9443 node scripts/smoke.mjs
SMOKE_ORIGIN=https://localhost:9443 node scripts/management-smoke.mjs
```

管理 smoke 仅操作本次创建的独立测试记录，按依赖倒序删除；用户与部门软删除的审计历史会保留。迁移 00002 自动扩充现有内置管理员角色的权限，并增加管理版本与软删除字段；升级执行 make deploy 会先完成迁移。

已验证网关登录、Cookie 与 CSRF、权限列表及退出，另有 Go 测试覆盖伪造转发头拒绝、Unix 连接信任、Socket 路径保护与原有权限隔离。Nginx 的网关及前端健康检查验证配置可加载，真实路由可用性由 smoke 检查确认。

当前样式 CSP 为兼容 Ant Design Vue 运行时样式保留 style-src unsafe-inline；脚本不允许 unsafe-inline 或 unsafe-eval。生产确认全站 HTTPS、证书续期及子域兼容后再启用 HSTS，localhost 不设置长期 HSTS。

## 外部接入与业务配置

资产、项目、审批、站内通知和审计会随基础 Compose 启动。迁移 00003–00006 增加业务数据和内置管理员权限；已有数据库通过 make deploy 增量升级，不清空数据。上线前备份，旧 API 进程停止后再执行迁移和启动新版本。

LDAP 默认不启用，使用覆盖文件提供目录配置与专用外部网络；阿里云直接在云账号页面配置 AK/SK，默认 worker 提供云 API 出口，见 [集成说明](integrations.md)。业务管理员的配置步骤见 [操作指南](usage-v1.md)。网站证书仍只放在网关，LDAP CA 与云凭据属于独立信任及秘密边界。

新增资产生命周期的网关 smoke：

```bash
SMOKE_ORIGIN=https://localhost:9443 node scripts/assets-smoke.mjs
SMOKE_ORIGIN=https://localhost:9443 node scripts/projects-smoke.mjs
```

该检查只创建本轮测试资产和 IP，验证编辑、历史、回收、恢复及清理；软删除资产及审计历史保留，测试后不遗留活动资产和 IP。

## 阿里云凭据加密

云账号界面直接录入 AK/SK；迁移 00007 增加独立加密凭据表。`make setup` 首次生成主密钥文件，`make deploy` 仅向 API / worker 挂载；默认 worker 增加云 API 出口网络，数据库仍不映射宿主机端口。主密钥备份、轮换、自定义路径及旧文件引用迁移见[接入指南](integrations.md)。主密钥不能随数据库备份存放，也不能提交到 Git。

## 云同步定时调度

迁移 00009 增加持久化计划、触发记录与任务来源，给内置平台管理员补充 `cloud.schedule.manage`。现有 worker 每轮检查到期计划，不新增部署服务。默认不创建计划，新增页面配置也默认停用；详细权限和调度策略见[接入指南](integrations.md)。

可执行 `SMOKE_ORIGIN=https://localhost:9443 node scripts/cloud-schedules-smoke.mjs` 验证定时配置 CRUD。脚本仅使用已有账号上未配置计划的资源类型，创建的计划保持停用并在结束时软删除；无可用范围时明确跳过，不会启动云请求。


## Kubernetes 部署

新增 Kustomize 清单和顺序发布流程，见 [Kubernetes 部署指南](kubernetes-deployment.md)。Compose 与 Kubernetes 是独立部署环境，迁移真实数据时需保留数据库、加密 keyring 和机器 CA，不能仅重新初始化。

## 服务器 Agent A1

本地 Compose 已增加 `agent-control` 与专用 Unix Socket、机器签发 CA 和两个网关入口：9444 仅允许短期令牌注册，9445 强制机器客户端证书。现有管理台保留 9443。受管服务器只主动出站，不新增管理入站端口。控制面与数据库连接保持内部 TLS，网关不进入数据库网络。

网站与机器入口服务端 TLS 私钥只挂载网关；机器 CA 私钥只挂载独立控制面。公共验证 CA 随单机注册配置提供，Agent 仅保存自己的私钥与机器证书。已有 CA 不得随意重建；数据库、机器 CA 与本机身份应分别备份。

生产须配置实际可达的 `AGENT_ENROLLMENT_ORIGIN`、`AGENT_PUBLIC_ORIGIN` 与匹配的网关证书/路由，通常使用独立域名的 443。`localhost` 配置只供本机开发，远程服务器不能使用它访问管理平台。不要为方便注册而放松整个机器入口的 mTLS，也不能关闭证书验证。

构建运行包执行 `make agent-build`，安装与绑定步骤见[Agent A1 指南](agent-runtime.md)。当前只保存最新监控；文件/配置操作、签名版本仓库、Supervisor 和后台自更新仍未开放。首次安装包的 SHA256 是完整性校验，不等于已实现签名更新链。本轮没有对真实业务服务器执行安装。
