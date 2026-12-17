# 05 · Docker 连接与资源归属

入口 [runtime.go](../../runtime.go) 中的 `start`。先用调试器跟一次调用，再合上源文件复述。

**路径**　生成标签 → Create → Attach → Start → 等 ready

容器 ID 像资源句柄。Create 只分配容器，Attach 连接输入输出，Start 才启动进程。先连后启可以接收启动阶段唯一的 ready。

## 源码定位

```go
	a, e := engine.ContainerAttach(ctx, b.cid, client.ContainerAttachOptions{Stream: true, Stdin: true, Stdout: true, Stderr: true})
	if e != nil {
		return e
```

## 读代码时做三个判断

- **为何先 Attach？** 避免错过启动事件。日志关闭时不能依赖历史输出回放。留意误区「启动后随时能读第一行」。
- **怎样区分 Docker 流和协议帧？** 先用 stdcopy 解复用再逐行解析。Docker 的 stdout 分块与应用消息长度无关。留意误区「一次 Read 就是一条 JSON」。
- **怎样识别本实例资源？** 核对专属标签与签名。实例密钥参与归属校验。留意误区「按名称前缀批量删除」。

## 取舍与练习

逐次 Exec 简化单轮调用，却需要另建常驻服务才能保留解释器状态。

**手写**　重写 `start` 的核心分支，写出输入、输出和失败时仍需释放的资源，再与源码逐项比对。

**独立练习**　绘制创建成功但 Start 失败的回收路径，给每个错误分支标出资源拥有者。

**面试追问**　为何保留稳定实例密钥？如何处理容器已不存在？[对照回答](../interview/docker-interview.md)
