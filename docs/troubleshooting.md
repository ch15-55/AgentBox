# 排查
- 页面无法加载时检查 docker compose ps、API 日志与 18080 端口冲突。
- Docker 连接失败时打开 Linux Engine，执行 docker version，确认 Server 和镜像 agentbox-runner:local。
- 首次启动 MySQL 需初始化，等待健康检查。已有卷需使用原始 .env。不要通过删除卷重置密钥。
- 无法创建时查看 /readyz、池计数、镜像警告、用户配额和 Redis。Retry 持续增加时先修复 Engine。
- SSE 延迟时关闭代理缓冲，确认客户端逐行读取。
