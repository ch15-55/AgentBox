# docker · 源码面试

## Docker 连接与资源归属

[复习本章](../learning/05-docker-sdk.md)

### Q21　为何先 Attach？

避免错过启动事件。日志关闭时不能依赖历史输出回放。

- 源码依据　[runtime.go](../../runtime.go) · `start`。
- 追问　怎样区分 Docker 流和协议帧？
- 常见误答　「启动后随时能读第一行」。

### Q22　怎样区分 Docker 流和协议帧？

先用 stdcopy 解复用再逐行解析。Docker 的 stdout 分块与应用消息长度无关。

- 源码依据　[runtime.go](../../runtime.go) · `start`。
- 追问　怎样识别本实例资源？
- 常见误答　「一次 Read 就是一条 JSON」。

### Q23　怎样识别本实例资源？

核对专属标签与签名。实例密钥参与归属校验。

- 源码依据　[runtime.go](../../runtime.go) · `owned`。
- 追问　为何保留稳定实例密钥？
- 常见误答　「按名称前缀批量删除」。

### Q24　为何保留稳定实例密钥？

重启后还要验证旧标签。随机更换密钥会失去识别能力。

- 源码依据　[runtime.go](../../runtime.go) · `labels`。
- 追问　如何处理容器已不存在？
- 常见误答　「每次启动重置更便于回收」。

### Q25　如何处理容器已不存在？

删除路径将未找到视为已释放。目标终态已经满足。

- 源码依据　[runtime.go](../../runtime.go) · `remove`。
- 追问　为何先 Attach？
- 常见误答　「所有 Docker 错误都应忽略」。

## 容器资源边界

[复习本章](../learning/13-resource-limits.md)

### Q61　半核表示固定一颗 CPU 吗？

表示计算配额。限制可用时间与绑定核心不同。

- 源码依据　[runtime.go](../../runtime.go) · `host`。
- 追问　为何限定 tmpfs？
- 常见误答　「设半核只能看见半颗 CPU」。

### Q62　为何限定 tmpfs？

允许受控写入并限制大小。只读根文件系统需要独立可写工作区。

- 源码依据　[runtime.go](../../runtime.go) · `host`。
- 追问　怎样限制子进程数量？
- 常见误答　「tmpfs 不会占用内存」。

### Q63　怎样限制子进程数量？

设置 PidsLimit。内核限制任务数量，线程也会消耗额度。

- 源码依据　[runtime.go](../../runtime.go) · `host`。
- 追问　为什么沙箱不能挂 Docker Socket？
- 常见误答　「只要限制 CPU 就不会创建大量进程」。

### Q64　为什么沙箱不能挂 Docker Socket？

引擎拥有宿主机高权限。访问引擎可能越过容器自身限制。

- 源码依据　[runtime.go](../../runtime.go) · `host`。
- 追问　Docker 隔离是否足够承载公网任意代码？
- 常见误答　「非 root 时挂载就安全」。

### Q65　Docker 隔离是否足够承载公网任意代码？

当前定位为受控环境。容器共享宿主内核且解释器可触及协议资源。

- 源码依据　[runtime.go](../../runtime.go) · `host`。
- 追问　半核表示固定一颗 CPU 吗？
- 常见误答　「关闭网络等于完全安全」。
