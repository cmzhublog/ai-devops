# LDAP 与阿里云接入

当前实现只接阿里云 ECS / RDS；企业账号接入采用 LDAP。默认 Compose 不配置外部凭据，仅 worker 开放云 API 出口，保留本地管理员。本文中的示例域名和引用不是可用凭据。真实环境的目录连通性、RAM 权限和云响应需要配置后验收。

## LDAP

使用 `deploy/ldap.example.json` 配置 LDAPS 地址、Base DN、只读查询账号及属性名。仅支持 `ldaps://`；CA 和主机名必须匹配，禁止跳过证书校验。当前不支持明文 LDAP 或 StartTLS。配置不可从浏览器修改。

登录名默认取 uid，显示名取 cn，不可变身份取 entryUUID。AD 可配置 sAMAccountName / objectGUID / displayName。身份属性必须是不可复用的稳定标识，不能使用 uid、邮箱或 DN 代替。客户端不追随目录引用，不执行匿名绑定；查询结果必须唯一。

配置、查询账号密码和企业 CA 分别保存到 `.local/integrations/` 等私有目录，并在私有 `.env` 中配置三个绝对路径：

```dotenv
LDAP_CONFIG_PATH=/absolute/private/ldap.json
LDAP_PASSWORD_PATH=/absolute/private/ldap-password
LDAP_CA_PATH=/absolute/private/directory-ca.crt
```

外围目录应仅宿主用户可访问（0700）。Compose 单独挂载上述文件，容器运行 UID 为 10001，挂载文件需对该 UID 可读；文件可在私有外围目录内设置为 0644，不得把外围目录开放给其他用户。证书不是秘密，查询账号密码不得进入 Git。

```bash
docker compose --env-file .env -f deploy/compose.yaml -f deploy/compose.ldap.yaml up -d --build --wait
```

管理员通过“用户管理 → 导入 LDAP 用户”填写登录名和负责部门。系统固定稳定身份并创建独立账号，不合并同名本地账号，不从 LDAP 自动授予本地角色。随后在授权管理中配置访问权限。LDAP 用户使用同一登录页面，密码只向目录校验，本地不能重置；目录不可用或稳定身份变化时拒绝登录。

LDAP 会话有效期为 15 分钟，本地会话仍为 8 小时。目录停用对新登录立即生效；已建立会话最长持续到 15 分钟到期。本系统停用和权限撤销仍立即影响已有会话。尚未实现 LDAP 组织/用户组批量同步、增量同步与目录停用推送；需要立即封禁时在本系统同步停用。系统禁止移除最后一位长期本地管理员；保留本地应急管理员并按企业要求保管，勿把目录凭据填入资产属性或审批意见。

## 阿里云只读同步

在“项目管理”配置负责部门、环境和运维支持组，再在“云账号”选择项目和地域，直接填写阿里云 **AccessKey ID（AK）** 与 **AccessKey Secret（SK）**。账号地域和归属创建后固定，一个账号记录表示一个地域范围。

