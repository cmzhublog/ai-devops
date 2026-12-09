# Kubernetes 部署清单

完整步骤见 [Kubernetes 部署指南](../../docs/kubernetes-deployment.md)。

- `base/`：Kustomize 基础清单、网关/前端 Nginx、应用和 worker、顺序发布所需 Jobs、NetworkPolicy。
- `overlays/production/`：镜像仓库与版本示例，部署前必须修改域名及镜像。
- `addons/postgres/`：可选单实例 TLS PostgreSQL + 20 Gi PVC，不提供数据库高可用。

本目录不包含 Secret 值、私钥或真实凭据，也不创建 Agent DaemonSet。

只渲染：`kubectl kustomize deploy/k8s/overlays/production`。

首次发布使用 `python3 scripts/deploy-k8s.py --context YOUR_CONTEXT --bootstrap`；后续发布去掉 `--bootstrap`。运行前必须准备证书、数据库和 Secret，按指南替换示例。不要对包含 Jobs 的完整渲染结果直接一键 apply，以免应用早于迁移启动。
