# HBJT 网关首次部署

本文包含两条部署路径。全新部署从空 SQLite 数据库开始，旧服务迁移会保留现有容器和旧数据目录。两条路径都会先生成镜像，再按维护窗口完成容器启动或替换。

## 目录约定

```text
/home/wyq/hbjtnewapi/
├── new-api/                 # New API fork，构建时提供上游提交
├── hbjt/                    # HBJT 补丁、覆盖文件和构建脚本
├── deploy/                  # 生产部署和数据迁移脚本
├── runtime/data/            # 生产容器挂载到 /data 的目录
└── backups/                 # 部署脚本生成的 SQLite 快照
```

`runtime/data/one-api.db` 是生产主数据库。`logs/` 和 SQLite 的 `-wal`、`-shm` 文件也属于运行数据。`runtime/` 和 `backups/` 不应提交到 GitHub。

表结构、使用日志查询、在线备份及恢复流程见 [数据库说明](DATABASE.md)。

## 部署前检查

在目标服务器安装 Docker，并确保当前账号可以执行 Docker 命令。迁移需要 `sudo` 或等效的 Docker 管理权限。先确认旧服务的数据库目录和容器挂载关系。

```bash
sudo docker ps
sudo docker ps -aq | xargs -r sudo docker inspect --format \
  '{{range .Mounts}}{{printf "%s %s -> %s\\n" $.Name .Source .Destination}}{{end}}'
```

从 GitHub 克隆项目时，需要让 `new-api/` 位于项目根目录。项目使用子模块时执行下面的命令。

```bash
git clone --recurse-submodules \
  https://github.com/<账号>/hbjtnewapi.git \
  /home/wyq/hbjtnewapi
cd /home/wyq/hbjtnewapi
```

如果仓库没有把 `new-api` 配置为子模块，就把自己的 New API fork 克隆到 `/home/wyq/hbjtnewapi/new-api`。

```bash
git clone https://github.com/<账号>/new-api.git \
  /home/wyq/hbjtnewapi/new-api
```

检查构建锁定的上游提交在本地可用。

```bash
cd /home/wyq/hbjtnewapi
git -C new-api fetch --all --tags
git -C new-api cat-file -e "$(cat hbjt/upstream.lock)^{commit}"
```

## 构建 HBJT 镜像

`hbjt/build.sh` 会从 `upstream.lock` 指定的提交导出源码，应用 `patches/`，复制 `overlay/`，然后调用 Docker 构建镜像。构建阶段不会访问生产数据库。

```bash
cd /home/wyq/hbjtnewapi
IMAGE="new-api-hbjt:$(cut -c1-12 hbjt/upstream.lock)"
sudo ./hbjt/build.sh "$IMAGE"
sudo docker image inspect "$IMAGE" >/dev/null
```

## 全新部署

这一节适用于服务器上没有需要迁移的 New API 容器和数据库的情况。全新部署使用 SQLite，数据库会从空库开始创建。生产目录仍然使用 `runtime/data`，后续更新可以直接复用同一个容器和数据目录。

### 准备运行目录和会话密钥

下面的环境文件只保存服务运行所需的会话密钥。它不应提交到 GitHub。

```bash
cd /home/wyq/hbjtnewapi
sudo install -d -m 700 runtime runtime/data runtime/data/logs
if ! sudo test -f runtime/service.env; then
  SESSION_SECRET="$(openssl rand -hex 32)"
  printf 'SESSION_SECRET=%s\n' "$SESSION_SECRET" | sudo tee runtime/service.env >/dev/null
  unset SESSION_SECRET
  sudo chmod 600 runtime/service.env
fi
```

### 启动全新容器

下面的示例只把端口发布到本机，公网访问由反向代理转发。使用其他端口时，需要同步修改反向代理配置。

```bash
cd /home/wyq/hbjtnewapi
IMAGE="new-api-hbjt:$(cut -c1-12 hbjt/upstream.lock)"
sudo docker run -d \
  --name new-api-hbjt \
  --restart unless-stopped \
  --publish 127.0.0.1:3000:3000 \
  --volume /home/wyq/hbjtnewapi/runtime/data:/data \
  --env-file /home/wyq/hbjtnewapi/runtime/service.env \
  "$IMAGE" \
  --log-dir /data/logs
```

容器内的数据库路径是 `/data/one-api.db`，宿主机路径是 `/home/wyq/hbjtnewapi/runtime/data/one-api.db`。服务未配置 `SQL_DSN` 时会自动使用 SQLite。`REDIS_CONN_STRING` 未配置时不会启用 Redis。

### 完成首次初始化

先确认容器已经启动。

```bash
sudo docker ps --filter name=new-api-hbjt
sudo docker logs --tail 80 new-api-hbjt
curl --fail --silent http://127.0.0.1:3000/api/status
```

如果没有现有管理员，打开下面的地址完成初始化。

```text
https://<你的域名>/gateway/
```

首次初始化页面会创建根用户。创建完成后，再在系统设置中配置站点地址、注册策略、支付回调地址和其他运行参数。服务对外使用 `/gateway/` 时，系统地址应填写带 `/gateway` 的公开地址，例如 `https://ai.hbkjfz.com/gateway`。

### 配置公网入口

