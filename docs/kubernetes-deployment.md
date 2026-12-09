# Kubernetes 部署指南

日期：2026-12-09。本次提供可渲染、可校验的 Kustomize YAML 和有顺序的发布脚本；没有对当前 kubeconfig 指向的集群执行部署。已有 Docker Compose 部署保持独立。

## 1. 部署拓扑

```mermaid
flowchart LR
    Browser[浏览器] -->|HTTPS 443| LB[四层 TCP LoadBalancer]
    Host[服务器 Agent] -->|HTTPS / mTLS 443| LB
    LB --> Gateway
    subgraph ApplicationPod[应用 Pod × 2]
      Gateway[Nginx 网关] -->|Unix Socket| Web[Vue 静态前端]
      Gateway -->|Unix Socket| API[Go API]
      Gateway -->|独立 Unix Socket| Control[Agent 控制面]
    end
    API -->|TLS verify-full| DB[(PostgreSQL)]
    Control -->|TLS verify-full| DB
    Worker[独立 worker Pod] -->|TLS verify-full| DB
    Worker -->|HTTPS| Aliyun[阿里云 API]
```

前后端继续独立镜像构建。现有 API 只信任 Unix Socket 上网关覆盖的转发信息，不能直接把它拆成跨 Pod 明文 HTTP 服务。此版将四个容器作为同一应用 Pod 的协作进程，独立共享三个 `emptyDir` Socket 卷；应用 Pod 整体扩缩容。Pod 是共同的信任与调度单元，不能将同 Pod 容器视作彼此完全隔离的安全边界。以后独立扩缩 API 时，需要补充跨 Pod mTLS 与可信代理认证。

默认应用两个副本，优先分散到不同节点（非强制）、滚动更新 `maxUnavailable: 0`、PDB 保留一个副本；worker 一个副本使用 Recreate，已有任务由数据库恢复。副本数不等于整个系统已经高可用，仍需规划数据库、节点分散、容量和恢复。当前 worker 没有健康 HTTP 端点，未配置虚假的 HTTP 探针；应监控日志、任务积压与进程重启。

## 2. 目录和准备工作

- `deploy/k8s/base/`：Namespace、Deployment、Service、ConfigMap、迁移/初始化 Job、PDB 与 NetworkPolicy。
- `deploy/k8s/overlays/production/`：镜像仓库及不可变发布版本示例。
- `deploy/k8s/addons/postgres/`：可选单实例 TLS PostgreSQL 和 20 Gi PVC。
- `scripts/deploy-k8s.py`：渲染后先准备配置，再迁移、可选初始化，最后更新应用并等待 rollout。

准备受维护的 Kubernetes 集群、兼容的 kubectl、支持 NetworkPolicy 的 CNI、镜像仓库和四层 TCP LoadBalancer。清单使用标准稳定 API；本轮静态 schema 校验目标是 Kubernetes 1.35.0，不表示已在该版本集群运行验收。没有 LoadBalancer 实现时 Service 的外部 IP 可能一直 Pending；可通过测试端口转发验证。

发布工具需要 Python 3 和固定的 PyYAML：

```bash
python3 -m venv .local/k8s-venv
.local/k8s-venv/bin/pip install -r deploy/k8s/requirements.txt
```

## 3. 镜像和域名

先将三个镜像构建到自己的仓库。下面命令只作示例，需要已有 registry 登录：

```bash
RELEASE=$(git rev-parse --short HEAD)
REGISTRY=registry.your-company.com/ai-devops
docker buildx build --platform linux/amd64,linux/arm64 --push -t "$REGISTRY/api:$RELEASE" backend
docker buildx build --platform linux/amd64,linux/arm64 --push -t "$REGISTRY/web:$RELEASE" frontend
docker buildx build --platform linux/amd64,linux/arm64 --push -t "$REGISTRY/gateway:$RELEASE" -f deploy/gateway.Dockerfile deploy
```

修改 `overlays/production/kustomization.yaml` 的 `images`，替换 `registry.example.com` 和 `REPLACE_WITH_COMMIT`，生产优先固定镜像 digest。此仓库没有自动为你发布到镜像仓库；私有仓库还需自行创建拉取凭据，并为应用/worker 和两个 Job 的 Pod 模板配置 `imagePullSecrets`。

