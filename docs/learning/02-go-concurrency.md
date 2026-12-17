# 02 · 并行执行与退出

入口 [execution.go](../../execution.go) 中的 `execute`。先用调试器跟一次调用，再合上源文件复述。

**路径**　获得会话令牌 → 启动读写协程 → 消费帧 → 等待 done

Docker 读操作可能一直阻塞。让一个 goroutine 读协议，HTTP 处理协程就可以同时等心跳、结果与取消。goroutine 类似轻量任务，不要求每个任务独占一个 OS 线程。

## 源码定位

```go
	frames := make(chan [2]string, 8)
	done := make(chan string, 1)
	q := Frame{1, w.Header().Get("X-Request-ID"), x.ID, b.ID, "execute", in.Code, float64(start.Unix())}
```

## 读代码时做三个判断

- **为何另起 goroutine？** 阻塞读与 SSE 心跳要并行。同一协程卡在 Scan 时不能推进 select。留意误区「为每条输出建一个线程」。
- **如何防止生产者卡在发送？** 发送同时监听取消。缓冲区满后没有消费者也能退出。留意误区「无限扩大缓冲区」。
- **谁关闭输出通道？** 唯一生产者结束时关闭。消费者提前关闭会与发送竞争。留意误区「取消时消费者随手 close」。

## 取舍与练习

单线程轮询需要自己管理读超时；独立读者配合 select 更直接。

**手写**　重写 `execute` 的核心分支，写出输入、输出和失败时仍需释放的资源，再与源码逐项比对。

**独立练习**　用阻塞的测试读端模拟断连，检查多次取消后 goroutine 数能否回落。

**面试追问**　怎样发现 goroutine 泄漏？为什么等待最终状态？[对照回答](../interview/go-interview.md)
