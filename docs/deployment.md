# 前后端分离部署说明

当前提供开发运行方式和独立镜像构建定义，尚未交付可直接用于生产的完整部署编排。生产启用前需要完成 [实现状态](implementation-status.md) 中列出的功能、安全及运行前置条件。

## 独立构建

后端镜像包含 api 与 worker 二进制，以 UID 10001 运行。前端镜像仅发布 Vite 生产产物，由 Nginx 托管，不使用开发或 preview 服务。

```bash
docker build -t ai-devops-api:local backend
docker build -t ai-devops-web:local frontend
```

部署时挂载经过评审的 Nginx 配置和证书；后端注入私密环境。`deploy/nginx.conf` 是本机预览参考，使用 localhost 证书、host.docker.internal 上游和 9443 端口，不能直接代替生产域名、网络与证书配置。容器访问宿主 API 时，需使 API 监听容器可达的地址，并通过防火墙限制到可信入口。

前后端可分别发布。推荐公共入口 `/` 托管前端、`/api/v1` 转发 Go API；跨主机或 Pod 的上游始终验证 TLS，按需启用 mTLS，禁止关闭代理证书验证。

## 环境与证书

| 后端参数 | 用途 |
| --- | --- |
| DATABASE_URL | PostgreSQL URL，强制 sslmode=verify-full，并配置 CA |
| ALLOWED_ORIGINS | 逗号分隔的准确 HTTPS Origin，不含路径和通配符 |
| TLS_CERT_FILE 和 TLS_KEY_FILE | API 证书和私钥，运行 UID 必须可读取 |
| API_ADDRESS | 监听地址，默认 127.0.0.1:8443 |
| BOOTSTRAP_PASSWORD_FILE | 仅空库初始化命令读取的私密密码文件 |

生产证书由企业或受信公有 CA 签发，私钥通过秘密服务或只读文件注入。不要把 `.local` 开发密钥复制进镜像，不分发开发 CA 作为生产信任根。部署环境负责证书续期、过期告警和密钥轮换。

生产区分数据库迁移身份与业务运行身份，禁止应用使用超级用户，审计表仅允许业务账号追加。迁移单独执行，不让多个 API 启动时竞争改结构。

## 浏览器安全头

参考配置限制脚本、连接、框架和对象来源。Ant Design Vue 会生成运行时样式，当前 style-src 保留 unsafe-inline；script-src 不允许 unsafe-inline 或 unsafe-eval。如需收紧样式策略，先验证组件库 nonce 支持，不能删除安全策略来修复渲染。

生产域名验证全站 HTTPS、证书续期和子域兼容性后再启用 HSTS；localhost 不下发长期 HSTS。Cookie 保持 Secure、HttpOnly、适当 SameSite，写入验证 CSRF 和可信 Origin。

## 运行验证

上线前验证证书主机名、上游 TLS、Cookie、CORS 和 CSRF、权限范围、限流、请求大小、日志脱敏、备份恢复和最小数据库权限。现有 GitHub Actions 配置尚未在远端运行；镜像定义和配置不代表生产已经就绪。
