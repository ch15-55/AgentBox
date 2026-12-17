"""Use every F sample. Missing groups, missing rows and teardown failures are explicit."""
import json
import statistics
from pathlib import Path

base=Path("benchmarks")
out=["# 持续建销复核","", "两套独立控制面在同一台开发机上部分重叠运行。它们使用不同的数据库、Redis 和签名，均按单进程单用户持续建销。两次运行分别统计，不用作版本性能对照。每次请求校验输出 42、执行终态和删除响应。冷暖基准在此后单独运行。"]
for d in sorted((base/"raw").glob("*/")):
    files=sorted(d.glob("F-1-*.json"),key=lambda f:int(f.stem.split("-")[-1]))
    if not files:continue
    groups=[json.loads(f.read_text()) for f in files]
    if groups[0]["n"]<100:continue
    machine=json.loads((d/"machine.json").read_text())
    trace=[s for g in groups for s in g["trace"]]
    rows=[x for g in groups for x in g["rows"]]
    seconds=sum(g["elapsed"] for g in groups)
    elapsed=trace[-1]["timestamp"]-trace[0]["timestamp"]
    failures=sum(bool(x["Failure"]) for x in rows)
    missing=2400-len(rows)
    dirty=sum(any(g["after"].get(k,0) for k in ("Creating","Running","Bound","Destroying","Retry")) for g in groups)
    high=max(s['agentbox_pool{state="Total"}'] for s in trace)
    resets=sum(a["process_cpu_seconds_total"]>b["process_cpu_seconds_total"] for a,b in zip(trace,trace[1:]))
    ok=seconds>=3600 and failures==missing==dirty==resets==0 and high<=machine["limits"]["MaxTotal"]
    out+=["",f"## {machine['version']} · {d.name} · {'PASS' if ok else '未通过或未完成'}","",
        f"[环境与限额](../raw/{d.name}/machine.json) · {len(groups)} 组，累计负载 {seconds/60:.2f} 分钟，首末采样相隔 {elapsed/60:.2f} 分钟。成功 {len(rows)-failures}，失败 {failures}，缺样 {missing}。组末未回收 {dirty} 组，采样容器总量峰值 {high:g}，CPU 累计量回退 {resets} 次。",
        "", "|指标|首 5 分钟中位|末 5 分钟中位|峰值|末次|","|---|---:|---:|---:|---:|"]
    for field,unit,scale in [("process_resident_memory_bytes","RSS MiB",2**20),("go_memstats_heap_alloc_bytes","Go heap MiB",2**20),("go_goroutines","Goroutine",1),("process_open_fds","文件描述符",1),('agentbox_pool{state="Ready"}',"空闲容器",1)]:
        if field not in trace[0]:continue
        vals=[s[field]/scale for s in trace]
        start=[s[field]/scale for s in trace if s["timestamp"]<=trace[0]["timestamp"]+300]
        end=[s[field]/scale for s in trace if s["timestamp"]>=trace[-1]["timestamp"]-300]
        out.append(f"|{unit}|{statistics.median(start):.2f}|{statistics.median(end):.2f}|{max(vals):.2f}|{vals[-1]:.2f}|")
    out+=["","|原始组|分钟|成功|失败|实际销毁计数增量|末端活跃|末端待销毁/重试|","|---|---:|---:|---:|---:|---:|---:|"]
    for file,g in zip(files,groups):
        a=g["after"];bad=sum(bool(row["Failure"]) for row in g["rows"])
        k='agentbox_seconds_count{op="destroy"}'
        destroyed=g["trace"][-1].get(k,0)-g["trace"][0].get(k,0)
        out.append(f"|[{file.stem}](../raw/{d.name}/{file.name})|{g['elapsed']/60:.2f}|{len(g['rows'])-bad}|{bad}|{destroyed:g}|{a['Bound']+a['Running']}|{a['Destroying']+a.get('Retry',0)}|")
out+=["","通过条件为每次累计负载至少 60 分钟、完整 2,400 轮、业务失败为零、每组结束时无创建中/运行中/绑定/销毁中/待重试资源、采样总量不超上限、进程 CPU 累计量无回退。资源趋势单列，不能通过短间隔快照证明不存在泄漏。"]
(base/"reports"/"stability.md").write_text("\n".join(out)+"\n",encoding="utf8")
