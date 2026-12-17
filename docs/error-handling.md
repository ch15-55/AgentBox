# 错误与重试
400 输入无效，401 鉴权失败，403 权限不足，404 对象不可见，409 队列满，429 限流或 Redis 异常，503 配额、容量、Runner 或审计不可用。错误体含 code、message、request_id。
已接收的普通执行通过 HTTP 200 返回 status。syntax_error、runtime_error 可在原会话纠正；timeout、output_limit、cancelled、oom、protocol_error、container_stopped 等按状态查询会话再决定是否重新建立。执行中取消会丢失上下文。不可自动重放有副作用的任务。