把 `base/kustomization.yaml` 的三个 HTTPS origin 和 `base/gateway.conf` 的三个 `server_name` 一起换为实际域名：

| 入口示例 | 用途 |
| --- | --- |
| `https://ops.example.com` | 管理台与浏览器 API，保留 Cookie/CSRF |
| `https://enroll.ops.example.com` | 只有单次注册接口，不要求客户端证书 |
| `https://agent.ops.example.com` | 机器通道，强制客户端证书 |

三个 DNS 指向同一 LoadBalancer，使用同一个 TCP 443 入口，由网关根据 SNI 分开处理。服务端证书需包含这三个域名（或匹配的通配符），使用完整证书链。未匹配域名拒绝 TLS 握手；不要用 IP 或 localhost 代替生产域名。

证书只在应用网关终止，外部 LB 必须采用 TCP 转发，不能在 LB 或普通 HTTP Ingress 先终止 TLS。厂商 LB 注解、内外网和源地址策略需按实际环境配置；不启用未配套处理的 PROXY protocol。当前未提供特定 Ingress 控制器注解，以避免破坏端到端机器证书验证。

## 4. 数据库、密钥和 Secret

默认连接已有 PostgreSQL，数据库至少支持当前迁移。连接必须是 `sslmode=verify-full`，主机名匹配证书 SAN，根证书路径固定在容器中。先创建 Namespace，再从本机受保护文件创建 Secret；以下命令只发送文件，不在命令行填写口令：

```bash
kubectl --context YOUR_CONTEXT apply -f deploy/k8s/base/namespace.yaml
kubectl --context YOUR_CONTEXT -n ai-devops create secret generic ai-devops-database \
  --from-file=database-url=/secure/ai-devops/database-url \
  --from-file=ca.crt=/secure/ai-devops/database-ca.crt
kubectl --context YOUR_CONTEXT -n ai-devops create secret generic ai-devops-cloud-keyring \
  --from-file=keyring.json=/secure/ai-devops/cloud-keyring.json
kubectl --context YOUR_CONTEXT -n ai-devops create secret generic ai-devops-machine-ca \
  --from-file=ca.crt=/secure/ai-devops/machine-ca.crt \
  --from-file=ca.key=/secure/ai-devops/machine-ca.key
kubectl --context YOUR_CONTEXT -n ai-devops create secret generic ai-devops-server-trust \
  --from-file=ca.crt=/secure/ai-devops/server-ca.crt
kubectl --context YOUR_CONTEXT -n ai-devops create secret tls ai-devops-gateway-tls \
  --cert=/secure/ai-devops/gateway-fullchain.crt --key=/secure/ai-devops/gateway.key
kubectl --context YOUR_CONTEXT -n ai-devops create secret generic ai-devops-bootstrap \
  --from-file=password=/secure/ai-devops/admin-password
```

本机文件目录设为 0700，私有文件 0600。不要提交 Secret 值到 Git。集群应启用 Secret 静态加密，限制命名空间 RBAC 与备份访问；Base64 不是存储加密。上述 `create` 仅用于首次准备，后续通过受控 Secret 管理工具更新，不用删除重建机器 CA 的方式处理错误。

`database-url` 文件内容形如下面的结构（替换占位符，密码需 URL 编码，禁止把这个示例直接用于真实连接）：

```text
postgres://devops:URL_ENCODED_PASSWORD@db.internal.example.com:5432/devops?sslmode=verify-full&sslrootcert=/run/secrets/database/ca.crt
```

`cloud-keyring.json` 使用现有 `{"active":"v1","keys":{"v1":"BASE64_OF_32_RANDOM_BYTES"}}` 格式；迁移现有数据库时必须沿用能解密旧 SK 的 keyring，保留仍被密文引用的旧版本。机器 CA 也必须沿用原 CA 或执行明确恢复流程；不能只复制数据库就生成新 CA。机器签发私钥要求 PKCS8，推荐 Ed25519；它与网关服务端证书 CA 是不同用途。`server-ca.crt` 是 Agent 验证网关所用的公开根 CA 集合，不是机器签发私钥。

