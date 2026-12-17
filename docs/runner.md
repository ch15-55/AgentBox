# Runner
runner/main.py 在 /work 中循环读请求。scope 作为 exec 和 eval 的 globals，函数闭包、模块与变量共享同一解释器。最后一个 AST 表达式单独求值，非 None 用 repr 返回。异常附有限 traceback；语法错误与运行异常不回滚之前的副作用。

标准文本输出经自定义 write 分片。原始 fd、C 扩展、子进程输出丢弃，不提供 stdin 交互。不要依赖自定义线程在请求之间安全传输输出。python tests/runner_test.py 仅运行固定样例，业务代码必须通过容器。
