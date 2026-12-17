//go:build windows && race && cgo && amd64

package examples

// 旧 MinGW 的 kernel32 导入库错误地包含 WaitOnAddress 和 WakeByAddress*。
// 仅在 Windows Race 构建中优先链接系统同步 API 集。

// #cgo LDFLAGS: -lsynchronization
import "C"