| Secret | 挂载边界 |
| --- | --- |
| database URL / CA | API、控制面、worker、迁移/初始化 Job |
| cloud keyring | 仅 API 和 worker |
| 机器 CA 私钥 | 仅 Agent 控制面；网关只投射同 Secret 的公开 `ca.crt` |
| 网关服务端私钥 | 仅 gateway 容器 |
| 初始管理员密码 | 仅显式执行的 bootstrap Job |

容器均非 root、禁止提权、丢弃 capabilities，根文件系统只读，通过 `fsGroup` 访问 Secret 与共享卷。Token 自动挂载关闭，不创建额外 Kubernetes 访问权限。

### 可选集群内 PostgreSQL

不使用外部数据库时，可单独安装 `addons/postgres`。需要默认 StorageClass 或在 PVC 模板明确 `storageClassName`，以及以下两个额外 Secret：

```bash
kubectl --context YOUR_CONTEXT -n ai-devops create secret generic ai-devops-postgres-password \
  --from-file=password=/secure/ai-devops/postgres-password
kubectl --context YOUR_CONTEXT -n ai-devops create secret tls ai-devops-postgres-tls \
  --cert=/secure/ai-devops/postgres.crt --key=/secure/ai-devops/postgres.key
kubectl --context YOUR_CONTEXT apply -k deploy/k8s/addons/postgres
kubectl --context YOUR_CONTEXT -n ai-devops rollout status statefulset/ai-devops-postgres --timeout=300s
```

证书 SAN 至少包含客户端使用的完整主机名 `ai-devops-postgres.ai-devops.svc.cluster.local`，集群 DNS 后缀不同需调整。相应 `database-url` 使用该主机名，`ai-devops-database/ca.crt` 是数据库签发根。数据库口令文件和 URL 中口令须一致。数据库服务端证书建议使用与 PostgreSQL/pgx 通道绑定兼容的 RSA/ECDSA + SHA-256 签名；本轮 Ed25519 签名服务端证书触发 SCRAM channel binding 兼容错误，不能通过关闭 TLS 或认证来绕过。机器签发 CA 的 Ed25519 用途独立，不受此项限制。数据库只建立集群内 Service，限制访问来源，`pg_hba.conf` 拒绝远端明文连接。

该组件是单实例且默认 20 Gi PVC，不提供主从切换、PITR 或自动备份；正式生产可选受控托管库或成熟数据库 Operator。不要删除 PVC 来升级，数据库主版本升级需单独迁移。已有 PVC 时仅修改 POSTGRES_PASSWORD_FILE 不会修改数据库内口令，须走受控密码轮换。

## 5. 发布与升级

先备份数据库，并独立备份 keyring 和机器 CA。只渲染；首次部署到尚无同名 Job 的命名空间时，可执行服务端 dry-run：

```bash
kubectl kustomize deploy/k8s/overlays/production > .local/k8s-rendered.yaml
kubectl --context YOUR_CONTEXT apply --dry-run=server -f .local/k8s-rendered.yaml
```

升级环境已有同名 Job 时，完整 apply dry-run 可能报告 Job 模板不可变，这是 Kubernetes Job 的约束。不要强行 patch Job；使用下面发布脚本检查运行状态并仅重建已结束 Job。

首次发布：

```bash
.local/k8s-venv/bin/python scripts/deploy-k8s.py --context YOUR_CONTEXT --bootstrap
```

之后只更改镜像版本/配置，再执行：

```bash
.local/k8s-venv/bin/python scripts/deploy-k8s.py --context YOUR_CONTEXT
```

脚本强制显式 context，示例域名/镜像未替换时拒绝写入；先应用配置与网络规则，检查所需 Secret，顺序等待迁移 Job、可选 bootstrap Job 成功，再发布应用/worker。迁移失败不会发布新应用。bootstrap 使用已有的 `bootstrap-if-empty`，不会重置已有管理员密码；后续升级不需再次提供初始密码。

