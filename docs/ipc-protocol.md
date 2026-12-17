# Attach 协议 v1
启动前 Attach，非 TTY。runtime.go 用 stdcopy.StdCopy 解复用，io.Pipe 提供反压。换行分隔 JSON，字符串换行由 JSON 转义。Runner 输入上限 2 MiB，Go Scanner 默认上限 64 KiB，Runner 每段 2048 字符。
```json
{"protocol_version":1,"request_id":"r","session_id":"s","execution_id":"x","event_type":"execute","payload":"print(1)","timestamp":1730000000}
```
ready 无关联 ID；随后 execute → started → stdout/stderr/result/error → completed。时间戳按 Unix 秒。Go 核对版本、ID、事件顺序、字节和帧数，异常 EOF 或不合法帧废弃会话。SSE 转换 Python error 为 stderr，最后仅发送一次终态。协议描述符和普通打印分开，但同解释器恶意代码仍可篡改内部对象，严禁将帧用作授权依据。
