# AgentBox
[English](README_EN.md) · [快速启动](docs/quick-start.md) · [API](docs/api.md) · [真实压测](benchmarks/reports/review.md) · [验收记录](docs/acceptance.md)

面向 AI Agent 的单机有状态 Python 执行沙箱。每个会话拥有一个独立的 Linux 容器和常驻解释器。在第一轮定义变量、函数或文件，下一轮可继续计算。核心功能无需大模型密钥。

![Playground 真实浏览器联调](docs/screenshots/playground.png)

## 跑一次多轮执行
需要 Linux Docker Engine、Compose v2 和 Python 3.11+。在仓库根目录执行

```sh
python scripts/setup.py
docker build -t agentbox-runner:local runner
docker compose up -d --build
curl -fsS http://127.0.0.1:18080/readyz
python examples/demo.py
```

打开 [本机控制台](http://127.0.0.1:18080)，使用本机 .env 首次生成的 ADMIN_KEY。进入实验室，依次运行 x = 100 和 print(x + 50)。[curl 示例](docs/api.md) · [Python](examples/client.py) · [Go](examples/client.go) · [可选 Agent](examples/agent.py)

## 一次请求如何运行
```mermaid
flowchart LR
 Web[React / Monaco] --> Go[Go HTTP + SSE]
 Agent --> Go
 Go --> Redis[Redis Lua 双桶]
 Go --> DB[(MySQL 审计)]
 Go --> Pool[预热池与限额]
 Pool --> Session[会话 FIFO]
 Session --> Attach[Docker Attach]
 Attach --> Runner[Python /work]
 Go --> Prometheus --> Grafana
```

- 创建前预约容量，就绪后单向认领，执行过代码的容器永不回池。Creating → Ready → Bound ⇄ Running，异常后销毁并重试。[状态图](docs/session-lifecycle.md)
- Go 端按字节和帧计数，实时流式输出。排队取消不影响正在执行的任务，运行中取消、超时或断连会废弃会话。
- 启动核对归属签名，清理遗留容器并标记 Lost。重启会丢失解释器。
- 默认半核、256 MiB 内存、32 进程、64 MiB 工作区。参数见 [配置](docs/configuration.md)。

## 实测
Windows 11、i7-14700HX、Go 1.25.5、Docker Desktop 29.9.2。本地单用户交替测试，冷启动与预热各 300 次，全部成功，B 全部命中。下表单位为毫秒。

|指标|冷启动|预热|
|---|---:|---:|
|创建 P50|218.37|6.66|
|创建 P95|244.24|8.63|
|创建 P99|251.97|9.81|
|创建到首段代码完成 P50|228.27|20.32|
|已有解释器首次执行请求 P50|9.30|13.37|

两台空闲容器的内存快照合计约 20.32–20.72 MiB。预热将创建成本前移，单独执行阶段在本次测试中略慢。0.2.0 连续建销 60.62 分钟，2,400 轮全部成功，组末均无积压。混合负载初测有 3 次清理请求被限流，调整批次间隔后复测 135/135 通过。原始失败与复测分列。
[实测报告](benchmarks/reports/review.md) · [长稳曲线与回收](benchmarks/reports/stability.md) · [方法和边界](docs/performance.md)

Windows 原生 Race 三包 10 轮通过，真实集成测试全仓 Go 语句覆盖率 **84.97%**。本机可运行 .\scripts\verify.ps1 -WithIntegration 复核。[测试范围](docs/testing.md) · [证据](docs/evidence/windows-coverage.txt)

![控制台实测](docs/screenshots/dashboard.png)

## 工程导航
|入口|用途|
|---|---|
|根目录 Go 文件|控制面、运行时、审计与测试|
|runner / web|常驻解释器和七页控制台|
|configs / migrations|监控、默认限额与数据库结构|
|tests / benchmarks|端到端回归、A–G 驱动、原始结果|
|[学习](docs/learning/01-go-basics.md) / [面试](docs/interview/project-introduction.md)|源码练习、80 题和简历材料|

执行 go test ./...、go vet ./... 和 go test -race ./...，完整验证见 [测试指南](docs/testing.md)。带监控运行 docker compose --profile monitor up -d。停止用 docker compose --profile monitor down，保留数据卷。

**仅用于可信开发机上的受控实验。** Docker socket 权限很高，普通容器共享内核，不能保证公网任意代码安全。[安全说明](docs/security.md) · [已知限制](docs/limitations.md)

后续优先做长时间稳定性实验、审计故障补偿与更强隔离运行时评估。
