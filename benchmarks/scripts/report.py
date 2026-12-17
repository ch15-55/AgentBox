"""Aggregate selected raw run directories. No synthetic measurements."""
import json
import math
import statistics as st
import sys
from collections import defaultdict
from pathlib import Path

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt

base = Path("benchmarks")
charts = base / "charts" / "review"
charts.mkdir(exist_ok=True)
reports = base / "reports"
reports.mkdir(exist_ok=True)
groups = defaultdict(list)
runs = list(map(Path, sys.argv[1:])) or [d for d in sorted((base / "raw").glob("*/"))
    if (d/"machine.json").exists() and json.loads((d/"machine.json").read_text()).get("version")=="0.2.0"]
machines = []
lines = ["# AgentBox 本地实验记录", "", "## 实验环境", ""]
for path in runs:
    if not list(path.glob("?-*.json")):
        continue
    machine = json.loads((path / "machine.json").read_text())
    machines.append(machine)
    lines.append(f"- [{path.name}](../raw/{path.name}/machine.json) · {machine['os']} · {machine['cpu']} · {machine['logical']} 逻辑核 · 可用 {machine['free']/2**30:.2f} GiB · {machine['go']} · Docker {machine['docker']} · 镜像 {machine['image'][:19]} · 空闲容器 CPU / 内存快照 {machine['idle']}")
    for f in sorted(path.glob("?-*.json"),key=lambda f:int(f.stem.split("-")[-1])):
        record = json.loads(f.read_text())
        name=record["case"] + str(record["workers"])
        if name=="C3" and "CleanupRetries" not in record["rows"][0]:
            name+="（初测）"
        groups[name].append(record)
if not groups:
    raise SystemExit("No benchmark samples")
if len({(x["image"], x.get("control_image"),x["version"], x["go"], x["docker"], x["cpu"], x["limits"]["MemoryMiB"], x["limits"]["MilliCPU"]) for x in machines}) > 1:
    raise SystemExit("Incompatible environments. Select matching directories explicitly.")


def percentile(v, p):
    return sorted(v)[math.ceil(p * len(v)) - 1]


def avg(v):
    return f"{st.mean(v):.2f}" if v else "—"


def delta(r, op, metric):
    key = f'agentbox_seconds_{metric}{{op="{op}"}}'
    return r["trace"][-1].get(key, 0) - r["trace"][0].get(key, 0)


lines.extend(["", "## 完成率与耗时", "", "单位 ms。成功要求 Python 终态完成、输出匹配且删除请求成功。QPS 按成功业务轮次除以驱动墙钟时间计算，含休眠和进程启动。命中率只计创建成功的会话。", "",
              "|场景×并发|组数|成功/提交|成功率|错误率|超时率|命中率|QPS|Runner Ready 均值|实际回收均值|", "|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|"])
durations = ["", "分位数采用最近秩法，仅统计成功轮次。少于 100 个样本时 P99 等于样本最大值，不能推断稳定尾延迟。", "", "|场景|指标|n|平均|最小|P50|P95|P99|最大|", "|---|---|---:|---:|---:|---:|---:|---:|---:|"]
series = {}
for name, records in sorted(groups.items()):
    rows = [m for r in records for m in r["rows"]]
    ok = [m for m in rows if not m["Failure"]]
    count = len(rows)
    timeout = sum("timeout" in m["Failure"].lower() for m in rows)
    hits = [int(m["Warm"]) for m in ok if m["Create"]]
    cols = []
    for op in ("runner_ready", "destroy"):
        n = sum(delta(r, op, "count") for r in records)
        total = sum(delta(r, op, "sum") for r in records)
        cols.append(f"{1000*total/n:.2f} ({int(n)})" if n else "—")
    hit = f"{st.mean(hits):.1%}" if hits else "—"
    lines.append(f"|{name}|{len(records)}|{len(ok)}/{count}|{len(ok)/count:.1%}|{1-len(ok)/count:.1%}|{timeout/count:.1%}|{hit}|{len(ok)/sum(r['elapsed'] for r in records):.2f}|{'|'.join(cols)}|")
    for field in ("Create", "Execute", "Total", "First", "Queue", "Delete"):
        v = [m[field] for m in ok if m[field] or field == "Queue"]
        if v:
            series[name, field] = v
            durations.append(f"|{name}|{field}|{len(v)}|{avg(v)}|{min(v):.2f}|{percentile(v,.5):.2f}|{percentile(v,.95):.2f}|{percentile(v,.99):.2f}|{max(v):.2f}|")
