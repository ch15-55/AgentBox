# 存储
[初始建表](../migrations/001.sql) 从本机 MySQL 导出，空库可用。通常由 initStore 执行 AutoMigrate，不要在现有库重复导入 SQL。UTC、连接池上限 20，审计不存源码或输出。
```mermaid
erDiagram
 users ||--o{ api_keys : owns
 users ||--o{ sessions : opens
 sessions ||--o{ executions : runs
 executions ||--o| usage_records : consumes
```
上图为逻辑关系。密钥哈希唯一，owner、created_at 复合索引支持按用户查最近执行。执行和用量共用主键，finish 在事务内条件更新 queued/running，只有首次更新写用量。MySQL 与 Docker 无跨系统原子性。审计失败写日志，重启标记未终结行，不能还原丢失的用量。
```sql
SELECT id,status,duration FROM executions WHERE owner='admin' ORDER BY created_at DESC LIMIT 20;
SELECT status,count(*) FROM sessions GROUP BY status;
```
Redis Lua 按服务器时间补充令牌，脚本原子更新并设过期。Key 桶与用户桶逐个扣减，后一个拒绝时不返还前一个。依赖故障拒绝请求。详情缓存 TTL 30 秒，仅作短期快照，不用于恢复或鉴权。

## 0.2 审计字段
executions 增加 started_at、ended_at、memory_bytes、cpu_ns、error_type、timed_out、cancelled。成功执行和可恢复 Python 异常后最多用一秒采集一次容器资源。cpu_ns 为容器累计 CPU 时间，memory_bytes 为该次快照的使用量，两者不可作每次任务的独占消耗，未采到为 NULL。排队超时无 started_at；运行超时、请求断连、主动取消和关闭通过状态与 error_type 区分。读取 GET executions/{id} 查询落库记录。现有开发库由 AutoMigrate 添加列。
