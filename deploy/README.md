# 本机自动部署

本机 LaunchAgent `com.local-file-transfer.autodeploy` 在用户登录后运行，每 60 秒检查
`git@github.com:MongieLee/local-file--transfer.git` 的 `main` 分支。

新提交通过前端构建、后端测试和构建后，切换当前版本并重启后端。健康检查失败会回退。
Nginx 继续使用端口 9527；后端端口 8999。更新时后端连接会短暂中断，浏览器可重新连接。

- 安装脚本：`~/.local-file-transfer/deploy/update-local.sh`（本目录脚本的副本）
- 独立源码：`~/.local-file-transfer/deploy/source`
- 构建版本：`~/.local-file-transfer/deploy/releases`
- 当前版本：`~/.local-file-transfer/deploy/current`
- 部署日志：`~/.local-file-transfer/deploy/deploy.log`、`deploy.error.log`
- 配置：`~/Library/LaunchAgents/com.local-file-transfer.autodeploy.plist`
- 上传数据仍位于 `/Volumes/External1T/dev/local-file-transfer/backend/uploads`

已保留安装时正在运行的本地版本，从下一次远程 main 提交变化时开始发布。
部署不会修改开发工作区，也不会提交或推送开发工作区里的文件。
电脑需要登录、联网，外置盘需要挂载；关机或睡眠期间不更新，恢复后继续检查。

手动检查更新：

```sh
bash ~/.local-file-transfer/deploy/update-local.sh
```

仅验证远程代码的完整构建（不切换版本）：

```sh
bash ~/.local-file-transfer/deploy/update-local.sh --build-only
```

修改部署脚本后更新安装副本：

```sh
cp deploy/update-local.sh ~/.local-file-transfer/deploy/update-local.sh
```
