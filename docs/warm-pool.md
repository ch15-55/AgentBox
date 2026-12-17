# 预热策略
预热命中后向容量为 1 的 refill 通道发送通知。maintain 合并重复通知，结合周期巡检补至 minidle，不主动扩张至 maxidle。reserve 在锁内登记 Creating，计入总数后再向 Docker 发请求。claim 设置唯一 owner，锁外重新检查健康，失败则销毁。冷启动和预热共用总容量及创建并发。队列耗尽时每 40ms 重试，达到 acquiretimeout 后失败。

已绑定实例绝不回池。Destroying 和 Retry 继续占位。命中率按成功获取的 Hits / (Hits + Misses) 计算，不含容量拒绝。对照实验见 [数据](../benchmarks/reports/local.md)。
