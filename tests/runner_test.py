import sys, json, tempfile, subprocess, pathlib
runner = pathlib.Path("runner/main.py").resolve()
with tempfile.TemporaryDirectory() as tmp, subprocess.Popen(
    [sys.executable, "-IBu", runner], cwd=tmp, stdin=-1, stdout=-1
) as p:
    assert json.loads(p.stdout.readline())["event_type"] == "ready"
    def run(code):
        p.stdin.write(json.dumps(dict(protocol_version=1, event_type="execute", session_id="s", execution_id="x", request_id="r", payload=code)).encode()+b"\n")
        p.stdin.flush()
        out = ""
        while True:
            f = json.loads(p.stdout.readline())
            if f["event_type"] == "completed":
                print(f["payload"], out[:50])
                return f["payload"], out
            out += f["payload"]
    assert run("import os\nx=100\ndef add(y): return x+y\nwith open('f','w') as f: f.write('abc')")[0]=="completed"
    assert run("print('中文',open('f').read()); add(50)")[1]=="中文 abc\n150"
    assert run("if")[0]=="syntax_error"
    assert run("1/0")[0]=="runtime_error"
    assert run("os.write(1,b'fake'); x")[1]=="100"
    p.stdin.close()
    assert p.wait(3)==0
