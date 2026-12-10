# HBJT 网关构建

将本目录和 `new-api/` 克隆放在同一个父目录。 `upstream.lock` 固定 New API 源码提交，`patches/` 保存对上游文件的修改，`overlay/` 保存 HBJT 新增的代码、测试及素材。

## 生成合并源码或镜像

```bash
./build.sh --prepare /tmp/hbjt-review
./build.sh new-api-hbjt:6e40d9a63
```

`--prepare` 的目标须为尚未创建的目录。镜像构建支持在镜像名后传递 Docker 构建选项。脚本从锁定的 Git 提交导出源码，在临时目录应用补丁并复制新增文件。镜像标签记录上游提交和 HBJT 构建内容的 SHA-256。生产数据通过部署阶段的容器挂载接入。

## 更新上游版本

1. 在父目录执行 `git -C new-api fetch upstream --tags`，把官方候选提交拉取到 `new-api/`。 `origin` 指向自己的 fork，`upstream` 指向官方仓库。
2. 在临时工作树中将现有补丁合入候选提交，处理冲突。把上游已有文件的改动写回 `patches/`，把 HBJT 独有的新文件维护在 `overlay/`。
3. 更新 `upstream.lock`，重新生成合并源码并运行前后端测试，再构建并验证带版本号的镜像。

通过部署检查后，可用同一父目录下的 `deploy/deploy-hbjt.py --image <镜像标签>` 交接镜像。生产数据路径和首次迁移命令见 [生产部署说明](../deploy/README.md)。