DNS 和 HTTPS 证书指向入口代理，入口代理把 `/gateway/` 的请求转发到 `127.0.0.1:3000`。代理需要支持普通 HTTP 请求、长连接和 WebSocket。应用同时接受根路径和 `/gateway/` 路径，前端会根据浏览器当前路径自动使用对应的 API 前缀。

完成代理配置后，检查公开状态接口。

```bash
curl --fail --silent https://<你的域名>/gateway/api/status
```

然后使用新建的管理员登录控制台，创建渠道和 API 令牌，再完成一次低额度模型请求。

### 全新部署后的更新

全新容器使用 `runtime/data` 后，后续更新不需要 `--move-from`。部署脚本会根据 `/data` 挂载自动找到当前容器，并在切换前备份 SQLite 数据库。

```bash
cd /home/wyq/hbjtnewapi
IMAGE="new-api-hbjt:<新版本标签>"
sudo ./hbjt/build.sh "$IMAGE"
sudo python3 deploy/deploy-hbjt.py --image "$IMAGE"
```

如果首次部署使用的容器名称不是 `new-api-hbjt`，更新脚本仍会按数据挂载目录识别容器。请保留 `runtime/service.env`，这样更新时会沿用同一个 `SESSION_SECRET`。

## 生成迁移前备份

备份命令不连接 Docker，也不会停止服务。它使用 SQLite Backup API 生成一致性快照，并执行 `PRAGMA quick_check`。

```bash
cd /home/wyq/hbjtnewapi
sudo python3 deploy/deploy-hbjt.py \
  --backup-only \
  --data-dir /home/wyq/new-api/data
```

快照会保存到 `backups/`。确认目录中生成 `one-api.db` 后再安排维护窗口。

## 只读预检

下面的预检会检查容器、挂载、数据库路径和镜像参数，不会停止容器，也不会创建新的数据目录。

```bash
cd /home/wyq/hbjtnewapi
IMAGE="new-api-hbjt:$(cut -c1-12 hbjt/upstream.lock)"
sudo python3 deploy/deploy-hbjt.py \
  --move-from /home/wyq/new-api/data \
  --image "$IMAGE" \
  --check
```

预检必须显示 `Preflight passed. No changes made.`。如果当前容器的数据库目录不是 `/home/wyq/new-api/data`，请把 `--move-from` 改成实际的宿主机目录。

## 正式迁移和切换

在维护窗口执行。脚本会先停止旧容器，重新生成最新 SQLite 快照，复制旧数据目录到 `runtime/data`，把新目录挂载到容器 `/data`，再沿用旧容器的名称、端口、网络和环境变量启动新镜像。

```bash
cd /home/wyq/hbjtnewapi
IMAGE="new-api-hbjt:$(cut -c1-12 hbjt/upstream.lock)"
sudo python3 deploy/deploy-hbjt.py \
  --move-from /home/wyq/new-api/data \
  --image "$IMAGE"
```

脚本会等待容器内部的 `/api/status` 返回成功，并检查 HBJT 首页。成功时会输出 `Deployment verified` 和备份目录。旧容器会改名保留，旧数据目录也会保留，便于故障分析。

## 切换后验证

先查看当前容器和挂载。

```bash
sudo docker ps --filter name=new-api
sudo docker inspect new-api --format \
  '{{range .Mounts}}{{printf "%s -> %s\\n" .Source .Destination}}{{end}}'
```

确认输出包含下面的挂载关系。

```text
/home/wyq/hbjtnewapi/runtime/data -> /data
```

再检查本机状态接口和公网入口。端口号以服务器实际发布的端口为准。

```bash
curl --fail --silent http://127.0.0.1:<发布端口>/gateway/api/status
curl --fail --silent https://ai.hbkjfz.com/gateway/api/status
```

最后用已有账号登录控制台，并完成一次低额度模型请求，确认用户、渠道、令牌、额度和使用日志仍然可读写。

## 后续更新

后续更新已经使用 `runtime/data`，不再执行 `--move-from`。构建新镜像后，使用下面的命令替换当前容器。

```bash
cd /home/wyq/hbjtnewapi
IMAGE="new-api-hbjt:<新版本标签>"
sudo ./hbjt/build.sh "$IMAGE"
sudo python3 deploy/deploy-hbjt.py --image "$IMAGE"
```

每次部署都会在 `backups/` 生成新的 SQLite 快照。确认新版稳定后再按保留策略清理旧快照。

## 失败处理

部署脚本在新容器启动失败时会删除候选容器，恢复旧容器名称并重新启动旧容器，同时保留备份和诊断日志。看到失败信息后，先检查对应备份目录中的 `failed-container-state.json` 和 `failed-container.log`。

如果新版已经接收过生产写入，不要直接启动旧容器覆盖当前服务。先保留 `runtime/data` 和最新备份，确认需要保留哪些写入后再制定回退方案。

## GitHub 提交边界

可以提交 `hbjt/`、`deploy/`、根目录说明文档和构建配置。下面这些内容应加入根目录 `.gitignore`。

```gitignore
runtime/
backups/
deploy/.deployment.lock
runtime/service.env
*.db
*.db-wal
*.db-shm
*.sqlite
*.sqlite3
.env
.env.*
```

生产数据库、使用日志、备份快照、会话密钥、API 密钥、数据库密码和私钥都不应上传到公开 GitHub。旧目录 `/home/wyq/new-api` 和 `/home/wyq/new-api-hbjt` 也不属于新项目的提交内容。
