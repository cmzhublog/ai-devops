# Kubernetes 部署交付记录

日期：2026-12-09。

## 交付内容

- `deploy/k8s/base`：Namespace（Restricted Pod Security）、应用 Deployment × 2、独立 worker、网关 LoadBalancer Service、PDB、ConfigMap、迁移及显式初始化 Job、NetworkPolicy。
- 应用 Pod 由 gateway/web/api/agent-control 四个容器组成，保留三个专用 Unix Socket；只读根文件系统、非 root、无额外 capabilities、不自动挂载 ServiceAccount Token。优先将应用副本分散到不同节点。
- TLS 在网关终止，单个 TCP 443 按 SNI 区分管理台、注册和强制 mTLS 机器入口；证书和凭据从外部 Secret 挂载。机器 CA 私钥仅挂载控制面。
- `addons/postgres`：可选单实例 PostgreSQL 17，20 Gi PVC、服务端 TLS、拒绝明文远端连接；默认也可使用外部 PostgreSQL。
- `scripts/deploy-k8s.py`：强制指定 context、示例配置拦截、先迁移后 rollout、可选 bootstrap、失败 Job 快速停止、运行中 Job 保护与发布状态等待。
- CI 增加固定工具版本的 Kustomize/schema 校验与发布保护测试；文档说明镜像构建、真实域名、Secret 准备、初始化、更新、备份和恢复。

## 实际执行的验证

| 检查 | 结果 |
| --- | --- |
| Kustomize 渲染 | 应用、数据库附加清单与脚本 render-only 成功 |
| kubeconform v0.7.0 严格校验 | Kubernetes 1.35.0 schema：18 个资源全部有效，无跳过 |
| API Server dry-run | 临时集群内新命名空间验证最终应用清单通过；数据库清单通过 |
| 发布脚本保护测试 | 5 项通过：无 context、未配置示例、失败迁移、运行中 Job、显式初始化及顺序 |
| Python 语法与 Git 空白 | 通过；Python 缓存定向到忽略目录 |
| 实际首次发布 | 独立 kind v0.27.0 / Kubernetes v1.32.2 测试集群；迁移、初始化依次成功，应用 2/2、每 Pod 4/4 容器、worker 1/1、数据库 1/1，20 Gi PVC Bound |
| 后续更新 | 不带 bootstrap 再发布，重建已完成迁移 Job，迁移后完成应用滚动更新；未重置管理员 |
| HTTPS 链路 | 临时专用 CA 严格校验，验证 SNI、前端、API health、管理员登录/退出、Agent 权限与匿名拒绝 |
| 注册及机器边界 | 注册入口无令牌返回 401，注册域名不能访问浏览器 API；无客户端证书且伪造头的机器请求返回 400 |
| 数据库明文拒绝 | 以 `sslmode=disable` 连接被 pg_hba 明确拒绝，应用及迁移使用 verify-full 成功 |

临时测试最初使用 Ed25519 签名的数据库服务端证书，触发 PostgreSQL/pgx SCRAM channel binding 兼容错误；换为 SHA-256 签名的 RSA 服务端证书后完整发布通过。没有关闭 TLS 或降低认证。指南已补充证书兼容要求，发布脚本同时改进为检查 Job Failed 后立即停止，而非等完成条件超时。

针对已有已完成 Job 使用不同模板执行完整 apply dry-run 会触发 Kubernetes 的不可变字段保护；最终 dry-run 改在独立新命名空间完成。正式升级由脚本仅重建已结束 Job，不删除仍运行的 Job。

## 验收边界

使用单节点临时 kind 集群、独立随机口令/CA、单独 kubeconfig 和本地镜像；Service 在测试覆盖中为 ClusterIP 并经端口转发验证 HTTPS。未部署到用户现有集群，原 context 未改变，未迁移或修改真实业务数据。测试集群及其持久数据在结束时清理。

未执行目标生产环境的 LoadBalancer、DNS、NetworkPolicy 隔离效果、外部数据库/LDAPS、真实阿里云请求、多节点故障/PDB 排空或备份恢复验收；未在远端运行 GitHub Actions，也没有把镜像发布到用户镜像仓库。Kubernetes 1.32.2 只是本机缓存测试镜像，生产应选受维护版本。

数据库附加组件不是高可用方案。发布脚本也不是跨资源事务或数据库自动回滚器，必须串行发布并使用兼容迁移。Agent 文件/配置执行和后台自更新能力没有因本次部署改动而实现。

操作步骤见 [Kubernetes 部署指南](kubernetes-deployment.md)。
