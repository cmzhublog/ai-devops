# 运维管理系统

面向企业内部的组织权限、资产配置管理和审批交付平台。采用 Vue 3 与 TypeScript 前端、Go 后端、PostgreSQL 数据库，前后端独立构建部署，全部浏览器接口经 HTTPS 调用。

已实现基础工程、登录退出、持久化安全会话、用户、部门、角色、用户组和授权绑定的增删改查，以及部门范围 RBAC；新增元数据资产、IPAM、关系、项目、审批交付、站内通知、审计查询、LDAPS 和阿里云只读同步。完整 V1 仍在开发，具体边界见 [实现状态](docs/implementation-status.md)。

## Docker Compose 部署

需要 Docker Compose、Bash、OpenSSL 和 Python 3：

```bash
make deploy
```

统一访问 [https://localhost:9443](https://localhost:9443)，网站证书仅挂载网关。网关通过本机 Unix Socket 访问前端与 API，数据库采用独立内部 TLS，数据库和业务后端不发布端口；Agent 注册与机器通道额外由网关发布回环 9444 / 9445。重复部署保留已有数据库与账号。

账号 `admin`，初始密码位于本机 `.local/admin-password`。浏览器需先信任 `.local/certs/ca.crt`，不要关闭证书验证。脚本不修改系统信任设置。证书、自定义域名、日志和停止操作见 [部署说明](docs/deployment.md)。

## Kubernetes 部署

提供 Kustomize YAML、双副本应用、独立 worker、TLS 网关、迁移/初始化 Job、NetworkPolicy 与可选持久化 PostgreSQL。证书仍放在网关，机器 CA 私钥仅提供给 Agent 控制面。

配置镜像、域名和 Secret 后，按 [Kubernetes 部署指南](docs/kubernetes-deployment.md)运行顺序发布脚本；清单位于 [deploy/k8s](deploy/k8s/README.md)。不能直接 apply 全部资源来代替迁移顺序。

## 宿主机开发

可选使用 Go 1.27.4、Node.js 26.7 和 npm 11.19 在宿主机开发：先执行 `make setup database migrate bootstrap`，前端执行 `npm ci`，再分别启动 `make api` 和 `make frontend`，开发入口为 https://localhost:5173。

已有数据库时跳过 bootstrap，它不会重置密码。宿主机开发与 Compose 网关模式分别管理进程，不应把开发服务作为生产入口。

## 检查与生成

```bash
make database
make test
docker compose --env-file .env -f deploy/compose.yaml up -d --wait
SMOKE_ORIGIN=https://localhost:9443 node scripts/smoke.mjs
```

代码检查需要宿主机 Go 和 Node.js。make database 临时开放回环测试端口，make test 在独立 schema 执行集成与 race 测试，再执行前端类型、Lint、测试和构建；之后恢复默认 Compose 配置，撤下测试端口。smoke 需要 Compose 网关运行，通过本地 CA 验证真实 HTTPS 入口，不打印凭据。直接 go test 未设置 TEST_DATABASE_URL 时，数据库测试会明确跳过。

```bash
cd frontend
npm run generate:api
cd ../backend
go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0 generate
```

生成文件勿手改。CI 见 `.github/workflows/ci.yml`，尚未在 GitHub 执行。

## 文档

- [架构设计](docs/architecture-v1.md)
- [开发规范与技能选型](docs/development-standards.md)
- [实现状态](docs/implementation-status.md)
- [部署说明](docs/deployment.md)
- [Agent A1 安装、资产绑定与最新监控](docs/agent-runtime.md)
- [Agent 监控、文件配置与远程更新完整设计](docs/agent-architecture.md)

目标仓库：[cmzhublog/ai-devops](https://github.com/cmzhublog/ai-devops)。

业务配置步骤见 [操作指南](docs/usage-v1.md)，LDAP 与阿里云部署接入见 [集成说明](docs/integrations.md)。外部集成默认禁用，真实环境与生产验收尚未完成。
