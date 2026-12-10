# HBJT 数据库说明

## 存储位置

本项目当前的生产部署使用 SQLite。宿主机把 `/home/wyq/hbjtnewapi/runtime/data` 挂载为容器的 `/data`。全新安装时应用会自动创建数据库，后续更换镜像时继续使用同一挂载目录。 [部署说明](deploy/README.md) · [数据库初始化代码](new-api/model/main.go)

| 路径 | 用途 |
|---|---|
| `runtime/data/one-api.db` | 生产主库，包含用户、渠道、配置、账务、使用日志和审计记录。容器内路径为 `/data/one-api.db`。 |
| `runtime/data/one-api.db-wal` | SQLite 的预写日志，可能包含已经提交、仍待合并到主文件的数据页。 |
| `runtime/data/one-api.db-shm` | SQLite 用于协调 WAL 模式读写的共享内存文件。 |
| `runtime/data/logs/` | 应用运行时的文本日志目录。 |
| `backups/<时间戳>/one-api.db` | 部署脚本生成的一致性快照。目录名使用 UTC 时间。 |

当前主库采用 WAL 模式。在线备份使用 SQLite Backup API，以便把 WAL 中已提交的写入纳入快照。运行中的主库和附属文件由 SQLite 统一管理。`SQL_DSN` 可以切换主数据库，`LOG_SQL_DSN` 可以单独配置日志库。当前部署的 `logs` 和 `audit_logs` 都位于生产 SQLite。 [SQLite 配置](new-api/common/database.go) · [日志库初始化](new-api/model/main.go) · [备份代码](deploy/deploy-hbjt.py)

## 生产库表结构

2026 年 12 月 10 日通过只读查询确认生产库共有 **39 张表**，其中包括 SQLite 自带的 `sqlite_sequence`。下列为用途说明，实际列定义可用 `.schema 表名` 查看。 [应用建表代码](new-api/model/main.go)

### 用户、认证和权限

| 表 | 用途 |
|---|---|
| `users` | 用户主档、密码哈希、邮箱、角色、分组、钱包额度、累计用量和邀请关系。 |
| `user_sessions` | 登录会话及其状态，包含刷新凭据哈希、过期时间、最后活动和撤销信息。 |
| `user_access_tokens` | 控制台个人访问令牌（PAT）的哈希、权限范围、有效期和最近使用信息。 |
| `auth_flows` | OAuth、Passkey 和二次验证等流程使用的短期一次性状态。 |
| `passkey_credentials` | 已登记的 Passkey 凭据 ID、公钥、签名计数和使用信息。 |
| `two_fas` | 用户双因素认证的 TOTP 密钥、启用状态、失败次数和锁定时间。 |
| `two_fa_backup_codes` | 二次验证恢复码的哈希和使用状态。 |
| `custom_oauth_providers` | 自定义 OAuth 提供方的端点、客户端配置和用户字段映射。 |
| `user_oauth_bindings` | 本站账号与自定义 OAuth 提供方的用户标识之间的绑定。 |
| `external_identity_claims` | 记录第三方身份的唯一归属，例如 Telegram 身份对应的本站用户。 |
| `login_encryption_keys` | 浏览器登录协议使用的服务端加密私钥。 |
| `authz_roles` | 授权角色的标识、名称、说明和启用状态。 |
| `casbin_rule` | Casbin 使用的授权策略。 |

### API 令牌、模型和渠道

| 表 | 用途 |
|---|---|
| `tokens` | 调用模型 API 的密钥元数据及凭据，包含归属用户、状态、额度、有效期、模型和 IP 限制。 |
| `channels` | 上游渠道的接口地址、凭据、模型映射、权重、优先级及请求覆盖配置。 |
| `abilities` | 分组、模型和渠道之间的可用路由关系，以及优先级和权重。 |
| `models` | 模型目录的名称、标签、说明、供应商及端点类型。 |
| `vendors` | 模型供应商目录和展示信息。 |
| `prefill_groups` | 配置界面可复用的模型、标签和端点预填组。 |

### 充值、订阅和额度

| 表 | 用途 |
|---|---|
| `top_ups` | 钱包充值订单、实际支付金额、交易号、支付方式和状态。 |
| `redemptions` | 额度兑换码、可兑换额度、有效期、使用状态和兑换人。 |
| `checkins` | 用户签到日期及获得的额度。 |
| `subscription_plans` | 订阅套餐、售价、有效期、额度和重置规则。 |
| `subscription_orders` | 订阅订单对应的用户、套餐、支付状态及交易号。 |
| `user_subscriptions` | 用户已获得的订阅、可用周期、总额度、已用额度和下次重置时间。 |
| `subscription_pre_consume_records` | 按请求记录的订阅额度预扣，支持幂等扣费和退回。 |

### 日志和统计

| 表 | 用途 |
|---|---|
| `logs` | 模型调用、充值、错误、退款等业务明细。用量日志可记录用户、模型、输入和输出 Token 数、额度、渠道、耗时和请求 ID。 |
| `audit_logs` | 登录、安全、令牌和管理操作的审计记录，包含操作者、来源和结果。 |
| `quota_data` | 供用量仪表盘读取的小时汇总，包含请求次数、额度、Token 和缓存用量。 |
| `perf_metrics` | 按模型、分组和时间段汇总的请求量、成功量、延迟、首 Token 时间和生成数据。 |

