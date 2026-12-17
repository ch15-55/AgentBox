# 并发
pool 锁保护所有权、计数、任务与状态。不在锁内执行 SQL、HTTP 或 Docker I/O。enqueue 在写审计前登记 FIFO，只有队首 turn 关闭才进入 gate，取消中间请求不会释放队首。任务退出移除自身并唤醒下一项。gate 不关闭。

根 Context 控制补货与会话；HTTP 取消或会话取消都会取消任务，执行时额外限时。context.AfterFunc 关闭 Attach，随后独立超时 Context 强制删除容器。输出生产者关闭 8 格 frames，处理程序等待带缓冲 done，写 SSE 限时 3 秒、心跳 2 秒。shutdown 等待 HTTP、池维护和异步销毁。
