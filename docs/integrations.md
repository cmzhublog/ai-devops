# LDAP 与阿里云接入

当前实现只接阿里云 ECS / RDS；企业账号接入采用 LDAP。默认 Compose 不配置外部凭据，不开放外部网络访问，保留本地管理员。本文中的示例域名和引用不是可用凭据。真实环境的目录连通性、RAM 权限和云响应需要配置后验收。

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

在“项目管理”配置负责部门、环境和运维支持组，再在“云账号”绑定项目、地域与凭据引用。账号的地域和归属创建后固定；更新支持名称、凭据引用和停用，历史记录保留。一个账号记录表示一个地域范围。

给 worker 提供私有目录，其中每个 `<credential_reference>.json` 文件含 `access_key_id`、`access_key_secret`，可选 `security_token`。仅使用最小权限的只读 RAM 身份；当前调用 ECS DescribeInstances 和 RDS DescribeDBInstances，不调用资源创建、变更或销毁 API。推荐企业侧周期刷新 STS 文件；本系统每页重新读取，不内置长期密钥轮换服务。

```dotenv
CLOUD_CREDENTIALS_PATH=/absolute/private/cloud-secrets
```

私有宿主外围目录保持 0700；被挂载子目录应允许容器 UID 10001 遍历，文件需可读（如子目录 0755、文件 0444，外部私有父目录仍为 0700）。只读绑定给 worker，API、前端和网关不接触这些文件。

```bash
docker compose --env-file .env -f deploy/compose.yaml -f deploy/compose.aliyun.yaml up -d --build --wait
```

同时启用两项时，追加两个覆盖文件。后续更新、重启和停止也需使用同一覆盖文件组合。默认 `make deploy` 只启动不含外部配置的基础拓扑。

“云同步与差异”手动启动同步。流程为：

1. 同范围唯一任务入库，worker 每次处理一页（100 条），单轮最多 50 页 / 5000 条。
2. 云 API 在事务外调用，25 秒 HTTP 超时，90 秒租约，fencing token 防止旧 worker 覆盖新结果；每页最多尝试 5 次，暂时失败 30 秒后重试，失败任务可取消后重新启动。
3. 完整成功后生成 CREATE / UPDATE 提议；未完成的分页、权限失败和凭据缺失均不能增加缺失次数。
4. 人工逐批确认（最多 20 条），重新检查权限和资产版本；任一冲突则整批回滚。业务名称、生命周期、负责人和公共运维元数据保留，仅合并连接器映射的技术属性。手动登记资产不会按 IP 或名字自动合并，已删除资产也不会自动恢复。
5. 同账号、类型内以外部 ID 匹配；账号固定提供商和地域。连续三轮完整成功未发现只标记“待人工核验”，不自动退役或删除云资源。缺失质量在差异预览中展示。

默认不自动创建周期计划，避免配置后立即大批拉取。周期调度、更多地域的分片、大规模异步导入导出、逐字段冲突策略和云 API 扩展在当前接口之上继续演进。凭据文件不可读时任务明确显示 `credentials_unavailable`，不会返回原始 SDK 错误或泄露凭据。

## 依赖依据

LDAP 客户端使用 [go-ldap/ldap](https://github.com/go-ldap/ldap)，云调用使用[阿里云官方 OpenAPI SDK](https://github.com/aliyun/darabonba-openapi)。实际版本及校验值锁定于 go.mod / go.sum。SDK 间接引入的 WebSocket 依赖固定到 [GO-2026-6278 修复版本](https://pkg.go.dev/vuln/GO-2026-6278)，不能只把它回退到当前稳定标签 v1.5.3。
