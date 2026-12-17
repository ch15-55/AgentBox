# 单机控制面
HTTP → 用户配额 → 容量预约 → Docker Attach → 常驻解释器。MySQL 保存审计，Redis 仲裁速率。
## 模块与所有权

|模块|负责|权威状态|
|---|---|---|
|main.go、config.go|启动互斥、迁移、信号、资源策略|配置与进程生命周期|
|api.go、store.go|认证、权限、限流、历史|MySQL 用户与审计、Redis 速率|
|pool.go|分配、生命周期、会话、GC|进程内 all、tasks 与 FIFO|
|execution.go|请求期限、流式写出、终态|单次处理程序|
|runtime.go|容器、标签、输出解帧|Docker 实例和连接|
|runner/main.py|代码、变量与临时文件|容器内进程和 tmpfs|
|metrics.go、web|指标采集与展示|只读派生视图|

[并发边界](concurrency.md) · [状态图](session-lifecycle.md) · [IPC](ipc-protocol.md) · [ER 图](database.md) · [异常恢复](recovery.md) · [决策](decisions.md)

容器启动只由 runtime.go 持有 HostConfig。用户请求没有镜像、挂载或权限选项。Redis 不存解释器，数据库只保留可检索元数据。释放容器和写审计不能合并成一笔原子事务，重启时以实际可用性为准。
