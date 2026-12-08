# 运维管理系统

面向企业内部的组织权限、资产配置管理和审批交付平台。采用 Vue 3 与 TypeScript 前端、Go 后端、PostgreSQL 数据库，前后端独立构建部署，全部浏览器接口经 HTTPS 调用。

已实现基础工程、登录退出、持久化安全会话、用户和部门查询及创建、角色定义查询和部门范围 RBAC。完整 V1 仍在开发，具体边界见 [实现状态](docs/implementation-status.md)。

## 本地启动

需要 Go 1.27.4、Node.js 26.7、npm 和运行中的 Docker。首次运行：

```bash
make setup
make database
make migrate
make bootstrap
cd frontend
npm ci
cd ..
```

分别在终端启动 `make api` 和 `make frontend`。可选执行 `make worker` 清理过期会话与限流记录。

管理台：[https://localhost:5173](https://localhost:5173)。账号 `admin`，初始密码位于本机 `.local/admin-password`，不要提交或分享该文件。bootstrap 只适用于空库，不会重置已有密码。

setup 生成开发 CA 和私密配置，不修改系统信任。浏览器使用前需自行信任 `.local/certs/ca.crt`，不能关闭证书验证。API、前端代理与数据库均验证证书。开发 CA 有效期 365 天，服务证书 90 天，只用于本地开发。

本次使用临时 Go 工具链；系统尚无 Go 时可临时执行 `make GO=/tmp/ai-devops-toolchain/go/bin/go api` 等命令。长期开发请安装指定版本。

## 检查与生成

```bash
make test
node scripts/smoke.mjs
```

make test 需要数据库，在独立 schema 执行集成与 race 测试，再执行前端类型、Lint、测试和构建。smoke 需要前后端运行，通过本地 CA 验证真实 HTTPS 代理，不打印凭据。直接 go test 未设置 TEST_DATABASE_URL 时，数据库测试会明确跳过。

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

目标仓库：[cmzhublog/ai-devops](https://github.com/cmzhublog/ai-devops)。
