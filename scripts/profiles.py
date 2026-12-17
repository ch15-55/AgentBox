"""Sample the protected local pprof endpoints. Only publish the aggregate top tables."""
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
import subprocess
import time

import requests


def main():
    env=dict(x.split("=",1) for x in Path(".env").read_text().splitlines() if "=" in x)
    root="http://127.0.0.1:18080"
    session=requests.Session()
    session.trust_env=False
    session.headers.update(Authorization="Bearer "+env["ADMIN_KEY"])
    private=Path(".tools/profiles")
    private.mkdir(exist_ok=True,parents=True)

    def collect(kind):
        endpoint="profile?seconds=12" if kind=="cpu" else kind
        with requests.Session() as client:
            client.trust_env=False
            r=client.get(root+"/debug/pprof/"+endpoint,headers=session.headers,allow_redirects=False,timeout=20)
        assert r.status_code==200
        dst=private/(kind+".pprof")
        dst.write_bytes(r.content)
        return subprocess.check_output(["go","tool","pprof","-top","-nodecount=8",str(dst)],text=True)

    def request(method,path,**kw):
        r=session.request(method,root+"/api/v1/"+path,timeout=20,allow_redirects=False,**kw)
        assert r.status_code==200,r.status_code
        return r.json()

    assert not request("GET","sessions"),"use an idle development instance"
    with ThreadPoolExecutor(1) as pool:
        cpu=pool.submit(collect,"cpu")
        start=time.monotonic()
        for _ in range(12):
            sid=request("POST","sessions")["ID"]
            try:
                for n in range(4):
                    r=request("POST",f"sessions/{sid}/executions",json={"code":"x=globals().get('x',0)+1; print(x)"})
                    assert r["stdout"]==f"{n+1}\n"
                    time.sleep(.15)
            finally:
                request("DELETE","sessions/"+sid)
        elapsed=time.monotonic()-start
        snapshots={"cpu":cpu.result()}
    for kind in ("heap","goroutine","mutex","block"):
        snapshots[kind]=collect(kind)
    lines=["# 控制面 pprof 采样",f"开发机，12 次建销、48 次有状态执行，业务耗时 {elapsed:.2f} 秒。CPU 窗口 12 秒，其余为负载后快照，锁与阻塞为启用采样后的累计值。"]
    for kind,table in snapshots.items():
        lines.extend(["","## "+kind,"","~~~",table.rstrip(),"~~~"])
    Path("benchmarks/reports/profiles.md").write_text("\n".join(lines)+"\n",encoding="utf8")


if __name__=="__main__":
    main()
