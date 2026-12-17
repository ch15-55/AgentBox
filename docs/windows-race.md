# Windows 原生 Race 修复

Windows 11 amd64，Go 1.25.5，GCC 8.1.0，CGO_ENABLED=1。旧测试程序在进入 TestMain 之前退出 0xc0000139。检查 PE 导入表时，msvcrt.dll 没有未解析项；kernel32.dll 下的 WaitOnAddress、WakeByAddressAll 和 WakeByAddressSingle 在本机无法通过该入口解析。

## 复核

```powershell
$env:Path="$PWD\.tools\go\bin;$env:Path"
go version
go env GOOS GOARCH CGO_ENABLED CC
gcc --print-file-name libsynchronization.a
dlltool -I (gcc --print-file-name libsynchronization.a)
go test -race -count=10 ./...
python scripts/coverage.py
```

本机同步导入库指向 api-ms-win-core-synch-l1-2-0.dll。先通过显式外部链接验证，再在三个独立测试包各添加 race_windows.go，条件限定 windows、amd64、cgo 和 race。链接器优先解析 -lsynchronization。普通编译和 Linux 构建不引入此文件。没有修改全局 Go 配置、替换系统 DLL 或关闭竞态检测。新包若复用旧版 Windows 编译器需再次验证。其他机器推荐使用自带该库的新版 MinGW-w64，参阅 [Go 官方要求](https://go.dev/doc/articles/race_detector#Requirements)。

[原生重复测试](evidence/windows-race.txt) · [真实集成及覆盖率](evidence/windows-coverage.txt) · [原始 profile](evidence/windows.cover)。可直接运行 python scripts/gate.py docs/evidence/windows.cover 复算。

覆盖率脚本启动独立且随机密码的开发数据库和 Redis，真实 Runner 运行于项目镜像，结束后停止本次创建的容器。需要本机 Docker、.env 及 Go 工具链。Windows 上请使用 PowerShell 7，或先将 Go 加入进程 PATH。测试方式与默认 go test ./... 不同，默认快速测试不启动真实依赖。