lines.extend(durations)
lines.extend(["", "## 控制面采样", "", "各组快照最大值。Windows 为句柄，Linux 为文件描述符。active 仅计 Bound 与 Running。", "",
              "|场景|CPU %|RSS MiB|Goroutine|句柄或 FD|active|", "|---|---:|---:|---:|---:|---:|"])
for name, records in sorted(groups.items()):
    snapshots = [s for r in records for s in r["trace"]]
    for i,point in enumerate(snapshots):
        if "process_resident_memory_bytes" in point:
            point["rss"]=point["process_resident_memory_bytes"]
            point["handles"]=point["process_open_fds"]
            if i:
                prev=snapshots[i-1]
                dt=point["timestamp"]-prev["timestamp"]
                if dt>0:point["cpu"]=100*(point["process_cpu_seconds_total"]-prev["process_cpu_seconds_total"])/dt
    peaks = []
    for field, divisor in (("cpu", 1), ("rss", 2**20), ("go_goroutines", 1), ("handles", 1)):
        points = [s[field] / divisor for s in snapshots if field in s]
        peaks.append(f"{max(points):.2f}" if points else "—")
    active = max(sum(s.get('agentbox_pool{state="' + state + '"}', 0) for state in ("Bound", "Running")) for s in snapshots)
    lines.append(f"|{name}|{'|'.join(peaks)}|{active:g}|")
lines.append("\n短轮次可能只采到开始与结束时的空闲状态，active 为 0 不代表没有执行。")


def save(name, title, unit):
    plt.title(title)
    plt.ylabel(unit)
    plt.grid(axis="y", alpha=.2)
    plt.tight_layout()
    plt.savefig(charts / (name + ".png"), dpi=130)
    plt.close()
    lines.extend(["", f"![{title}](../charts/review/{name}.png)"])


if ("A1","Create") in series and ("B1","Create") in series:
    plt.figure(figsize=(6,3))
    plt.bar(["A · disabled", "B · enabled"], [st.median(series[k,"Create"]) for k in ["A1","B1"]], color=["#6557ce", "#008879"])
    save("create","Session creation · median", "ms")
    lines.extend(["", f"A、B 创建中位数分别为 {st.median(series['A1','Create']):.2f} 和 {st.median(series['B1','Create']):.2f} ms。预热将镜像启动与解释器就绪等待移到请求之前，仍需健康检查和数据库写入。额外成本见上方空闲采样，瞬时 CPU 无法代表长期平均。"])
items = [(int(k[1:]), percentile(series[k,"Create"],.99)) for k in sorted(groups) if k.startswith("E") and (k,"Create") in series]
if items:
    plt.figure(figsize=(6,3))
    plt.plot(*zip(*items), marker="o")
    plt.xticks([i for i, _ in items])
    plt.xlabel("Concurrent users")
    save("concurrency", "Empirical creation P99 · exploratory only", "ms")
if "F1" in groups:
    for field, title, divisor, unit in [("process_open_fds","Open file descriptors",1,"count"),("rss","Control plane memory",2**20,"MiB"), ("go_goroutines","Go routines",1,"count")]:
        vals = [(s["timestamp"],s[field]/divisor) for r in groups["F1"] for s in r["trace"] if field in s]
        if vals:
            plt.figure(figsize=(6,3))
            plt.plot([t-vals[0][0] for t,_ in vals],[v for _,v in vals])
            plt.xlabel("Elapsed seconds")
            save(field, title, unit)
    span = sum(r["elapsed"] for r in groups["F1"])
    lines.extend(["", f"F 累计负载 {span:.1f} 秒。此采样覆盖周期性建销，不足以排除低频故障或多日泄漏。"])
lines.extend(["", "Runner Ready 与实际回收取观察窗口内 Prometheus 计时器增量，括号内为事件数，可能包括异步补货与前次请求的清理。未观察到事件记作 —。指标定义与复现见 [实验说明](../../docs/performance.md)。"])
(reports / "review.md").write_text("\n".join(lines) + "\n", encoding="utf-8")
