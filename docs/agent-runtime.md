# Agent A1 安装、绑定与监控

日期：2026-12-09。当前版本：`0.1.0`，Linux amd64/arm64。

## 已交付范围

- Go Agent 主动通过 HTTPS 接入，不监听 SSH 或其他管理入站端口。
- 从现有服务器/ECS 资产生成短期单资产注册配置；本机生成 Ed25519 私钥和自动派生 ID，机器证书认证。
- 首次进入待确认，管理员核验后才接收监控；支持明确吊销及受控重新绑定，重绑增加身份代次并清理旧监控游标。
- 采集 CPU 使用率/iowait、逻辑核数、系统负载、内存/Swap、指定文件系统、磁盘 I/O、网卡及可选固定 systemd 服务状态；管理台提供最新快照及采集/过期提示。
- 30 秒默认采样；本地持久缓存最多 30 分钟、20 MiB 或 128 批次，任何上限先到均淘汰最旧数据并记录丢弃；服务端确认持久处理游标后清理已确认批次。
- 机器证书默认有效 24 小时，剩余 8 小时开始使用同一本机密钥续期。吊销、旧身份代次、已删除资产均被拒绝，不因 TLS 会话复用放行。

**尚未实现**：历史时序存储和趋势、远程文件/配置写入、任务执行与 Supervisor、签名发布及后台手动自更新、TPM、自动 CA 根轮换和高可用。这些继续按[完整设计](agent-architecture.md)实施；A1 没有开放万能 shell、sudo、文件写入或假更新接口。

## 1. 本地平台部署

```bash
make deploy
```

本次新增独立 `agent-control` 进程、机器签发 CA、Agent 网关服务端证书和专用 Unix Socket。网站证书与机器入口的服务端私钥只挂载网关；机器 CA 私钥只挂载签发控制面，不进入普通 API、worker、Agent 安装包或数据库。

| 本地入口 | 用途 |
| --- | --- |
| `https://localhost:9443` | 原管理台与 Cookie/CSRF API |
| `https://localhost:9444/agent-enrollment/v1/enroll` | 注册入口，仅接收短期令牌与 CSR |
| `https://localhost:9445/agent/v1/…` | 强制机器证书，只有当前绑定身份可用 |

三个端口均默认只映射宿主机回环地址；受管服务器不新增监听。控制面只监听 Unix Socket，通过 TLS 验证后的网关身份与数据库凭据指纹再次认证。外部伪造证书头、普通 TCP 转发头、用户 Cookie 或 Origin 不能替代机器身份。

本地注册配置中的公开 CA 来自当前开发信任根；私钥始终不下发。`.local/certs/agent-ca.key` 和相关 CA/凭据必须独立备份，不能只备份业务数据库。脚本遇到不完整 CA 不会自行重建覆盖身份。

真实服务器不能连接开发电脑的 `localhost`。在正式环境使用前，须配置可达域名、DNS/防火墙、受信服务端证书、独立注册与强制 mTLS 入口，并设置 `AGENT_ENROLLMENT_ORIGIN`、`AGENT_PUBLIC_ORIGIN`。生产建议分别使用域名的 443 端口；当前 Compose/Nginx 为本地端口示例，不会因为改了 URL 就自动获得正确公网证书。企业服务端 CA 与数据库 CA 分离时，使用部署覆盖文件为 API 的 `AGENT_SERVER_CA_FILE` 挂载正确公开 CA；公有 WebPKI 可使用系统信任库。不要关闭证书校验来完成接入。

## 2. 构建安装包

需要仓库已锁定的 Go 工具链和 Python 3：

```bash
make agent-build
```

输出均在忽略提交的 `.local/agent-dist/`：

| 文件 | 用途 |
| --- | --- |
| `agent-linux-amd64` / `agent-linux-arm64` | 对应架构的静态 Linux 二进制 |
| `ai-devops-agent-linux-amd64.tar.gz` / `…arm64.tar.gz` | 包含二进制、引导安装脚本、systemd 单元、示例配置与完整性摘要 |
| `SHA256SUMS` | 构建产物校验值 |

