"""Run from repository root. Uses local .env only, never persists access tokens."""
import argparse
import concurrent.futures
import datetime as dt
import hashlib
import json
import os
import platform
import re
import subprocess
import time
from pathlib import Path

import psutil
import requests


def cmd(*args):
    return subprocess.check_output(args, text=True, encoding="utf-8").strip()


port=int(os.getenv("AGENTBOX_BENCH_PORT","18080"))
if not 1024<=port<65536:
    raise ValueError("invalid port")


def request(path, method="GET", **kwargs):
    res = session.request(method, f"http://127.0.0.1:{port}" + path,
                          allow_redirects=False, timeout=10, **kwargs)
    if not 200 <= res.status_code < 300:
        raise RuntimeError(f"{path} HTTP {res.status_code}")
    return res


def dashboard():
    d = request("/api/v1/dashboard").json()
    return {k: d[k] for k in ("pool", "limits", "version")}


def metrics():
    raw = request("/metrics").text
    return {k: float(v) for k, v in re.findall(
        r"^((?:agentbox_\S+|go_goroutines|process_(?:open_fds|resident_memory_bytes|cpu_seconds_total))) ([0-9.eE+-]+)$", raw, re.M)
        if "_bucket" not in k}


def sample(proc):
    m = metrics()
    if proc:
        m.update(rss=proc.memory_info().rss, cpu=proc.cpu_percent(None),
                 handles=proc.num_handles() if os.name == "nt" else proc.num_fds())
    return {"timestamp": time.time(), **m}


def idle():
    ids = cmd("docker", "ps", "-q", "--filter", "label=application=agentbox",
              "--filter", "label=instance_id=" + hashlib.sha256(env["INSTANCE_SECRET"].encode()).hexdigest()[:20]).split()
    if not ids:
        return []
    return [json.loads(row) for row in cmd("docker", "stats", "--no-stream", "--format",
            '{"memory":"{{.MemUsage}}","cpu":"{{.CPUPerc}}"}', *ids).splitlines()]


def run(case, workers, n, pause, repeat):
    before = dashboard()
    if before["limits"]["Enabled"] != (case != "A"):
        raise RuntimeError("A requires AB_ENABLED=false, B–G require true")
    if before["pool"]["Bound"] or before["pool"]["Running"]:
        raise RuntimeError("wait for exclusive benchmark access")
    if case == "B":
        for _ in range(30):
            if dashboard()["pool"]["Ready"]:
                break
            time.sleep(0.4)
        else:
            raise RuntimeError("no ready runner")
    meta = dict(case=case, workers=workers, n=n, repeat=repeat, pause=pause,
                available=psutil.virtual_memory().available, **before)
    trace = [sample(proc)]
    t = time.monotonic()
    with subprocess.Popen([binary, "-case", case, "-workers", str(workers), "-n", str(n),
                           "-pause", f"{pause}ms"], stdout=subprocess.PIPE,
                          env=dict(os.environ, BENCH_KEYS=",".join(keys)), text=True) as load:
        with concurrent.futures.ThreadPoolExecutor(1) as pool:
            output = pool.submit(load.communicate)
            while not output.done():
                try:
                    output.result(timeout=5 if case == 'F' and n >= 100 else .5)
                except TimeoutError:
                    trace.append(sample(proc))
            rows = [json.loads(x) for x in output.result()[0].splitlines()]
        if load.returncode:
            raise RuntimeError("load failed")
    elapsed = time.monotonic() - t
    for _ in range(50):
        time.sleep(.2)
        after = dashboard()["pool"]
        if not sum(after.get(k, 0) for k in ["Bound", "Running", "Destroying", "Retry", "Creating"]):
            break
    trace.append(sample(proc))
    record = dict(**meta, elapsed=elapsed, after=after, rows=rows, trace=trace)
    (root / f"{case}-{workers}-{repeat}.json").write_text(json.dumps(record, indent=2))
    print(root, case, workers, repeat, len(rows), "failure", sum(bool(x["Failure"]) for x in rows), flush=True)


parser = argparse.ArgumentParser()
parser.add_argument("cases", choices=["A", "BCDEFG", *"BCDEFG"])
parser.add_argument("--pid", type=int, help="local AgentBox process id, if running natively")
parser.add_argument("--repeat", default=3, type=int, choices=range(1, 501))
parser.add_argument("--cycles", default=10, type=int, choices=range(1, 1001))
parser.add_argument("--batch-size", type=int, default=1, choices=range(1,501))
parser.add_argument("--interval", type=int, default=250)
args = parser.parse_args()
env = dict(line.split("=", 1) for line in Path(".env").read_text().splitlines() if "=" in line)
if port!=18080:
    env={k:os.environ[k] for k in ("ADMIN_KEY","INSTANCE_SECRET")}
session = requests.Session()
session.trust_env = False
session.headers.update(Authorization="Bearer " + env["ADMIN_KEY"])
proc = psutil.Process(args.pid) if args.pid else None
if proc:
    proc.cpu_percent(None)
root = Path("benchmarks/raw") / dt.datetime.now(dt.timezone.utc).strftime("%Y%m%dT%H%M%S%fZ")
root.mkdir(parents=True)
binary = root.parent.parent / "scripts" / ("load-"+root.name+(".exe" if os.name=="nt" else ".bin"))
cmd("go", "build", "-o", str(binary), "./benchmarks/scripts")
info = dashboard()
if info["pool"]["Bound"] or info["pool"]["Running"]:
    raise RuntimeError("non-idle service")
if os.name == "nt":
    import winreg
    with winreg.OpenKey(winreg.HKEY_LOCAL_MACHINE, r"HARDWARE\DESCRIPTION\System\CentralProcessor\0") as key:
        cpu = winreg.QueryValueEx(key, "ProcessorNameString")[0]
else:
    cpu = platform.processor()
machine = dict(os=platform.platform(), cpu=cpu, logical=os.cpu_count(), free=psutil.virtual_memory().available,
               go=cmd("go", "version"), docker=cmd("docker", "version", "--format", "{{.Server.Version}}"),
               image=cmd("docker", "image", "inspect", "agentbox-runner:local", "--format", "{{.Id}}"),
               idle=idle(), control_image=os.environ.get("AB_TEST_IMAGE"),**info)
(root / "machine.json").write_text(json.dumps(machine, indent=2))
keys = [env["ADMIN_KEY"]] * 3
created = []
try:
    for case in args.cases:
        if case == "E":
            keys = []
            for i in range(3):
                owner = f"bench{root.name.lower()}{i}"
                result = request("/api/v1/api-keys", "POST", json={"Owner": owner, "Scope": "execute", "Hours": 1}).json()
                keys.append(result["key"])
                created.append(result["id"])
        for workers in ([1, 2, 3] if case == "E" else [3] if case == "C" else [1]):
            n = {"D": args.cycles, "F": args.cycles, "G": 3}.get(case, args.batch_size)
            for repeat in range(args.repeat):
                if case=="C" and repeat:
                    # 同一账号独立重复，按现有容量和填充速率等待满桶，不改桶配置。
                    time.sleep(info["limits"]["Burst"]/info["limits"]["Rate"])
                run(case, workers, n, 1500 if case == "F" else args.interval, repeat)
        keys = [env["ADMIN_KEY"]] * 3
finally:
    for key_id in created:
        request("/api/v1/api-keys/" + key_id, "DELETE")
    binary.unlink(missing_ok=True)


