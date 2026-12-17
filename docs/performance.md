# 本地性能实验

测试驱动只访问 127.0.0.1:18080，不使用代理或 HTTP 重定向。使用单独的 AgentBox 开发实例，关闭控制台自动刷新，等待其他用户退出。只管理脚本创建的会话与临时 Key。此前启动的项目需使用同一份 .env 和相同 runner 镜像。测试会留下真实审计记录。请勿在生产环境运行。

## 复现

Go 使用项目 go.mod，Python 3.11+ 需安装 requests、psutil 和 matplotlib。根目录运行以下命令。先设置控制面环境变量 AB_ENABLED=false 并启动，然后跑 A。保持其他参数一致，服务优雅关闭并以 AB_ENABLED=true 重启，等池内 Ready 达到 2 再跑 B–G。原生运行时把示例进程号换成本轮 API 服务 PID，Compose 模式省略 --pid，不会采集宿主进程 RSS 或 Windows 句柄。

```sh
python benchmarks/scripts/run.py A --pid 1234
# 重启控制面并等待预热
python benchmarks/scripts/run.py BCDEFG --pid 2345
python benchmarks/scripts/report.py
```

每次执行写入 benchmarks/raw 下独立的 UTC 时间目录，含机器配置、原始轮次和指标快照。可向 report.py 显式传入配对目录，避免合并不相关实验。默认重复 3 组，--repeat 控制组数。--cycles 控制 D、F 的每组轮次，默认 10。长稳实验可单独跑 F --cycles 1000 --repeat 3，间隔 1.5 秒，预计超过 75 分钟。先观察内存、队列与回收是否正常再扩展。若进程中断，剩余会话由服务 GC 处理，临时测试 Key 一小时过期。

|场景|请求模式|判定|
|---|---|---|
|A|关闭预热，单用户创建、执行、删除|Warm 为假，输出 42|
|B|开启预热，等待 Ready 后走 A 相同路径|查看 Warm 与输出，未命中纳入报告|
|C|3 个调用同时申请，超过默认两个待命名额|观察实际冷热混合比例|
|D|单会话递增变量 n|每轮与期望序号相同|
|E|每个用户独立 Key，按 1、2、3 并发创建和销毁|按并发分别计数，记录失败|
|F|反复创建、执行并删除|对照末尾 after、内存和 Goroutine 趋势|
|G|打印 42，等待 100 ms 再打印 43|首块非空 stdout 至完整终态均来自 SSE|

## 指标口径

- Create 为发起 HTTP POST sessions 到成功解码会话，含鉴权、绑定、Runner 就绪与元数据写入。预热时 Runner 已在请求前就绪。Runner Ready 计时从 Docker 创建开始到收到就绪帧，冷启动与异步补货均计入。
- Execute 为执行请求至完整响应。Total 为该轮开始至获得执行结果，不含删除。D 仅首轮包含创建。Queue 是 Go 服务端开始执行前经过的整毫秒数。First 从发起 SSE 请求到收到首个 stdout 事件。
- Delete 为删除接口响应，实际异步销毁耗时来自 agentbox_seconds 的 destroy 序列。after 是等待回收后的池快照。重试或仍在回收需单独检查。指标采集自身会消耗少量资源。
- Windows 记录控制进程句柄，Linux 原生运行记录文件描述符，两者不可直接比较。CPU 百分比来自 psutil 进程采样，100% 对应约一个逻辑核。Docker stats 提供签名实例标签筛选后的空闲容器瞬时成本，未包含 Docker Desktop 虚拟机固定开销。脚本只读取标签和资源统计。
- [本地结果](../benchmarks/reports/local.md) 保留小样本与失败。这里的优化变量是预热开关。若 Create 主要由 runner_ready 占用，提前支付这段等待可缩短命中请求路径，代价是额外空闲 RSS 和补货时 CPU。对照时保持 Go 构建方式、镜像、机器、资源上限、接口、代码、网络和成功条件一致。若命中率下降，先看 Creating 与 Destroying 水位、启动失败及配额，再考虑增加空闲数。增加容量前需重新验证主机余量。
## Go 帧解析微基准

运行 go test -run '^$' -bench BenchmarkFrame -benchmem -benchtime 300ms -count 3 .。同一台 Windows 开发机和 Go 1.25.5，单次扫描 started、completed 两帧，含 Scanner 建立成本。旧版在 receive 循环体内声明 var f Frame。新版将声明提至循环之前，每次解码前赋 Frame{}，避免残留字段通过协议校验。要复现旧路径，在临时副本还原该一处改动。

|轮次|每次分配|字节|三次 ns/op|
|---|---:|---:|---|
|[原始](../benchmarks/raw/protocol-before.txt)|16|4920|3190、3126、3098|
|[修改后，后台正在编译](../benchmarks/raw/protocol-after.txt)|15|4824|18388、11654、10871|
|[编译结束复测](../benchmarks/raw/protocol-repeat.txt)|15|4824|3009、3039、3061|

观察到分配量下降，计时易受系统负载影响。未测出这项改动对真实沙箱端到端延迟的独立贡献。维护代价是不能漏掉每轮清零。
## 0.2 复核方法
准备项目 .env、Linux Engine、Runner 镜像及 requirements-dev.txt 后执行以下命令。脚本生成独立的 Compose 项目，限定回环端口，临时 MySQL 使用内存文件系统。控制面共享同一 Docker Engine，结束时仅停止该次项目。需要约 80 分钟及足够的 Docker 磁盘、CPU 和内存预算。

```sh
docker build -t agentbox-review:local .
python benchmarks/scripts/campaign.py all
python benchmarks/scripts/report.py
python benchmarks/scripts/stability.py
```

F 连续 12 组，每组 200 轮，相邻轮次暂停 1.5 秒，每 5 秒记录一次指标。另有上一版本 3 组各 800 次。时段部分重叠，分别统计，不能把时长相加。F 关注长期稳定与回收，没有用于比较版本之间的延迟收益。

A/B 采用 ABBAAB 顺序，三块冷启动、三块开启预热，每块 100 个独立会话，450ms 相同轮间暂停。B 内若未命中也计入总耗时，命中率另列。两种配置使用同一个 api 镜像及 runner 镜像、同一服务网络、相同限额与相同 Python 输入。唯一实验变量为 AB_ENABLED，控制面重启后的连接和预热状态可能影响块首轮。C 以三个并发用户请求耗尽两个预热位；D 每组在一个会话执行 100 次；E 使用三个不同用户、并发 1/2/3；G 重复 10 组各三次实时输出。QPS 包括驱动间歇，P99 为经验分位值，不用于给出 SLA。

report.py 无参数时仅聚合版本 0.2.0 且环境兼容的数据。如有多次实验，显式传入该轮原始目录，避免混合。历史 local.md、review.md 与 stability.md 分开保存。RSS 使用 Linux 进程常驻内存，CPU 为相邻快照 CPU 秒增量除以时间差（单核为 100%），快照间隔包含空闲和后台任务。

### C 组中断与复核
三个 worker 共用一个开发账号，单轮各发创建、执行和删除，轮间 800 ms，接近或超过默认 10/s 的持续补充率。初测 90 轮中有 3 次 DELETE 429，收尾没有释放所有绑定，驱动主动停止。该次临时栈被关闭。修订驱动保留原错误，并在删除失败时最多额外尝试三次（300、600、900 ms），独立轮次组间按照 burst/rate 恢复桶容量。默认配置即 3 秒。复测 135 次通过。初测和复测不得直接相加宣称全通过。回归用例 TestLifecycle/throttle 单独检查首次失败与清理成功可以同时成立。
