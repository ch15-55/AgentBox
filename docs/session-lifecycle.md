# 会话生命周期
Session 与 sandbox 共用一个随机 ID，固定 Python 运行时。内存状态优先；Bound 表示可执行，Running 表示独占。运行超时、输出超限、协议异常与执行中断连均删除，排队时取消保留会话。
```mermaid
stateDiagram-v2
 [*] --> Creating
 Creating --> Ready
 Creating --> Destroying
 Ready --> Bound
 Ready --> Destroying
 Bound --> Running
 Running --> Bound
 Running --> Broken
 Broken --> Destroying
 Bound --> Destroying
 Running --> Destroying
 Destroying --> Retry
 Retry --> Destroying
 Destroying --> Destroyed
 Destroyed --> [*]
```
池锁下由 move 校验边。GC 仅对无排队的 Bound 会话检查空闲。绝对寿命包括运行时间，以巡检周期为粒度。
