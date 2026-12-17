import ast
import json
import os
import sys
import time
import traceback

# 控制通道与用户的原始标准描述符分离。
wire = os.fdopen(os.dup(1), "wb", buffering=0)
source = os.fdopen(os.dup(0), "rb")
with open(os.devnull, "r+b") as null:
    for fd in range(3):
        os.dup2(null.fileno(), fd)
scope = {"__name__": "__main__"}
ids = dict.fromkeys(("session_id", "execution_id", "request_id"), "")


def emit(kind, text=""):
    frame = dict(ids, protocol_version=1, event_type=kind, payload=text, timestamp=time.time())
    wire.write(json.dumps(frame).encode() + b"\n")


class Output:
    encoding = "utf-8"

    def __init__(self, kind):
        self.kind = kind

    def write(self, text):
        for i in range(0, len(text), 2048):
            emit(self.kind, text[i:i+2048])
        return len(text)

    def flush(self):
        pass


emit("ready")
while line := source.readline(2097153):
    try:
        msg = json.loads(line)
        if msg["protocol_version"] != 1 or msg["event_type"] != "execute":
            break
        ids = {k: msg[k] for k in ids}
        code = msg["payload"]
    except (ValueError, KeyError, TypeError):
        break
    sys.stdout, sys.stderr = Output("stdout"), Output("stderr")
    emit("started")
    status = "completed"
    try:
        tree = ast.parse(code, "<agentbox>")
        expr = tree.body.pop() if tree.body and isinstance(tree.body[-1], ast.Expr) else None
        exec(compile(tree, "<agentbox>", "exec"), scope)
        if expr:
            result = eval(compile(ast.Expression(expr.value), "<agentbox>", "eval"), scope)
            if result is not None:
                Output("result").write(repr(result))
    except BaseException as exc:
        status = "syntax_error" if isinstance(exc, SyntaxError) else "runtime_error"
        emit("error", traceback.format_exc(limit=12)[-2048:])
    emit("completed", status)
