# 验收记录 · 2026-12-17

PASS 仅指表中证据对应范围。测试在独立开发实例上进行。

|任务书检查项|状态|证据|
|---|---|---|
|Go 后端成功编译|PASS|go build ./...、Compose 多阶段构建|
|前端成功构建|PASS|npm run build（含 tsc）|
|Python Runner 正常启动|PASS|python tests/runner_test.py|
|Docker 镜像可以构建|PASS|docker build -t agentbox-runner:local runner；docker compose build api|
|Docker Compose 正常启动|PASS|docker compose --profile monitor up -d；5 项运行|
|MySQL 正常连接|PASS|/readyz mysql=true，导出 migrations/001.sql|
|Redis 正常连接|PASS|/readyz redis=true，双桶拒绝检查|
|用户身份校验正常|PASS|tests/integration.py|
|API Key 创建与撤销正常|PASS|tests/integration.py|
|创建 Session 正常|PASS|tests/integration.py|
|删除 Session 正常|PASS|tests/integration.py|
|Python 多轮变量保留|PASS|tests/integration.py|
|Python 多轮文件保留|PASS|tests/integration.py|
|不同会话相互隔离|PASS|tests/integration.py|
|Python 异常正确返回|PASS|tests/integration.py|
|SSE 流式输出正常|PASS|tests/integration.py|
|取消任务正常|PASS|tests/integration.py|
|断连回收正常|PASS|tests/integration.py|
|执行超时回收正常|PASS|tests/integration.py|
|输出限制正常|PASS|tests/integration.py|
|内存限制配置有效|PASS|tests/integration.py 读取实际 cgroup、挂载、接口与 UID|
|CPU 限制配置有效|PASS|tests/integration.py 读取实际 cgroup、挂载、接口与 UID|
|临时工作目录容量限制有效|PASS|tests/integration.py 读取实际 cgroup、挂载、接口与 UID|
|默认网络限制有效|PASS|tests/integration.py 读取实际 cgroup、挂载、接口与 UID|
|容器非 root 运行|PASS|tests/integration.py 读取实际 cgroup、挂载、接口与 UID|
|预热池自动补货正常|PASS|http_test.go、benchmarks/reports/local.md B–C|
|预热容器不跨会话复用|PASS|pool.go 状态图与 TestState、TestClaim|
|预热池容量限制正确|PASS|TestClaim，Creating 计入上限|
|并发创建 Session 正常|PASS|压测 C、E，core_test.go|
|同一 Session 串行执行|PASS|TestFIFO、tests/integration.py|
|任务队列上限有效|PASS|TestQueueAndDelete|
|并发删除不存在竞态|PASS|TestQueueAndDelete + Linux Race|
|容器资源回收正常|PASS|TestRealRunner，删除后检查无残留|
|服务异常重启资源对账正常|PASS|TestRealRunner 对账；实际重启后原 Bound 变 Lost|
|Redis 限流有效|PASS|tests/integration.py 并发触发 429|
|MySQL 审计记录正确|PASS|tests/integration.py 查询终态；http_test.go 查询用量|
|权限隔离正常|PASS|tests/integration.py 跨用户返回 404|
|Prometheus 采集正常|PASS|tests/monitor.py 检查 up=1|
|Grafana Dashboard 可用|PASS|tests/monitor.py 检查 12 个面板查询与数据源|
|前端所有页面正常使用|PASS|tests/browser.py 全页导航及布局，关键路径交互|
|前端与后端真实联调完成|PASS|tests/browser.py 真实 SSE、删除、取消|
|单元测试通过|PASS|go test ./...|
|集成测试通过|PASS|python tests/integration.py；python scripts/coverage.py|
|Race 检查通过|PASS|Linux 早期版本回归及 Windows 本版重复与真实联调，见 evidence/|
|静态检查通过|PASS|go vet ./...；golangci-lint v2.7.2 run ./... 0 issues|
|压测脚本可运行|PASS|benchmarks/scripts/run.py 运行 A–G|
|性能数据真实可验证|PASS|benchmarks/raw 与 benchmarks/reports/local.md|
|部署文档完整|PASS|docs/deployment.md、quick-start.md|
|架构文档完整|PASS|docs/architecture.md 及专题|
|学习文档完整|PASS|docs/learning 16 章|
|面试题库完整|PASS|docs/interview 80 题|
|项目限制明确说明|PASS|docs/limitations.md|
|Windows 原生 Race|PASS|[10 轮原始输出](evidence/windows-race.txt)；三个包均通过|
|全仓及主包覆盖率大于 80%|PASS|[atomic profile](evidence/windows.cover)；882/1038，主包 757/890|
|长时间持续创建与回收|PASS|[稳定性](../benchmarks/reports/stability.md)；两套实例分别超过 60 分钟，每套 2400 轮|
|性能分析|PASS|[CPU、堆、协程、锁和阻塞](../benchmarks/reports/profiles.md)|
|浏览器扩展测试|PASS|tests/browser.py，含筛选、分页、详情、只读授权及撤销|
|Agent 示例本地协议回归|PASS|tests/agent_local.py，固定模型回复和真实沙箱|
|混合负载初测|FAIL|第二批 3 次 DELETE 429，初测共 87/90。保留原始失败。|
|混合负载独立批次复测|PASS|同账号、同桶参数，组间增加 3 秒恢复，135/135。见 [报告](../benchmarks/reports/review.md)。|
|真实付费 LLM、远程 GitHub Actions|NOT RUN|未请求付费服务，未推送|
|生产尾延迟承诺、多日稳定性|NOT RUN|本次仅为开发机受控负载|

原始表按任务书 52 项列出。补充项单独列示。资源测试读取 cgroup、挂载和接口实际值并使用受控输出与超时负载；未执行无界资源耗尽试验。页面测试覆盖主路径与代表性组合，未穷举所有浏览器和输入。参见 [逐章核对](review.md)。
