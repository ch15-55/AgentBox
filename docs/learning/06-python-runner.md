# 06 · 常驻解释器与 AST

入口 [runner/main.py](../../runner/main.py) 中的 `emit`。先用调试器跟一次调用，再合上源文件复述。

**路径**　读取 execute → ast.parse → exec → eval → completed

scope 是长期存在的字典。名字 x 映射到 Python 对象，函数也通过该命名空间查找全局量。最后一条表达式先从语法树取出，避免执行两次。

## 源码定位

```python
        exec(compile(tree, "<agentbox>", "exec"), scope)
        if expr:
            result = eval(compile(ast.Expression(expr.value), "<agentbox>", "eval"), scope)
```

## 读代码时做三个判断

- **为何不每次新建 Python 进程？** 需要共享变量和函数。不同解释器拥有不同堆。留意误区「共用目录就能保留变量」。
- **如何保留导入状态？** 复用解释器与 scope。模块名绑定与模块缓存继续存在。留意误区「只保存上次 stdout」。
- **如何返回表达式？** 单独 eval 末尾表达式。exec 整段代码没有表达式返回值。留意误区「把代码全部替换成 eval」。

## 取舍与练习

每轮启动进程易于清理，但函数、模块对象和打开的资源很难完整序列化。

**手写**　重写 `emit` 的核心分支，写出输入、输出和失败时仍需释放的资源，再与源码逐项比对。

**独立练习**　第一轮定义含副作用的函数，第二轮以函数调用结尾，第三轮检查副作用只发生一次。

**面试追问**　异常后能回滚吗？进程直接退出会怎样？[对照回答](../interview/architecture-interview.md)
