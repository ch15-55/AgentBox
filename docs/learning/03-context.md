# 03 · 取消与容器终止

入口 [runtime.go](../../runtime.go) 中的 `run`。先用调试器跟一次调用，再合上源文件复述。

**路径**　请求取消 → run.Done → 关闭 Attach → 退出读循环 → 销毁容器

Context 类似跨调用传递的截止时间和取消标志。关闭连接能让阻塞读返回，但 Python 仍可能运行，必须继续追到 pool.go 的 destroy。

## 源码定位

```go
	stop := context.AfterFunc(ctx, b.link.Close)
	defer stop()
	if json.NewEncoder(b.link.Conn).Encode(q) != nil {
```

## 读代码时做三个判断

- **取消 Context 会停掉 Python 吗？** 需要额外销毁容器。Context 只通知参与者。留意误区「取消自动终止任意进程」。
- **为何注册 AfterFunc？** 取消时打断阻塞的连接读写。普通 I/O 不会主动轮询 Done。留意误区「select 可以打断别的栈中的 Scan」。
- **为何正常返回要注销回调？** 防止后续取消影响可复用连接。同一个会话下一轮还要使用 Attach。留意误区「所有请求结束都应关闭连接」。

## 取舍与练习

只用计时器无法自然传递客户端断连；上下文可组合多个上游信号。

**手写**　重写 `run` 的核心分支，写出输入、输出和失败时仍需释放的资源，再与源码逐项比对。

**独立练习**　分别取消等待者和执行者，核对会话能否继续工作。

**面试追问**　为何清理使用独立超时？排队超时需要销毁容器吗？[对照回答](../interview/failure-scenarios.md)
