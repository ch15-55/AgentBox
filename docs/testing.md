# 测试与验收

## 快速检查
Go 1.25.5、GCC、Docker Desktop Linux 容器、Python 3.11+。在 Windows 项目目录可先执行 $env:Path="$PWD\.tools\go\bin;$env:Path"，新机器请使用安装好的 Go。

```sh
go test ./...
go test -race -count=10 ./...
go vet ./...
golangci-lint run ./...
python tests/runner_test.py
```

## 真实依赖与覆盖率
先运行 python scripts/setup.py 并执行 docker build -t agentbox-runner:local runner。python scripts/coverage.py 通过本机 Docker 创建使用随机端口和随机凭据的临时 MySQL 及 Redis，启用真实容器、HTTP 和启动测试，以 Race 和 atomic 模式生成 .tools/profile。脚本逐包及汇总检查覆盖率严格高于 80%，分母包含所有被测 Go 包。默认快速测试跳过这些显式集成测试。独立检查已交付证据用 python scripts/gate.py docs/evidence/windows.cover。详见 [Windows 原生修复](windows-race.md)。

## 部署后
安装 requirements-dev.txt 与 Chrome，在独立本地开发实例上执行 python tests/integration.py、python tests/browser.py、python tests/monitor.py。最后一项需 monitor profile。浏览器测试覆盖真实 SSE、断连相关行为、取消、删除、刷新、主题、移动布局、执行记录搜索/反转/详情、具备足够数据时翻页、只读密钥创建与撤销。浏览器截图保存到 docs/screenshots。测试仅用于专用开发数据，避免与压测同时执行。
Windows 本机快速入口为 .\scripts\verify.ps1。附带 -WithIntegration 时使用临时依赖并执行覆盖率门槛。可选的 python tests/agent_local.py 通过本地固定回复验证两次兼容 API 请求和真实执行，未连接任何商业模型。