使用具有 `ecs:DescribeInstances`、`rds:DescribeDBInstances` 所需权限的只读 RAM 用户，不使用主账号 AK。当前只调用查询 API，不创建、修改或销毁云资源。参见[阿里云 AccessKey 安全建议](https://www.alibabacloud.com/help/en/ram/product-overview/best-practices-for-identity-and-access-control)。

- AK / SK 为 16–128 位，不能包含空格或换行。AK 仅支持英文字母和数字；SK 支持英文字母、数字和 `+ / = _ -`。
- 编辑已配置的账号时，SK 留空保留原值；更换 AK 必须同时填写对应 SK。SK 保存后不回显，关闭表单清空内存输入，不存入浏览器持久化存储。
- HTTPS 保护录入链路；后端使用标准库 AES-256-GCM、随机 nonce 加密 SK 后写入独立凭据表，附加认证数据绑定账号 ID 和 AK。数据库、任务快照、审计和错误中不记录 SK 明文。AK 本身作为标识保存在数据库并向有读取权限的用户展示。
- 加密主密钥仅由 API 和 worker 读取，数据库、前端、网关不挂载；失去主密钥就无法解密已有 SK。

### 部署与主密钥

`make setup` 首次生成 `.local/cloud-keyring.json`（32 字节随机 AES 密钥），私有目录权限 0700、源文件 0600。Compose 挂载副本位于私有 `.local/compose/`，文件 0444 仅为容器 UID 可读；外围目录仍为 0700。文件和副本均受 Git 忽略保护，不能上传或输出。`make deploy` 自动迁移并挂载，worker 通过独立出口网络调用阿里云 HTTPS API；API 和数据库仍在内部网络。

生产可通过私有 `.env` 的 `CLOUD_KEYRING_PATH` 指定独立 keyring 文件的绝对路径；文件需允许容器 UID 10001 读取，并位于受限目录中。本机直接运行 Go 服务时设置 `CLOUD_KEYRING_FILE` 指向同一个私有文件。

keyring 使用 JSON，含 `active`（当前写入密钥 ID）和 `keys`（ID 到 Base64 编码的 32 字节密钥映射）。此处不提供可复用密钥。必须将真实文件安全备份到数据库备份之外，并限制备份访问；恢复数据库时也需要对应 keyring。不要删除文件后重新生成来替代备份恢复。

轮换时先备份并在 `keys` 加入新密钥，保留所有仍被密文引用的旧密钥，再将 `active` 改为新 ID，执行 `make deploy` 让 API / worker 加载相同版本。新录入和更换的 SK 使用新密钥；旧密文仍用记录中的 ID 解密。当前不提供全库重加密命令，确认所有旧密文均已重写前不能删除旧密钥。无法解密时明确失败，绝不降级明文存储。

### 从旧文件引用迁移

旧记录保留其引用；在云账号编辑页录入 AK/SK 后，凭据原子写入数据库并清空引用。正在排队的任务每页读取账号当前凭据，迁移和更换密钥后无需重新创建账号；旧任务快照中的引用不优先于数据库凭据。

尚未迁移的旧记录可额外使用 `deploy/compose.aliyun-files.yaml`，并设置 `CLOUD_CREDENTIALS_PATH`，继续只读挂载 `<credential_reference>.json` 给 worker。文件含 `access_key_id`、`access_key_secret`、可选 `security_token`；外围私有目录保持 0700，挂载子目录允许 UID 10001 遍历和读取。新界面不再要求创建凭据文件。原 `compose.aliyun.yaml` 仍可用于兼容部署命令，但不再挂载凭据文件。

“云同步与差异”手动启动同步。流程为：

1. 同范围唯一任务入库，worker 每次处理一页（100 条），单轮最多 50 页 / 5000 条。
2. 云 API 在事务外调用，25 秒 HTTP 超时，90 秒租约，fencing token 防止旧 worker 覆盖新结果；每页最多尝试 5 次，暂时失败 30 秒后重试，失败任务可取消后重新启动。
3. 完整成功后生成 CREATE / UPDATE 提议；未完成的分页、权限失败和凭据缺失均不能增加缺失次数。
4. 人工逐批确认（最多 20 条），重新检查权限和资产版本；任一冲突则整批回滚。业务名称、生命周期、负责人和公共运维元数据保留，仅合并连接器映射的技术属性。手动登记资产不会按 IP 或名字自动合并，已删除资产也不会自动恢复。
5. 同账号、类型内以外部 ID 匹配；账号固定提供商和地域。连续三轮完整成功未发现只标记“待人工核验”，不自动退役或删除云资源。缺失质量在差异预览中展示。

默认不自动创建周期计划，避免配置后立即大批拉取。周期调度、更多地域的分片、大规模异步导入导出、逐字段冲突策略和云 API 扩展在当前接口之上继续演进。凭据文件不可读或数据库密文无法解密时任务明确显示 `credentials_unavailable`，不会返回原始 SDK 错误或泄露凭据。

## 依赖依据

LDAP 客户端使用 [go-ldap/ldap](https://github.com/go-ldap/ldap)，云调用使用[阿里云官方 OpenAPI SDK](https://github.com/aliyun/darabonba-openapi)。实际版本及校验值锁定于 go.mod / go.sum。SDK 间接引入的 WebSocket 依赖固定到 [GO-2026-6278 修复版本](https://pkg.go.dev/vuln/GO-2026-6278)，不能只把它回退到当前稳定标签 v1.5.3。

## ECS IP 信息

ECS 同步补充 `private_ips`（VPC、经典网络及网卡内网 IPv4）、`public_ips`（固定公网 IPv4）、`eip_addresses`（实例 EIP）和 `ipv6_addresses`（网卡 IPv6）。字段来源与附加属性参数依据[阿里云 DescribeInstances](https://www.alibabacloud.com/help/en/ecs/developer-reference/api-ecs-2014-05-26-describeinstances)。不通过解析 RDS 域名猜测其固定 IP。

地址按类型校验、规范化、去重并稳定排序，每类最多 100 个；无地址使用空数组，使下一次确认同步能清除旧观测值。IP 显示于资产列表和详情；公网列合并固定公网与 EIP，详情分别展示。

迁移 00008 发布新的 ECS 模型版本，不修改旧模型和历史快照。旧云资产在再次同步并确认差异时，若原模型不支持网络字段，会在验证完整合并属性后升级到兼容模型；业务名称、生命周期和公共运维信息保留。自定义模型不兼容时拒绝提交，不能以丢弃属性的方式强制升级。

已有资产不会凭空补出 IP。请在“云同步与差异”对相应账号运行 ECS 同步，预览并确认 UPDATE 差异，再刷新资产中心。若有上一轮未确认的任务，先完成或取消后再启动。此处是云端 IP 观测值，不自动创建或释放 IPAM 地址分配记录。
