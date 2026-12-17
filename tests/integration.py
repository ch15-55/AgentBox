"""Run against this project's local development server only."""
from local import call
from concurrent.futures import ThreadPoolExecutor
from urllib.error import HTTPError
import json, time, secrets

def expect(n, *args, **kw):
    try:
        call(*args,**kw)
    except HTTPError as e:
        assert e.code == n,(e.code,e.read())
        return
    raise AssertionError(n)

def session():
    return "sessions/"+call("sessions",{})["ID"]

def run(s,code,ms=0):
    return call(s+"/executions",dict(code=code,timeout_ms=ms))

def stream(s):
    r=call(s+"/execute-stream",{"code":"import time\nprint('go')\ntime.sleep(3)"})
    assert r.readline().strip()==b"event: queued"
    return r,json.loads(r.readline()[6:])["execution_id"]

def gone(s):
    for _ in range(20):
        time.sleep(.2)
        if not any(v["ID"]==s.split("/")[1] for v in call("sessions")):
            return
    raise AssertionError("session alive")

expect(401,"sessions",key="bad")
a=session()
b=session()
try:
    assert run(a,"import os\nx=100\ndef f(y): return x+y\nwith open('abc','w') as file: file.write('中文')")["status"]=="completed"
    assert run(a,"print(open('abc').read());f(50)")["result"]=="150"
    assert run(b,"import os\n('x' in globals(),os.path.exists('abc'))")["result"]=="(False, False)"
    assert run(a,"if")["status"]=="syntax_error"
    assert run(a,"1/0")["status"]=="runtime_error"
    assert run(a,"x")["result"]=="100"
    print("PASS state, files, isolation, exceptions")
    security=run(a,"""import pathlib, socket
read=lambda f:pathlib.Path('/sys/fs/cgroup/'+f).read_text().strip()
assert os.getuid()==65532
assert read('pids.max')=='32'
assert read('memory.max')=='268435456'
assert int(read('cpu.max').split()[0])*2==int(read('cpu.max').split()[1])
assert os.statvfs('/').f_flag & os.ST_RDONLY
st=os.statvfs('/work')
assert st.f_blocks*st.f_frsize==67108864
assert [n for i,n in socket.if_nameindex()]==['lo']
print('limits ok')""")
    assert security["stdout"]=="limits ok\n",security
    print("PASS cgroup v2, UID, network, tmpfs, readonly")
    auth=call("api-keys",{"Owner":"test"+secrets.token_hex(4),"Hours":1})
    try:
        expect(404,a,key=auth["key"])
        expect(403,"api-keys",key=auth["key"])
        assert call("sessions",key=auth["key"])==[]
        with ThreadPoolExecutor(12) as workers:
            def hit(_):
                try:
                    call("sessions",key=auth["key"])
                    return 200
                except HTTPError as e:
                    return e.code
            assert 429 in list(workers.map(hit,range(65)))
    finally:
        call("api-keys/"+auth["id"],method="DELETE")
    expect(401,"sessions",key=auth["key"])
    print("PASS auth, owner, revocation, rate limit")
    time.sleep(2)
    with ThreadPoolExecutor(4) as workers:
        f=workers.submit(run,a,"import time;time.sleep(.7);x=2026")
        time.sleep(.18)
        r,x=stream(a)
        call("executions/"+x+"/cancel",{})
        assert b"event: cancelled" in r.read()
        assert run(a,"x")["result"]=="2026"
        assert f.result()["status"]=="completed"
    print("PASS serialization and queued cancellation")
finally:
    for s in (a,b):
        call(s,method="DELETE")
time.sleep(.5)
s=session()
r,x=stream(s)
assert any(line.startswith(b"event: stdout") for line in r)
call("executions/"+x+"/cancel",{})
assert b"event: cancelled" in r.read()
gone(s)
s=session()
r,x=stream(s)
assert any(line.startswith(b"event: stdout") for line in r)
r.close()
gone(s)
time.sleep(.5)
s=session()
assert run(s,"import time;time.sleep(.6)",100)["status"]=="timeout"
gone(s)
s=session()
z=run(s,"print('a'*1050000)")
assert z["status"]=="output_limit" and z["truncated"] and len(z["stdout"])==1048576
gone(s)
time.sleep(.3)
assert call("executions/"+z["execution_id"])["status"]=="output_limit"
print("PASS streaming, cancellation, disconnect, timeout, output, audit")
