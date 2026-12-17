# AgentBox

用 Go 管理一组常驻的 Python 解释器，给 AI Agent 提供多轮代码执行接口。每个会话独占一个 Docker 容器。第一次请求执行 `x = 100`，第二次请求执行 `print(x + 50)`，客户端就能通过 SSE 收到 `150`。换个会话，变量和文件互不共享。

[English](README_EN.md) · [本地启动](docs/quick-start.md) · [HTTP API](docs/api.md) · [压测报告](benchmarks/reports/review.md) · [原始记录](benchmarks/raw)

## 预热能省多少时间？

按需创建容器时，第一次请求要等 Python 启动。AgentBox 提前启动容器，等解释器握手成功后才允许分配。**本机单并发测试中，创建会话的中位耗时从 218.37 ms 降到 6.66 ms。**

| 测量区间 | 按需创建 | 从预热池分配 | 耗时降幅 |
| --- | ---: | ---: | ---: |
| 创建会话 P50 | 218.37 ms | **6.66 ms** | 96.95% |
| 创建会话 P99 | 251.97 ms | **9.81 ms** | 96.11% |
| 从创建到首段代码完成 P50 | 228.27 ms | **20.32 ms** | 91.10% |

两种配置各跑 300 次，按 ABBAAB 分组，每组 100 次。600 次全部成功，预热组全部命中空闲容器。另一次[单并发长稳测试](benchmarks/reports/stability.md)持续 60.62 分钟，**2,400 轮创建、执行、删除全部成功**，12 组结束时均无待回收容器。

预热省掉的是请求路径上的启动等待。单看首次代码执行，P50 从 9.30 ms 变为 13.37 ms。两个空闲容器合计占用约 20.32–20.72 MiB 内存。

<details>
<summary>测试环境、限流失败和复测条件</summary>

v0.2.0，Windows 11，i7-14700HX，Docker Desktop 29.9.2，Go 1.25.5。以上延迟来自本地单用户实验。多用户争用、镜像大小和空闲池命中率都会影响结果。

三并发共用一个账号时，初测 90 轮有 3 次删除请求收到 HTTP 429。保持服务端限流配置不变，在独立批次间增加 3 秒间隔，客户端对清理操作做有限重试，复测 135 轮全部通过。持续超额请求仍会被限流。

[初测记录](benchmarks/raw/20261217T083932981989Z) · [复测记录](benchmarks/raw/20261217T084056695116Z) · [压测驱动](benchmarks/scripts/load.go) · [测量方法](docs/performance.md)

</details>

## 两个请求同时到达时

| 场景 | 处理方式 | 源码 |
| --- | --- | --- |
| 多个用户争抢最后一个空闲容器 | 创建前先预留容量。容器就绪后只能被一个会话认领，用过的容器直接销毁。 | [预留](pool.go#L91) · [认领](pool.go#L155) · [并发测试](core_test.go#L20) |
| 同一会话同时提交两段代码 | 先登记 FIFO 顺序，再写审计记录，避免数据库响应快的请求插队。每次只允许一个任务操作解释器。 | [入队](pool.go#L276) · [执行](execution.go#L120) |
| 客户端取消请求 | 排队时只移除该任务。执行中取消、超时或断连时销毁容器，避免下次请求读到改了一半的状态。 | [执行控制](execution.go) · [会话状态图](docs/session-lifecycle.md) |
| 重复上报执行结果 | 在同一笔 MySQL 事务中更新执行状态并写入用量记录。只有从排队或运行状态成功转出的任务才记账。 | [GORM 事务](store.go#L140) |

[Redis Lua 令牌桶](store.go#L88)分别限制用户和 API Key 的请求速率。服务重启时会核对容器归属，清理遗留资源。已丢失的解释器状态无法恢复。

## 本地跑一次

需要 Docker 的 Linux 容器模式、Compose v2 和 Python 3.11+。示例直接调用执行接口，无需模型密钥。

```sh
python scripts/setup.py
docker build -t agentbox-runner:local runner
docker compose up -d --build
curl -fsS http://127.0.0.1:18080/readyz
python examples/demo.py
```

首次启动请等待依赖就绪。打开[本机控制台](http://127.0.0.1:18080)，使用本地 `.env` 中的 `ADMIN_KEY` 登录。在实验室中运行两段代码，再切换到新会话试一次。

![AgentBox 实验室中的 Python 代码和流式输出](docs/screenshots/playground.png)

[Python 客户端](examples/client.py) · [Go 客户端](examples/client.go) · [可选的模型调用示例](examples/agent.py) · [Python Runner](runner/main.py)

## 运行边界

仅用于可信开发机上的受控实验。控制服务需要高权限 Docker socket，容器与宿主共享内核。**不要直接向公网开放任意代码执行接口。**

[默认容器配置](runtime.go#L108)使用非 root 用户、禁网、只读根文件系统，限制为 0.5 核 CPU、256 MiB 内存、32 个 PID 和 64 MiB 临时工作区。详见[安全说明](docs/security.md)和[已知限制](docs/limitations.md)。

## 测试与监控

Windows 上三个 Go 包通过 10 轮 `go test -race`。启用 MySQL、Redis、真实容器与 HTTP 集成测试后，Go 语句覆盖率为 [84.97%（882/1,038）](docs/evidence/windows-coverage.txt)。复现步骤见[测试指南](docs/testing.md)和[验收记录](docs/acceptance.md)。

用 `docker compose --profile monitor up -d` 启动 Prometheus 和 [Grafana 看板](configs/grafana/dashboards/agentbox.json)，观察容器池状态、各操作 P95 耗时和 goroutine 数。用 `docker compose --profile monitor down` 停止服务并保留数据卷。

![控制台中的会话和容器池状态](docs/screenshots/dashboard.png)
