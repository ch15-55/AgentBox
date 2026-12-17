# 故障恢复
启动校验镜像与数据库互斥锁。只删除 application、instance_id、sandbox_id、created_at、environment 及 HMAC 匹配的容器，并再次 Inspect。所有未销毁会话标记 Lost，未完成执行标记 interrupted。随后重建预热池。保留 INSTANCE_SECRET，切勿复制到另一个运行中的实例。
每次巡检检查已知空闲容器，清理失效资源并重试删除。未登记的遗留容器每分钟扫描一次，并在启动时复查。仅清理签名匹配并且当前池中没有登记的容器。优雅停止有时间上限；中断后检查 docker compose logs api、/readyz 和签名归属，禁止全局清理。