### 异步任务、站点和 SQLite 内部状态

| 表 | 用途 |
|---|---|
| `tasks` | 通用异步任务的所属用户、上游渠道、进度、结果和计费信息。 |
| `midjourneys` | Midjourney 的任务 ID、提示词、进度、媒体结果和额度。 |
| `task_plugins` | 异步任务插件的源码、版本、启用状态和激活版本。 |
| `system_tasks` | 渠道测试、模型同步、日志清理等系统任务的状态和结果。 |
| `system_task_locks` | 多实例后台任务持有者和锁有效期。 |
| `system_instances` | 应用节点名称、启动信息和心跳。 |
| `options` | 站点配置键值，包括 `ServerAddress`、`CustomCallbackAddress` 和 `TaskPublicAddress`。 |
| `setups` | 应用首次初始化的时间与版本。 |
| `sqlite_sequence` | SQLite 为使用 `AUTOINCREMENT` 的表维护的自增序号。 |

## 常用关系与数据行为

- 调用明细可以通过 `logs.user_id`、`logs.token_id`、`logs.channel_id` 分别关联 `users.id`、`tokens.id`、`channels.id`。`logs.username` 和 `logs.token_name` 保存写入日志时的名称，有助于排查名称后来变更的记录。关联字段用于查询，约束以实际 SQLite 表定义为准。 [业务日志代码](new-api/model/log.go)
- 控制台的模型使用明细对应 `logs.type = 2`（消费日志）。`quota_data` 按小时汇总并周期性写入，图表和明细之间可能有延迟。`quota` 表示应用计费额度，输入和输出 Token 数分别记录在 `prompt_tokens` 和 `completion_tokens`。 [日志代码](new-api/model/log.go) · [仪表盘统计代码](new-api/model/usedata.go)
- 删除模型 API 令牌会填入 `tokens.deleted_at`。这类软删除行会被正常查询过滤，代码没有为它们设定自动清理期限。永久删除用户时，应用会一并物理删除该用户的 API 令牌。 [令牌代码](new-api/model/token.go) · [用户删除代码](new-api/model/user.go) · [认证清理任务](new-api/service/auth_cleanup.go)

## 只读查询

在项目根目录运行 `sqlite3`。返回的时间为北京时间（UTC+8），`created_at` 原值为 Unix 秒时间戳。

```bash
cd /home/wyq/hbjtnewapi
sqlite3 -readonly -header -column runtime/data/one-api.db <<'SQL'
.timeout 5000
PRAGMA journal_mode;
.tables
.schema logs

SELECT id,
       datetime(created_at, 'unixepoch', '+8 hours') AS time_beijing,
       user_id, model_name, channel_id,
       prompt_tokens, completion_tokens, quota
FROM logs
WHERE type = 2
ORDER BY created_at DESC, id DESC
LIMIT 20;

SELECT count(*) AS soft_deleted_tokens
FROM tokens
WHERE deleted_at IS NOT NULL;
SQL
```

`tokens.key`、`channels.key`、OAuth 客户端密钥、登录私钥及支付配置均应按生产凭据管理。备份包含这些数据和用户信息，数据库、备份、WAL、SHM 与生产日志都应保存在 Git 跟踪范围之外。 [忽略规则](.gitignore)

## 在线备份与校验

备份可以在服务运行时执行。脚本默认从 `runtime/data` 读取数据库，在 `backups/` 下生成时间戳目录，并对快照运行 `PRAGMA quick_check`。执行账号需要能够读取生产 SQLite 文件并写入备份目录。 [备份代码](deploy/deploy-hbjt.py)

```bash
cd /home/wyq/hbjtnewapi
sudo python3 deploy/deploy-hbjt.py --backup-only
```

从脚本输出复制实际快照路径，然后对选中的快照执行完整性检查。正常结果为 `ok`。

```bash
read -r -p '请输入备份数据库的完整路径：' BACKUP_DB
sudo test -f "$BACKUP_DB" &&
  sudo sqlite3 -readonly "$BACKUP_DB" 'PRAGMA integrity_check;'
```

SQLite 快照覆盖数据库表中的配置和业务数据。容器环境变量、数据目录中的文本日志和反向代理配置需要各自的备份。

## 恢复与版本回退

1. 确认要恢复的快照和时间点。恢复会将数据库数据回到那个时间点，先保存当前状态，并核对该时间点之后的充值、扣费和配置变更。
2. 在独立目录恢复快照并执行 `PRAGMA integrity_check`。可用隔离实例检查登录、渠道、额度和近期日志，测试实例使用独立的数据目录和端口。
3. 正式恢复时安排维护窗口，停止所有写入该 SQLite 的实例，并将现有 `one-api.db` 连同当时存在的 `-wal`、`-shm` 一起归档。将验证通过的恢复库放到 `runtime/data/one-api.db` 后，确认它和数据目录的属主、权限适用于容器进程。启动服务后检查 `/gateway/api/status`、登录、额度及一条模型调用。
4. 镜像回退前核对旧版与当前库结构的兼容性。部署脚本失败时会尝试重启原容器，并保留备份。若新旧容器使用同一个挂载目录，重启旧镜像时仍会读取迁移后的数据库。若改过挂载，旧容器读到的是它原路径下的数据库。 [部署及回退代码](deploy/deploy-hbjt.py)

首次迁移、挂载检查和后续镜像发布见 [生产部署说明](deploy/README.md)。
