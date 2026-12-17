# AgentBox · 三种岗位写法

以下表述描述项目实现，不推断个人分工。方括号提供证据或复核入口，验收结论以 [验收清单](../acceptance.md) 为准。

## Go 后端实习

**AgentBox 有状态执行服务** · Go、net/http、MySQL、Redis

向客户端提供可取消的代码执行 API，同一会话串行执行，不同会话可并行工作。

- 以受锁保护的任务登记表和单令牌通道控制并发，区分排队取消与运行中止。[pool.go](../../pool.go) · [执行路径](../../execution.go)
- 使用 Redis Lua 实现用户与密钥两层令牌桶，依赖失败时拒绝放行。[store.go](../../store.go) · 复核时分别耗尽两个桶。
- 用条件更新和同主键用量记录控制重复写入。[finish](../../store.go) · 重复提交同一终态，查询用量行数。
- 性能证据采用下方 A1 的客户端创建时间。

## AI Infra 实习

**AgentBox 代码执行沙箱** · Go、Python、Docker Attach、SSE

为 Agent 的多轮计算保留变量、函数和临时文件，同时向客户端逐步发送输出。

- 复用常驻解释器命名空间，拆分最后一条表达式返回结果。[Runner](../../runner/main.py) · [跨轮测试](../../tests/runner_test.py)
- 将普通用户输出封装为事件，校验协议版本及任务标识，在 Go 层限制输出。[协议](../../runtime.go) · [原始输出检查](../../tests/runner_test.py)
- 通过有界通道、心跳和写入截止时间传输 SSE。[执行器](../../execution.go) · [浏览器验证](../../tests/browser.py)
- 性能证据采用下方 A1 的执行请求时间。

## 云原生与基础架构实习

**AgentBox 单机容器调度平台** · Go、Docker SDK、Prometheus

通过空闲容器预热和单向认领管理 Python 运行环境，控制资源使用与跨会话残留风险。

- 在启动前预约容量，保留未完成销毁的名额。[预热池](../../pool.go) · [压测驱动](../../benchmarks/scripts/load.go)
- 配置非 root、只读根、限额 tmpfs 和禁用外网。[运行时](../../runtime.go) · 在项目容器内核对 UID、挂载点与网络接口。
- 以签名标签限制重启对账范围，标记丢失会话。[启动过程](../../main.go) · [归属检查](../../runtime.go)
- 性能证据采用下方 A1 的 Runner 就绪时间。

## 可引用的早期小样本

[本机 A1 原始环境](../../benchmarks/raw/20261217T070507Z/machine.json) · [实验报告](../../benchmarks/reports/local.md)。Windows 11、i7-14700HX、Docker 29.9.2，关闭预热，单并发三轮均成功。该批次创建请求平均 232.55 ms，执行请求平均 20.45 ms，Runner 就绪计时器三次平均 219.45 ms。三个观测口径有重叠，不能相加。同机同镜像的 [B1 热池环境](../../benchmarks/raw/20261217T070553Z/machine.json) 下，三次均命中，创建平均 13.16 ms，两个闲置容器在快照中分别占用 10.9 和 10.66 MiB。仅作为复现示例，不能推导稳定 P99 或预热提升比例。


[测试入口](../../core_test.go) 中，TestQueueAndDelete 对应任务队列，TestProtocol 与 TestSSE 对应协议和流式接口，TestClaim 和 TestLimits 对应认领和资源配置。资源配置断言不能替代容器实测。

## 0.2 可核查更新
优先使用 [新版实测](../../benchmarks/reports/review.md)。同机单并发 ABBAAB 交替，冷暖各 300 次，创建 P50 为 218.37 / 6.66 ms。持续建销 60.62 分钟完成 2,400 轮。混合负载初测曾有 3 次删除限流，调整组间节奏后复测 135 轮通过。不要把观测值扩展成生产容量承诺。Windows 原生 Race 三包 10 轮通过，[Go 全仓语句覆盖率](../evidence/windows-coverage.txt) 84.97%。
