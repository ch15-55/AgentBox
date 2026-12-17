# 诊断
启动 monitor 后，Prometheus http://127.0.0.1:19090 ，Grafana http://127.0.0.1:13000/d/agentbox 。python tests/monitor.py 验证目标和数据源。每 5 秒采集，瞬时状态可能错过。
```promql
rate(agentbox_http_total{status=~"5.."}[5m])
histogram_quantile(0.95,sum by(le,op)(rate(agentbox_seconds_bucket[5m])))
agentbox_pool{state="Ready"}
rate(agentbox_events_total{event="completed"}[5m])
```
管理员携带 Bearer 访问 /debug/pprof/goroutine 和 /debug/pprof/profile?seconds=10。按 execution_id 关联结构化日志与数据库。采样前后对比 go_goroutines 和 process_resident_memory_bytes，Windows 原生缺少部分进程指标。

## 复核采样
Grafana 现有 12 个面板，tests/monitor.py 从 Grafana 读取查询并逐一提交给本地 Prometheus，同时验证 api 目标 up 和数据源健康。零事件可能返回空结果，查询成功不代表所有序列都有值。采样指标 agentbox_sandbox_sample 每 10 秒聚合可见容器内存、CPU 累计纳秒和成功采样数量。已销毁容器会退出集合，CPU 和会下降，不能用作单调计数器。agentbox_pool 新增 Active、Queued、Retry，回收失败在 agentbox_events_total 的 destroy_failed 序列。

在独享开发实例上，PowerShell 设置 $env:AB_PROFILE="1" 后 docker compose --profile monitor up -d，运行 python scripts/profiles.py。脚本会确认无活跃会话，在 12 秒 CPU 窗口内执行 12 次建销和 48 次有状态执行。其余四种快照在负载后采集，go tool pprof -top 输出聚合结果至 benchmarks/reports/profiles.md。原始分析文件保留在 .tools/profiles，不外发。设置 $env:AB_PROFILE="0" 后重新执行 Compose up 关闭锁和阻塞采样。pprof 路由始终要求管理员权限。

[已测结果](../benchmarks/reports/profiles.md) 的 180 ms CPU 样本中 100 ms 位于 syscall，30 ms 在 futex。锁累计延迟约 23 ms，阻塞主要是 select 等待，包含后台协程累计时间。堆中包含 profiler 自身的缓冲。该低并发样本不足以确认锁竞争是瓶颈，也不能把等待累计值当成单次用户延迟。优先结合吞吐、等待队列和故障率再做优化。
