# 部署
按 [快速启动](quick-start.md) 构建，Web 静态文件由同一 API 容器提供。基础模式启动 api、mysql、redis。追加监控使用 docker compose --profile monitor up -d。Grafana 使用 admin 和 .env 的 GRAFANA_PASSWORD。数据库持久化到项目卷，停止用 docker compose --profile monitor down，保留卷。

控制器通过 Unix socket 调用宿主机 Docker，权限等同主机管理员，限定可信开发机。Compose 只发布到回环。数据库 13316、Redis 16389 供本地开发和测试，Redis 无密码，不适合多人共用主机。严禁挂载 socket 给 Runner。不要在同一库启动两个控制面。启动后持有 MySQL GET_LOCK，租约连接失效时关闭服务。

原生开发需 Go 1.25.5+、Node 24，先启动 mysql redis 并构建 Runner 和 web/dist，Windows 运行 scripts/dev.ps1。与 Compose API 二选一。更换镜像需重建镜像并重启 API。重启中断已有解释器。CI 仅构建与测试，不发布。
