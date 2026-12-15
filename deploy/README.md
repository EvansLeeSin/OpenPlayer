# 在 NAS 上部署 OpenPlayer 服务端

服务端负责扫描 OpenList 片库、缓存海报、同步播放进度。手机和平板上的 App 连接它。

镜像由 GitHub Actions 构建，发布在 `ghcr.io/evansleesin/openplayer`，同时支持 arm64 和 amd64。

## 准备
- NAS 能运行 Docker（支持 `docker compose`，群晖 Container Manager、飞牛、绿联等的"项目 / Compose"功能都可以）。
- NAS 能访问 `ghcr.io`。国内网络拉取慢或失败时，可以在 Docker 设置里配置代理。

## 步骤
1. 在 NAS 上建一个目录，例如 `/volume1/docker/openplayer`，把本目录的 `docker-compose.yml` 放进去。
2. 编辑 `docker-compose.yml`：把 `OPENLIST_URL`、`OPENLIST_PUBLIC_URL` 改成你的 OpenList 地址，填上 OpenList 账号和密码。
3. 在该目录下建 `data` 文件夹，把 `config.example.yaml` 复制成 `data/config.yaml`，在 `libraries` 里写上你的片库和 OpenList 目录。
4. 在该目录执行 `docker compose up -d`（或在 NAS 的 Compose 界面里创建项目）。第一次启动会自动扫描片库，之后每天 04:00 扫描一次。
5. 查看日志 `docker logs openplayer`。App 和检查页面都用上面配置的 OpenList 账号密码登录，不需要另外的令牌。

## 检查是否正常
- 浏览器打开 `http://<NAS 地址>:8095/api/health`，看到 `"status":"ok"` 和 `"openlist":{"ok":true}` 就说明服务端已经连上 OpenList。
- `docker exec openplayer openplayer ls /` 会列出 OpenList 根目录。

## 查看扫描结果
浏览器打开 `http://<NAS 地址>:8095/debug`，用 OpenList 账号登录后能看到每个片库的海报墙（App 完成前的检查页面）。连续输错 5 次会锁定 10 分钟。
手动重新扫描：`docker exec openplayer openplayer scan`，或者调用 `POST /api/scan`。

没有图片的视频会用 ffmpeg 从视频 10% 的位置抽一帧当海报。第一次扫描后要处理几百个视频，可能需要十几分钟，这期间海报会陆续出现。

## 数据
`./data` 目录里是数据库（含登录记录）、海报缓存和 `config.yaml`，升级或重建容器时保留它即可。`api_token` 是给脚本用的备用令牌，平时用不到。

## 升级
把 `docker-compose.yml` 里的镜像版本号改成新版本，执行 `docker compose pull && docker compose up -d`。修改 `data/config.yaml` 后重启容器生效。

## 不用 Docker
从 Release `server-vX.Y.Z` 下载 `openplayer-linux-arm64`，设置同样的环境变量后运行 `./openplayer -data ./data serve`。抽帧生成海报需要系统里有 `ffmpeg`。