安装包不包含注册令牌、平台 CA 私钥、机器私钥或本机状态。此阶段构建包还不是 TUF/公司签名发布包；摘要只能校验完整性，不能单独证明发布者。首次安装需从受信代码/CI/受控分发渠道取得程序和独立确认的摘要，不执行任意下载脚本。

## 3. 现有资产发起绑定

1. 刷新管理台，在资产中心选择未删除的“服务器”或“阿里云 ECS”资产，点击行内 **Agent**。
2. 具备 `agent.enroll` 和该资产读取/对象范围权限的管理员填写注册原因，点击“生成单机注册配置”。有效期 10 分钟，单资产，最多保留 3 份未过期配置。
3. 下载 `enrollment.json`，只安全交付给该资产对应服务器。页面不会把令牌显示为正文，也不写浏览器持久存储，关闭面板即清理内存中的配置。
4. 安装包准备好以后再生成令牌，避免在构建/传包阶段耗尽有效期。令牌不放命令行、URL、镜像或普通日志；下载文件按 0600 保存，成功注册后删除原始分发副本。
5. 阿里云 ECS 会使用加固元数据接口读取实例 ID，和 CMDB 可信云账号/地域/外部实例身份匹配；不读取 RAM 凭据。其他主机选择当前可读的 DMI、应用专用 machine-id 或持久随机来源，不为读取硬件信息擅自提权。
6. Agent 注册成功后显示“待确认绑定”，管理员核对目标资产、主机名、Agent ID、来源及摘要，再填写原因点击“核验并确认绑定”。之后才接受监控。

同一个 ID、同一资产已有有效绑定时不会被新客户端覆盖。机器 ID 是识别标识，不是认证口令；完整复制私钥和状态的软件克隆仍存在识别边界，A1 未提供 TPM 证明或完整的冲突会话隔离。业务部门、项目、个人使用人始终来自平台资产，不接受机器自由上报授权归属。

## 4. Linux 首次安装

目标需为支持 systemd、`useradd`、`install`、`sha256sum` 的 Linux。发行版/架构仍需在实际环境验收，当前不是所有 Linux 的通用安装承诺。通过镜像、云初始化、云助手或受控软件分发将安装包和注册配置交到服务器，无需 SSH。

解压对应架构包后，由管理员使用可信渠道确认的二进制摘要执行：

```bash
chmod 600 /secure/enrollment.json
sudo bash ./install.sh ./agent /secure/enrollment.json '<独立确认的 agent SHA256>'
```

`install.sh` 会：

- 先核对二进制摘要，拒绝覆盖已有注册身份；创建专用非 root 用户。
- 将程序安装在 root 管理的版本目录，配置置于 `/etc/ai-devops-agent/config.json`。
- 建立 0700 状态目录，将一次性配置复制为该用户可读的 0600 文件。
- 安装并启动 systemd 服务；无新增入站监听、无 capabilities，状态目录以外文件系统只读。

正常查看状态：

```bash
systemctl status ai-devops-agent
journalctl -u ai-devops-agent --since '10 minutes ago'
```

日志不包含令牌和私钥；不要把整个身份目录作为排障附件。注册完成后内部 `enrollment.json` 会删除，身份状态中的令牌也清空；安装时外部分发的原文件需由管理员删除。

## 5. 本机配置与监控语义

示例文件见 [config.example.json](../deploy/agent/config.example.json)，配置更改由本机管理员维护，本阶段还不能从管理台远程修改。

```json
{
  "state_dir": "/var/lib/ai-devops-agent",
  "interval_seconds": 30,
  "filesystems": ["/"],
  "interfaces": [],
  "disks": [],
  "services": []
}
```

