# architecture · 源码面试

## 常驻解释器与 AST

[复习本章](../learning/06-python-runner.md)

### Q26　为何不每次新建 Python 进程？

需要共享变量和函数。不同解释器拥有不同堆。

- 源码依据　[runner/main.py](../../runner/main.py) · `scope`。
- 追问　如何保留导入状态？
- 常见误答　「共用目录就能保留变量」。

### Q27　如何保留导入状态？

复用解释器与 scope。模块名绑定与模块缓存继续存在。

- 源码依据　[runner/main.py](../../runner/main.py) · `scope`。
- 追问　如何返回表达式？
- 常见误答　「只保存上次 stdout」。

### Q28　如何返回表达式？

单独 eval 末尾表达式。exec 整段代码没有表达式返回值。

- 源码依据　[runner/main.py](../../runner/main.py) · `eval`。
- 追问　异常后能回滚吗？
- 常见误答　「把代码全部替换成 eval」。

### Q29　异常后能回滚吗？

普通异常可继续，之前的赋值可能保留。Python 多语句执行没有事务回滚。

- 源码依据　[runner/main.py](../../runner/main.py) · `exec`。
- 追问　进程直接退出会怎样？
- 常见误答　「异常会清空变量」。

### Q30　进程直接退出会怎样？

Go 检测 EOF 并废弃会话。进程终止可能绕过 Python 异常处理。

- 源码依据　[runtime.go](../../runtime.go) · `receive`。
- 追问　为何不每次新建 Python 进程？
- 常见误答　「捕获 BaseException 就够了」。

## 帧边界和不可信输入

[复习本章](../learning/07-ipc.md)

### Q31　中文和多行如何共存？

序列化后按行传输。解码后恢复 Unicode 和换行。

- 源码依据　[runtime.go](../../runtime.go) · `receive`。
- 追问　普通 print 能伪造完成事件吗？
- 常见误答　「直接按用户输出中的换行分帧」。

### Q32　普通 print 能伪造完成事件吗？

正常输出被封装成 payload。事件类型和文本分离。

- 源码依据　[runner/main.py](../../runner/main.py) · `emit`。
- 追问　控制描述符是安全边界吗？
- 常见误答　「查找 completed 子串」。

### Q33　控制描述符是安全边界吗？

同进程代码仍可能访问它。同一解释器没有独立权限域。

- 源码依据　[runner/main.py](../../runner/main.py) · `wire`。
- 追问　为何核对三个 ID？
- 常见误答　「复制描述符即可完全信任」。

### Q34　为何核对三个 ID？

防止跨请求误关联。同会话多轮执行有不同请求与执行编号。

- 源码依据　[runtime.go](../../runtime.go) · `receive`。
- 追问　大量小帧如何控制？
- 常见误答　「只看会话 ID」。

### Q35　大量小帧如何控制？

同时限制帧数和字节数。处理空帧也有 JSON 与调度成本。

- 源码依据　[runtime.go](../../runtime.go) · `receive`。
- 追问　中文和多行如何共存？
- 常见误答　「只要总字节小就没成本」。

## POST 流与背压

[复习本章](../learning/10-sse.md)

### Q46　为何用 Fetch 读取 SSE？

提交执行需要 POST 和认证头。浏览器原生 EventSource 不方便自定义这些参数。

- 源码依据　[execution.go](../../execution.go) · `event`。
- 追问　Flush 后能保证浏览器立即显示吗？
- 常见误答　「把代码和密钥放 URL」。

### Q47　Flush 后能保证浏览器立即显示吗？

仍受代理和网络缓冲影响。服务端只能控制本层缓存。

- 源码依据　[execution.go](../../execution.go) · `event`。
- 追问　心跳有什么用？
- 常见误答　「Flush 就是客户端确认」。

### Q48　心跳有什么用？

静默计算时提供可观察的连接活动。写失败有助于发现断连。

- 源码依据　[execution.go](../../execution.go) · `execute`。
- 追问　如何保护慢客户端？
- 常见误答　「心跳证明 Python 一定在推进」。

### Q49　如何保护慢客户端？

限制写入时间并使用有界帧通道。下游停读时背压逐层传播。

- 源码依据　[execution.go](../../execution.go) · `execute`。
- 追问　异常文本与终态如何区分？
- 常见误答　「每条消息异步无限重试」。

### Q50　异常文本与终态如何区分？

错误内容走 stderr，最终状态独立发布。普通错误输出不代表执行一定失败。

- 源码依据　[execution.go](../../execution.go) · `execute`。
- 追问　为何用 Fetch 读取 SSE？
- 常见误答　「出现 stderr 一律失败」。
