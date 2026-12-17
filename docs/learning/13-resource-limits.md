# 13 · 容器资源边界

入口 [runtime.go](../../runtime.go) 中的 `host`。先用调试器跟一次调用，再合上源文件复述。

**路径**　读取限制 → 组装 HostConfig → 创建 → 检查警告

Go 构造固定配置，用户只提交代码。把 MiB 左移 20 位换成字节，毫核乘一百万得到 NanoCPUs。配置生效仍取决于 Engine 与内核，验收需检查真实容器。

## 源码定位

```go
	mem := cfg.MemoryMiB << 20
	p := cfg.Pids
	return &container.HostConfig{ReadonlyRootfs: true, NetworkMode: "none", CapDrop: []string{"ALL"}, SecurityOpt: []string{"no-new-privileges:true"}, LogConfig: container.LogConfig{Type: "none"}, Tmpfs: map[string]string{"/work": fmt.Sprintf("size=%dm,uid=65532,gid=65532,mode=0700,noexec,nosuid,nodev", cfg.WorkMiB)}, Resources: container.Resources{NanoCPUs: cfg.MilliCPU * 1000000, Memory: mem, MemorySwap: mem, PidsLimit: &p}}
```

## 读代码时做三个判断

- **半核表示固定一颗 CPU 吗？** 表示计算配额。限制可用时间与绑定核心不同。留意误区「设半核只能看见半颗 CPU」。
- **为何限定 tmpfs？** 允许受控写入并限制大小。只读根文件系统需要独立可写工作区。留意误区「tmpfs 不会占用内存」。
- **怎样限制子进程数量？** 设置 PidsLimit。内核限制任务数量，线程也会消耗额度。留意误区「只要限制 CPU 就不会创建大量进程」。

## 取舍与练习

虚拟机的独立内核可进一步隔离，代价是部署与启动成本；这里限受控开发环境。

**手写**　重写 `host` 的核心分支，写出输入、输出和失败时仍需释放的资源，再与源码逐项比对。

**独立练习**　在测试容器内读取资源控制文件，与配置逐项对照，记录不支持的项目。

**面试追问**　为什么沙箱不能挂 Docker Socket？Docker 隔离是否足够承载公网任意代码？[对照回答](../interview/docker-interview.md)
