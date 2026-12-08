# Go 与 Vue 开发规范及技能选型

日期：2026 年 12 月 8 日

适用技术栈：Go、Gin、PostgreSQL、Vue 3、TypeScript，前后端独立构建部署。目标是让业务规则可读、模块可替换、资产类型可扩展，并让接口安全通过可重复检查验证。

接口加密要求已确定：全部前后端接口使用 HTTPS，敏感数据按需要增加应用层加密。本文记录开发约束与技能选型；第 1.4 节所列 6 个技能已安装，当前业务与安全控制的实际覆盖范围见 [实现状态](implementation-status.md)。

## 1 技能筛选结果

### 1.1 Go 技能

建议以 [samber/cc-skills-golang](https://github.com/samber/cc-skills-golang) 作为 Go 技能来源，优先评审以下技能。它们是社区工程实践，不是 Go 官方规范。

| 技能与入口 | 适用目的 | 本项目采用边界 |
| --- | --- | --- |
| [golang-code-style](https://github.com/samber/cc-skills-golang/blob/main/skills/golang-code-style/SKILL.md) | 代码清晰度、控制流、注释和声明 | 优先可读性与早返回；格式交给 gofmt，不机械套用参数数量阈值 |
| [golang-structs-interfaces](https://github.com/samber/cc-skills-golang/blob/main/skills/golang-structs-interfaces/SKILL.md) | 小接口、组合、依赖边界 | 调用方定义所需接口，避免万能 Repository 和为每个结构体创建接口 |
| [golang-error-handling](https://github.com/samber/cc-skills-golang/blob/main/skills/golang-error-handling/SKILL.md) | 错误包装、分类及日志边界 | 优先标准库 errors、fmt 与 slog；不因技能偏好引入作者的错误处理依赖 |
| [golang-context](https://github.com/samber/cc-skills-golang/blob/main/skills/golang-context/SKILL.md) | 请求取消、超时、资源释放 | context 显式传递；持久化作业使用自身生命周期，不能靠脱离请求的 goroutine 保证完成 |
| [golang-design-patterns](https://github.com/samber/cc-skills-golang/blob/main/skills/golang-design-patterns/SKILL.md) | 构造、生命周期、架构与扩展 | 按具体问题应用；简单构造函数不强制 functional options，不为架构模式增加空层 |

该仓库技能相互引用，安装部分技能时需检查引用依赖。部分指令含强个人偏好，例如一律初始化 slice、按固定参数数量折行；项目以接口契约和实际业务为准，不把个人偏好提升为语言正确性规则。新增第三方技能不能改变已经确定的架构，也不能自行扩大工具执行权限。

Go 基础依据采用 [Effective Go](https://go.dev/doc/effective_go)、[Code Review Comments](https://go.dev/wiki/CodeReviewComments)；[Uber Go Style Guide](https://github.com/uber-go/guide/blob/master/style.md) 作为团队工程风格参考。它们是规范资料，不是可以直接安装的技能。

### 1.2 Vue 与前端技能

前端确定为 Vue，无需引入 React 或 Next.js 专用技能。

| 技能来源 | 覆盖范围 | 建议 |
| --- | --- | --- |
| [vuejs-ai 的 vue-best-practices](https://github.com/vuejs-ai/skills/blob/main/skills/vue-best-practices/SKILL.md) | Composition API、TypeScript、组件边界、显式数据流与 composables | 作为 Vue 开发主技能候选，最贴合本项目可读性要求 |
| [vuejs-ai/skills](https://github.com/vuejs-ai/skills) 中的 vue-router-best-practices、vue-pinia-best-practices、vue-testing-best-practices | 路由、状态管理和组件或端到端测试 | 开发对应功能时按需启用，避免一次加载全部规则 |
| [antfu 的 vue](https://github.com/antfu/skills/blob/main/skills/vue/SKILL.md) | Vue API 和响应式知识 | 可作为备选资料技能；不要与另一套 Vue 主技能重复施加相互冲突的偏好 |
| [antfu 的 pinia](https://github.com/antfu/skills/blob/main/skills/pinia/SKILL.md) 与 [vitest](https://github.com/antfu/skills/blob/main/skills/vitest/SKILL.md) | 状态管理与测试参考 | 按已锁定依赖版本核对；调研时 Vitest 技能标注基于 beta 版本，不能据此直接选择测试依赖版本 |

vuejs-ai 仓库声明其属于社区实验项目，不等于 Vue 官方标准。最终行为以锁定版本的官方文档、项目契约和验证结果为准。[项目说明](https://github.com/vuejs-ai/skills)

### 1.3 安全技能

优先采用 OpenAI 技能目录中的 [security-best-practices](https://github.com/openai/skills/blob/main/skills/.curated/security-best-practices/SKILL.md)，其声明覆盖 Go、JavaScript 和 TypeScript 的安全开发与检查。它不保证覆盖每个框架，也不代替依赖扫描、权限验证和部署检查。

[security-threat-model](https://github.com/openai/skills/blob/main/skills/.curated/security-threat-model/SKILL.md) 留给明确的威胁建模任务，适合上线前分析信任边界和攻击路径，不作为每次普通代码修改的强制流程。

### 1.4 引入方式

已安装到本机 Codex 技能目录的技能共 6 个：`golang-code-style`、`golang-structs-interfaces`、`golang-error-handling`、`golang-context`、`vue-best-practices`、`security-best-practices`。安装使用固定提交版本，来源、路径和入口校验值记录在 [技能版本清单](skills-lock.json)。其余技能保留为按需补充候选。

Go 技能引用的其他技能属于主题指引，本次未自动安装整套关联技能；涉及未安装主题时，使用项目规范及官方资料，后续按实际需求补充。安装不代表自动执行其中的脚本，也不代表所有规则都已加载；使用时读取任务相关引用。不同技能出现冲突时，以用户要求及适用的项目规范为准。

后续升级需对比固定版本、重新审阅变化并更新清单，不通过任意脚本直接批量运行整个技能仓库。

## 2 Go 代码标准

- 包围绕业务能力组织。handler 只做 HTTP 适配，service 协调业务，repository 负责存储；业务层不接受 Gin Context、不返回 pgx 或供应商 SDK 结构。
- 使用描述业务含义的名称，如 ResolveApprovers、AssignIPAddress；避免 Manager、Helper 或 utils 成为无边界功能集合。
- 用普通结构体和显式构造函数装配。只有需要隔离依赖或表达稳定扩展点时定义小接口，不引入通用 DI 容器或反射注册来简化表面代码。
- 错误处理优先早返回；用 errors.Is/As 分类，用包装补充上下文。错误只在明确边界记录一次，对浏览器只返回稳定错误码和请求 ID。
- 数据库和外部调用显式传递 context；并发有上限，锁、事务和资源释放有明确归属，不吞掉取消或超时。
- 权限、流程、申请摘要、审计与 Outbox 的一致性按架构事务边界执行；业务状态转换使用显式命令及前置条件，禁止通用更新接口任意改状态。
- 请求 DTO、领域对象和数据库记录按边界转换。更新字段采用允许列表，阻止通过 JSON 额外字段修改部门、角色或流程状态。
- 新资产字段优先通过元数据扩展；新供应商接入通过注册连接器扩展，不增加遍布各层的资产类型判断。
- 接口集合序列化明确区分空数组与缺失值；Go 内部 nil slice 本身合法，不为了表面统一进行无意义初始化。
- 注释解释业务规则、事务约束和取舍，不逐行复述代码。不以严格文件行数代替职责划分。

## 3 前端代码标准

- 使用 Vue 3 Composition API 与 `<script setup lang="ts">`，TypeScript 开启 strict。不靠 any 或大范围类型断言掩盖接口不一致。[TypeScript strict](https://www.typescriptlang.org/tsconfig/strict.html)
- 页面组合业务组件，组件保持职责明确，composable 封装可独立理解的状态或行为；避免将整页逻辑平移为一个巨大的 usePage。
- Props 输入、事件输出，明确每份状态的拥有者；computed 表达派生数据，watch 仅处理副作用。Pinia 保存确需跨页面共享的状态。
- 所有业务请求经过统一传输客户端和按业务域划分的 API 模块。组件不自行拼装凭据、重试策略、错误码处理或加密流程。
- 基于 OpenAPI 生成或维护类型客户端，生成代码与手写适配层分开，不手改生成文件。TypeScript 类型不代替后端输入校验。
- 列表、表单和待办处理均覆盖加载、空状态、权限失效、错误和冲突；路由切换取消过时请求，防止旧响应覆盖新上下文。
- 不信任动态资产配置中的 HTML、URL 或脚本。默认使用 Vue 文本转义，不把不可信内容当模板或直接传给 v-html；确需富文本时经过白名单清洗。[Vue 安全指南](https://vuejs.org/guide/best-practices/security.html)
- 对话框、表单和表格保留可访问标签、键盘操作和焦点管理；组件抽取应减少理解成本，不以复用率作为唯一目标。

## 4 接口加密与安全标准

### 4.1 所有接口强制传输加密

浏览器页面、API、登录回调、上传下载、SSE 和 WebSocket 全程使用 HTTPS 或 WSS。TLS 优先 1.3，必要时兼容安全配置的 1.2，禁用旧协议；证书验证不能在客户端或 Go 服务中关闭。认证接口不接受明文 HTTP 请求后再依赖重定向保护已发送的凭据。[OWASP TLS](https://cheatsheetseries.owasp.org/cheatsheets/Transport_Layer_Security_Cheat_Sheet.html)

生产中反向代理到 Go API 若跨主机或 Pod 网络，继续使用 TLS，并可通过 mTLS 标识工作负载。仅同机 loopback 或 Unix socket 可以在明确边界内承接已解密流量。数据库和对象存储等跨主机调用也配置 TLS。后端业务端口限制为可信入口可达，不能通过绕过代理的公网地址访问。

入口配置 HSTS、安全 Cookie 和必要安全响应头；仅信任指定代理提供的转发信息，不直接相信请求头中的客户端 IP、HTTPS 标志或身份。安全 REST 接口应仅提供 HTTPS。[OWASP REST](https://cheatsheetseries.owasp.org/cheatsheets/REST_Security_Cheat_Sheet.html)

### 4.2 敏感数据的额外保护

HTTPS 已加密 URL 路径、请求头和请求响应体在传输中的内容；它不会阻止终端用户、TLS 终止代理和应用本身看到明文，也不会自动清理代理、浏览器和应用的记录。

云密钥、私钥和数据库口令优先不返回浏览器，通过 secret reference、短时凭证和受控操作入口使用。确需让业务报文穿过不应解密的中间组件时，再评审标准化应用层加密方案，明确加解密端点、算法、密钥轮换、nonce 唯一性、重放窗口及失败处理，使用经过维护的实现，不自创协议。

禁止前端写死共享 AES/HMAC 密钥；前端包、环境变量和混淆代码均可被用户读取。Base64、URL 编码、摘要和普通 JWT 签名均不等于报文加密。应用层加密不替代 HTTPS、身份验证、对象权限或 XSS 防护；浏览器端恶意脚本仍可在加密前读取数据。

凭证不得进入 URL、浏览器持久化存储、错误信息、埋点或普通日志。敏感响应使用禁止缓存策略；文件下载按业务权限授权，避免长期公共下载链接。静态存储加密与传输加密分别配置。

### 4.3 身份 权限与滥用防护

| 风险 | 必须落实的控制 |
| --- | --- |
| 越权访问 | 每次请求校验操作、对象、字段和部门项目范围，导出、关系查询和批量操作同样校验 |
| Cookie 会话滥用 | Secure、HttpOnly 和合适的 SameSite；状态变更校验 CSRF 和可信 Origin，登录后轮换会话标识，退出与停用立即撤销 |
| 跨域调用 | CORS 来源允许列表；CORS 不是身份认证，也不能阻止服务端脚本请求接口 |
| 重复审批与重放 | 高风险写入绑定身份、操作、对象及幂等键，校验任务版本；同键不同参数拒绝，不以时间戳单独防重放 |
| 暴力尝试与资源耗尽 | 登录按账户及来源组合限流；API 按身份、路由及资源成本设置额度、请求体上限、并发和超时 |
| 注入与批量赋值 | 参数化查询、白名单字段和排序；服务端验证类型、长度、枚举及对象引用，未知可写字段拒绝 |
| XSS 与供应链风险 | 模板安全、合适 CSP、锁定依赖、漏洞及密钥扫描，前端不存放长期秘密 |
| 高风险操作 | 管理授权、凭证使用、生产变更与销毁要求明确权限，必要时二次认证及审批，并审计结果 |

只对可信来源提供业务文件和外部访问目标；附件、云连接和通知回调分别处理路径穿越、SSRF、恶意内容及重定向检查。审计和日志记录授权结果与对象引用，不记录明文秘密。

## 5 自动检查与验收

下表作为代码工程的质量门禁；实际检查结果与未完成项见 [实现状态](implementation-status.md)，GitHub Actions 以远端实际执行结果为准。

| 层次 | 规划检查 | 重点 |
| --- | --- | --- |
| Go | gofmt、go vet、固定版本 golangci-lint、go test、govulncheck | 格式、错误、资源使用、依赖漏洞；并发代码增加 race 检测 |
| Vue | ESLint、统一格式化、vue-tsc、Vitest、生产构建 | 类型、组件行为和构建一致性；按需配置 Playwright 验证关键闭环 |
| 契约 | OpenAPI 校验、兼容性检查、客户端生成差异 | 前后端类型、错误码、分页和枚举保持一致 |
| 安全 | 跨部门和字段越权、会话撤销、CSRF、CORS、限流、TLS 配置与日志脱敏检查 | 用失败场景验证控制实际生效 |
| 可靠性 | 并发审批、事务回滚、worker 重启、租约过期、重复请求与外部未知结果 | 不重复流转，不误删资产，不丢失交付记录 |

测试优先覆盖安全边界、业务状态和并发不变量，不为简单转发函数堆砌 Mock，不用实现细节断言替代用户可见行为。新增资产类型应验证无需修改通用 CRUD，新增云连接器应验证遵守权限、字段来源和同步身份规则。