同一环境串行发布。脚本拒绝删除仍在运行的同名 Job；再次发布会清理已结束的同名 Job，故应先保存故障日志。Job 结束后保留一天，日志保存由集群日志系统负责。脚本失败时检查：

```bash
kubectl --context YOUR_CONTEXT -n ai-devops get pods,jobs,svc,pvc
kubectl --context YOUR_CONTEXT -n ai-devops logs job/ai-devops-migrate
kubectl --context YOUR_CONTEXT -n ai-devops logs deployment/ai-devops -c api
kubectl --context YOUR_CONTEXT -n ai-devops logs deployment/ai-devops -c agent-control
```

不要直接 `kubectl apply -k` 整个应用目录做首次部署，它不能保证 Job 先于 Deployment 执行。脚本不是跨资源事务：迁移成功后即使 rollout 失败，数据库已升级；迁移应向后兼容仍运行的旧副本。紧急回退镜像不能自动回滚数据库，禁止自动执行 Down 迁移。升级前先在副本环境演练恢复。

ConfigMap 带内容 hash，变更会触发新 Pod；Secret 不带内容 hash，而且 Nginx 不自动重新加载证书。受控更新 Secret 后对应用/worker执行必要的滚动重启并验收；根 CA 更换还涉及客户端信任迁移，不能依赖重启解决。初始化 Job 不长期持有管理员密码，可在确认初始化成功并落实恢复办法后删除该 Secret。

## 6. 网络、LDAP 与验收

NetworkPolicy 默认拒绝进出；只开放网关 8443 入站，业务进程允许数据库 TCP 5432，worker 额外允许 HTTPS 443，DNS 允许 TCP/UDP 53。当前出站策略按端口限制，未绑定数据库/云目标 CIDR；正式环境应按真实数据库地址、安全组及 CNI/出口代理进一步收紧。策略只有在 CNI 支持时生效，节点来源、DNS 和 NAT 的具体行为须在目标环境验证。

LDAPS 默认未挂载配置且不允许 636 出站。接入时按[集成指南](integrations.md)通过 Secret 为 API 挂载 `LDAP_CONFIG_FILE` 及企业 CA，补充只到真实身份源的 636 egress。旧文件凭据引用也不是默认挂载范围，需独立受控配置；云 AK/SK 使用既有数据库密文及 keyring，无需把 AK/SK 放在这些 YAML 中。

发布后检查两个应用副本 Ready、worker 运行、Job 成功，再经三个真实域名验证：管理台登录/退出与 CSRF、不同部门/项目/个人隔离、Agent 单资产注册/人工确认/监控，以及无证书机器请求被拒绝。生产 HTTPS 测试始终验证证书，不能加 `-k`。

没有外部 LB 时可临时端口转发后，用浏览器本机 DNS/hosts 或 curl `--resolve` 指定真实证书域名；转发不会自动修改系统配置中的 origin 和端口：

```bash
kubectl --context YOUR_CONTEXT -n ai-devops port-forward service/ai-devops-gateway 10443:443
curl --cacert /secure/ai-devops/server-ca.crt \
  --resolve ops.your-company.com:10443:127.0.0.1 \
  https://ops.your-company.com:10443/api/v1/health
```

该示例只验证只读 health，浏览器登录和 Agent 注册必须使用与已配置 origin 完全一致的域名/端口。

本轮检查及限制见[交付记录](kubernetes-delivery.md)。Agent 仍通过独立安装包部署到受管服务器，不使用特权 DaemonSet，也未因平台迁移新增文件写入或远程更新能力。

参考：Kubernetes 官方 [Kustomize](https://kubernetes.io/docs/tasks/manage-kubernetes-objects/kustomization/)、[Service](https://kubernetes.io/docs/concepts/services-networking/service/)、[NetworkPolicy](https://kubernetes.io/docs/concepts/services-networking/network-policies/)、[安全上下文](https://kubernetes.io/docs/tasks/configure-pod-container/security-context/)与[Secret 最佳实践](https://kubernetes.io/docs/concepts/security/secrets-good-practices/)。
