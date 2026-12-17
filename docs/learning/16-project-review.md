# 16 · 从启动到故障恢复

入口 [main.go](../../main.go) 中的 `main`。先用调试器跟一次调用，再合上源文件复述。

**路径**　校验配置 → 初始化依赖 → 核对镜像与遗留资源 → 修正审计 → 接收请求

像检查 RAII 的构造和析构一样沿 main 追踪资源获取与 defer。崩溃可能跳过清理，因此还要在下一次启动执行对账。

## 源码定位

```go
	must(reconcile(boot))
	must(db.Model(&Session{}).Where("status <> ?", "Destroyed").Update("status", "Lost").Error)
	must(db.Model(&Execution{}).Where("status IN ?", []string{"queued", "running"}).Update("status", "interrupted").Error)
```

## 读代码时做三个判断

- **服务突然崩溃怎么办？** 启动时对账资源并修正中断记录。进程退出不保证 Docker 容器同步消失。留意误区「defer 一定执行」。
- **为什么重启后会话标记丢失？** 持久化的是元数据。数据库没有 Python 堆与文件上下文。留意误区「恢复同 ID 就恢复全部变量」。
- **如何防止误清理其他项目？** 限制为本实例归属可验证的容器。不能根据镜像名推断所有者。留意误区「清理所有 Python 容器」。

## 取舍与练习

保存完整进程快照会引入兼容性与安全成本；当前按会话丢失处理。

**手写**　重写 `main` 的核心分支，写出输入、输出和失败时仍需释放的资源，再与源码逐项比对。

**独立练习**　为三种崩溃时点列出容器状态、数据库状态和下次启动动作，检查能否安全重复。

**面试追问**　为何当前要求单控制面？如何扩展到多机？[对照回答](../interview/mock-interview.md)