- `interval_seconds` 限制 15–300 秒；文件系统、网卡和磁盘各最多 16 项，systemd 服务最多 8 项。空设备列表会发现有限数量的设备，排除 loopback、常见临时网卡、loop/ram 磁盘；可用明确允许列表覆盖。
- 服务仅查询 `/usr/bin/systemctl show` 的固定 ActiveState 参数，名称严格校验，不拼 shell，不读取进程环境或提供任意命令；该路径不适用的系统会报告服务采集不可用。
- CPU 首样本等待下一个有效区间，不补 0；计数器重置不计算负速率。内存展示可用量而不是把全部缓存算为业务占用；I/O/网络原始值是累计计数，不伪装成即时速率。
- 文件系统应配置本机已批准的本地挂载点。A1 未隔离可能长期阻塞的网络文件系统调用，不把 NFS 等不受控路径纳入当前运行保证。
- 采集错误使用受限状态码，部分失败不等于主机使用率 0。界面同时显示采集时间、心跳、缺口/丢弃和过期状态。
- 服务端只保存最新快照及有限游标；旧序号视为已处理，旧采集时间不能覆盖新快照，不提供历史原始样本。证书/绑定生效检查与游标保存处于同一事务。

主机 Agent 应安装在宿主机命名空间；容器中的 procfs/文件系统视图可能与 cgroup 限额不同，本阶段不声称容器资源监控语义已经实现。Linux 容器端到端测试仅证明协议与采集程序可运行。

## 6. 权限、吊销与重新注册

| 权限 | 功能 |
| --- | --- |
| `agent.read` | 查看有权资产上的身份状态；列表最多 500 个 |
| `agent.metrics.read` | 独立查看最新监控；仅有 Agent 读取不自动获得指标权限 |
| `agent.enroll` | 生成指定资产的注册配置 |
| `agent.confirm` | 人工核验并启用待确认绑定 |
| `agent.revoke` | 吊销当前身份 |
| `agent.rebind` | 在吊销后明确重新绑定，不能自动接管 |

每项操作还必须有资产读取权限、部门范围和项目/个人对象授权。内置平台管理员迁移后具备这些 Agent 权限；普通角色不自动获得。已注册但未吊销的 Agent 会保护资产删除，须先吊销身份再进入回收站。

重装、证书过期、丢失密钥或机器主特征变化时：停止旧服务，平台吊销旧身份，核对资产后勾选“明确重新绑定”生成新配置，受控保存/隔离旧私有状态，按首次安装重新注册并人工确认。引导脚本拒绝覆盖旧身份，需管理员完成上述恢复准备；不能简单删除 CA 或根据相同 ID 恢复权限。A1 未提供远程自更新/自动重装恢复工具。

## 7. 接口、验证与当前边界

浏览器契约为 [OpenAPI 3.0](../api/openapi.yaml)，机器协议单独采用能表达原生 mTLS 的 [OpenAPI 3.1](../api/agent-openapi.yaml)。机器入口不接受用户会话，不因为复用 Go 框架而取消现有浏览器 CSRF。

本地可运行核心检查：

```bash
make database
make test
make agent-build
```

实际 Linux 二进制端到端测试使用独立 schema 和临时 TLS 服务，不把开发宿主机注册到真实 CMDB：

```bash
set -a; . ./.env; set +a
export TEST_DATABASE_URL="$DATABASE_URL"
export AGENT_CONTAINER_SMOKE=1
export AGENT_TEST_BINARY="$PWD/.local/agent-dist/agent-linux-arm64"
cd backend
go test -v ./internal/transport/httpapi -run TestLinuxAgentContainerEnrollmentMonitoringAndRevocation -count=1
```

`AGENT_TEST_BINARY` 按本机 Docker 架构换成 amd64 或 arm64；该测试需要 Docker Desktop/宿主机网络可达。默认 Go 回归会明确跳过这一可选容器测试，CI 已增加独立调用，但未据此宣称远端 Actions 已通过。

完整目标设计中的长轮询任务、配置备份/回滚、时序历史、灰度和自更新仍是后续阶段。当前控制面只暴露注册、心跳、最新监控、证书续期和管理身份操作，不能执行服务器命令。
