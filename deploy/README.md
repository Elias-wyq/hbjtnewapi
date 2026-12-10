# HBJT 生产目录迁移

部署脚本默认使用 `/home/wyq/hbjtnewapi/runtime/data` 作为容器 `/data` 的宿主机挂载目录。脚本将 SQLite 快照放入同项目的 `backups/`。构建脚本位于 `hbjt/`。

## 首次迁移

在有 Docker 管理权限的宿主机终端，从 `/home/wyq/hbjtnewapi` 执行预检。

```bash
sudo python3 deploy/deploy-hbjt.py --move-from /home/wyq/new-api/data --check
```

在维护窗口执行迁移。这一步沿用当前生产镜像，会短暂停止生产容器。在停写后，脚本使用 SQLite Backup API 获取并校验最新快照，复制运行目录，包括应用日志，再把新目录挂载到原来的 `/data`。脚本复用原容器名、端口和网络，保留旧容器与旧目录以便回退。

```bash
sudo python3 deploy/deploy-hbjt.py --move-from /home/wyq/new-api/data
```

切换后检查公网入口 `https://ai.hbkjfz.com/gateway/` 和已有的登录、模型 API 请求。若候选容器已接收业务写入后才进入回退，应保留新目录并核对这段时间的写入。

## 后续更换镜像

后续部署使用新路径作为默认挂载源。

```bash
sudo python3 deploy/deploy-hbjt.py --image new-api-hbjt:6e40d9a63
```

如果生产原先由 Docker Compose 管理，后续 Compose 重建时应带上部署生成的 `deploy/docker-compose.hbjt-image.json`。它记录生产镜像和新挂载路径。
