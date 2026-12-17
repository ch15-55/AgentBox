import { useState, useEffect, lazy, Suspense, useRef, ReactNode } from "react";
import { createRoot } from "react-dom/client";
import {
  Boxes,
  SquareTerminal,
  Layers,
  LayoutDashboard,
  History,
  KeyRound,
  Activity,
  Server,
  Sun,
  Moon,
  RefreshCw,
  Play,
  Square,
  Plus,
  Trash2,
  LogOut,
  ChevronRight,
  Box,
  Copy,
} from "lucide-react";
import {
  ResponsiveContainer,
  AreaChart,
  Area,
  CartesianGrid,
  XAxis,
  YAxis,
  Tooltip,
} from "recharts";
import "./style.css";
const Editor = lazy(() => import("./editor"));
type Row = Record<string, any>;
const pages = [
  "概览",
  "实验室",
  "会话",
  "预热池",
  "执行记录",
  "访问密钥",
  "系统",
];
const labels = [
  "Dashboard",
  "Playground",
  "Sessions",
  "Warm Pool",
  "Executions",
  "API Keys",
  "System",
];
const icons = [
  LayoutDashboard,
  SquareTerminal,
  Layers,
  Boxes,
  History,
  KeyRound,
  Server,
];
const samples = [
  ["01 · 定义变量", 'name = "AgentBox"\nx = 100\nprint(f"你好，{name}")'],
  ["02 · 读取变量", "print(name)\nx + 50"],
  [
    "03 · 流式输出",
    "import time\nfor i in range(5):\n    print(i)\n    time.sleep(1)",
  ],
  [
    "04 · 文件读写",
    'from pathlib import Path\np = Path("note.txt")\np.write_text("AgentBox")\nprint(p.read_text())',
  ],
];
const date = (v: string) =>
  v ? new Date(v).toLocaleString("zh-CN", { hour12: false }) : "—";
const ttl = (v: string) =>
  Math.max(0, Math.ceil((Date.parse(v) - Date.now()) / 1000)) + " s";
const mem = (n: number) =>
  Number.isFinite(n) ? (n / 1048576).toFixed(1) + " MiB" : "—";
const badge = (v: string) => <span className={"badge " + v}>{String(v)}</span>;
function Cards({ values }: { values: Row }) {
  return (
    <div className="cards">
      {Object.entries(values).map(([k, v]) => (
        <article key={k}>
          <small>{k}</small>
          <strong>{v ?? "—"}</strong>
        </article>
      ))}
    </div>
  );
}
function Graph({
  data,
  field,
  title,
}: {
  data: Row[];
  field: string;
  title: string;
}) {
  return (
    <article>
      <h3>
        <Activity />
        {title}
      </h3>
      {data.length ? (
        <ResponsiveContainer width="100%" height={195}>
          <AreaChart
            data={data}
            margin={{ top: 15, right: 18, left: -12, bottom: 0 }}
          >
            <CartesianGrid stroke="var(--line)" vertical={false} />
            <XAxis
              dataKey="time"
              tickLine={false}
              axisLine={false}
              minTickGap={42}
            />
            <YAxis width={60} tickLine={false} axisLine={false} />
            <Tooltip
              contentStyle={{
                background: "var(--panel)",
                borderColor: "var(--line)",
              }}
            />
            <Area
              dataKey={field}
              name={title}
              type="linear"
              stroke="var(--mint)"
              strokeWidth={2}
              fill="var(--mint)"
              fillOpacity={0.11}
              dot={{ r: 2 }}
              isAnimationActive={false}
            />
          </AreaChart>
        </ResponsiveContainer>
      ) : (
        <p>暂无样本</p>
      )}
    </article>
  );
}
function Grid({
  rows,
  cols,
  action,
  local = true,
}: {
  rows: Row[];
  cols: Record<string, (r: Row) => ReactNode>;
  action?: (r: Row) => ReactNode;
  local?: boolean;
}) {
  const [search, set] = useState(""),
    [offset, offsetTo] = useState(0),
    [rev, reverse] = useState(false);
  const data = rows.filter((r) =>
    JSON.stringify(r).toLowerCase().includes(search.toLowerCase()),
  );
  if (rev) data.reverse();
  return (
    <article>
      {local && (
        <div className="bar">
          <input
            placeholder="搜索 ID、用户或状态"
            value={search}
            onChange={(e) => {
              set(e.target.value);
              offsetTo(0);
            }}
          />
          <button onClick={() => reverse(!rev)}>反转排序</button>
        </div>
      )}
      <div className="scroll">
        <table>
          <thead>
            <tr>
              {Object.keys(cols).map((c) => (
                <th key={c}>{c}</th>
              ))}
              <th />
            </tr>
          </thead>
          <tbody>
            {data.slice(offset, offset + 10).map((r) => (
              <tr key={r.ID || r.execution_id}>
                {Object.entries(cols).map(([c, f]) => (
                  <td key={c}>{f(r)}</td>
                ))}
                <td>{action?.(r)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {!data.length && <p>暂无匹配记录</p>}
      {(offset > 0 || data.length > 10) && (
        <div className="bar">
          <button disabled={!offset} onClick={() => offsetTo(offset - 10)}>
            上一页
          </button>
          {offset / 10 + 1}
          <button
            disabled={offset + 10 >= data.length}
            onClick={() => offsetTo(offset + 10)}
          >
            下一页
          </button>
        </div>
      )}
    </article>
  );
}
const execCols: Record<string, (r: Row) => ReactNode> = {
  "执行 ID": (r) => r.execution_id.slice(0, 12),
  会话: (r) => r.session_id.slice(0, 10),
  状态: (r) => badge(r.status),
  耗时: (r) => r.duration_ms + " ms",
  排队: (r) => r.queue_ms + " ms",
  输出: (r) => r.Bytes + " B",
  错误: (r) => r.ErrorType || "—",
  创建时间: (r) => date(r.CreatedAt),
};
function App() {
  const [key, login] = useState(sessionStorage.keyAB || ""),
    [light, theme] = useState(localStorage.themeAB === "light"),
    [page, go] = useState(0);
  const [error, warn] = useState(""),
    [dash, setDash] = useState<Row>({}),
    [rows, update] = useState<Row[]>([]),
    [history, sample] = useState<Row[]>([]);
  const [sid, select] = useState(""),
    [code, edit] = useState(samples[0][1]),
    [logs, write] = useState<Row>({}),
    [busy, setBusy] = useState(false),
    [task, setTask] = useState(""),
    [started, setStarted] = useState(false);
  const [detail, show] = useState<Row | null>(null),
    [token, reveal] = useState(""),
    [resources, stats] = useState<Row>({}),
    [batch, next] = useState(0);
  const term = useRef<HTMLPreElement>(null),
    active = useRef<AbortController | null>(null);
  const sessions: Row[] = dash.sessions || [],
    pool = dash.pool || {},
    recent: Row[] = dash.recent || [],
    selected = sessions.find((r) => r.ID === sid);
  const handle = (e: Error) => warn(e.message);
  async function fetchAPI(
    path: string,
    method = "GET",
    data?: Row,
    signal?: AbortSignal,
  ) {
    const res = await fetch("/api/v1/" + path, {
      method,
      headers: {
        Authorization: "Bearer " + key,
        "Content-Type": "application/json",
      },
      body: data ? JSON.stringify(data) : undefined,
      signal,
    });
    if (!res.ok) {
      if (res.status === 401) {
        sessionStorage.removeItem("keyAB");
        setDash({});
        update([]);
        write({});
        sample([]);
        show(null);
        reveal("");
        select("");
        edit(samples[0][1]);
        go(0);
        login("");
      }
      throw Error(
        (
          {
            401: "凭证无效或已过期",
            403: "需要管理员权限",
            429: "请求频率过高，请稍后重试",
          } as Row
        )[res.status] ||
          (await res.json()).code ||
          res.statusText,
      );
    }
    return res;
  }
  async function api(path: string, method = "GET", data?: Row) {
    const res = await fetchAPI(path, method, data);
    return JSON.parse((await res.text()) || "null");
  }
  const request = useRef(0);
  async function refresh() {
    const n = ++request.current;
    const d = await api("dashboard");
    if (page === 3) {
      const m = await (await fetch("/metrics")).text();
      for (const [method, name] of [
        ["warm", "WarmMS"],
        ["cold", "ColdMS"],
        ["replenish", "ReplenishMS"],
      ]) {
        const get = (kind: string) =>
          Number(
            m
              .split("\n")
              .find((line) =>
                line.startsWith(
                  "agentbox_seconds_" + kind + '{op="' + method + '"} ',
                ),
              )
              ?.split(" ")[1],
          );
        const count = get("count");
        if (count) d.pool[name] = ((1000 * get("sum")) / count).toFixed(2);
      }
    }
    if (request.current !== n) return;
    setDash(d);
    sample((old) => [
      ...old.slice(-59),
      {
        time: new Date().toLocaleTimeString(),
        idle: d.pool.Ready,
        creating: d.pool.Creating,
        running: d.pool.Running,
        destroying: d.pool.Destroying,
      },
    ]);
    if (page === 4 || page === 5) {
      const list = await api(
        page === 4 ? "executions?page=" + (batch + 1) : "api-keys?page=" + (batch + 1),
      );
      if (n === request.current) update(list || []);
    }
    if (page === 1 && sid && d.sessions?.some((s: Row) => s.ID === sid)) {
      const v = await api("sessions/" + sid);
      if (n === request.current) stats(v.resources || {});
    }
  }
  useEffect(() => {
    if (!key) return;
    refresh().catch(handle);
    const t = setInterval(() => refresh().catch(handle), 5000);
    return () => {
      clearInterval(t);
      request.current++;
    };
  }, [key, page, sid, batch]);
  useEffect(() => {
    if (term.current) term.current.scrollTop = term.current.scrollHeight;
  }, [logs]);
  async function create() {
    const s = await api("sessions", "POST");
    select(s.ID);
    stats({});
    go(1);
    await refresh();
  }
  async function close(id: string) {
    await api("sessions/" + id, "DELETE");
    if (sid === id) select("");
    await refresh();
  }
  async function run() {
    if (busy || !selected) return;
    warn("");
    setBusy(true);
    setStarted(false);
    setTask("");
    const ctl = new AbortController();
    active.current = ctl;
    const append = (s: string) =>
      write((old) => ({
        ...old,
        [sid]: ((old[sid] || "") + s).slice(-131072),
      }));
    append("\n› " + code.split("\n")[0] + "\n");
    try {
      const res = await fetchAPI(
        "sessions/" + sid + "/execute-stream",
        "POST",
        { code },
        ctl.signal,
      );
      let buf = "", terminal = false;
      const reader = res.body!.pipeThrough(new TextDecoderStream()).getReader();
      while (true) {
        const { done, value } = await reader.read();
        if (done) break;
        const parts = (buf + value).split("\n\n");
        buf = parts.pop()!;
        let text = "";
        for (const block of parts) {
          const [event, data] = block.split("\n"),
            kind = event.slice(7);
          const { execution_id, payload } = JSON.parse(data.slice(6));
          if (kind === "queued") setTask(execution_id);
          if (kind === "started") setStarted(true);
          if (["stdout", "stderr", "result"].includes(kind)) text += payload;
          if (["completed", "cancelled", "timeout", "error"].includes(kind)) {
            const end = JSON.parse(payload);
            terminal = true;
            text +=
              "\n" +
              end.status +
              " · 执行 " +
              end.duration_ms +
              " ms · 排队 " +
              end.queue_ms +
              " ms\n";
          }
        }
        if (text) append(text);
      }
      if (!terminal) throw Error("输出连接中断，请检查会话状态");
    } finally {
      ctl.abort();
      setTask("");
      setBusy(false);
      active.current = null;
      refresh().catch(handle);
    }
  }
  const brand = (
    <b>
      <Box />
      AgentBox
    </b>
  );
  if (!key)
    return (
      <div className={"login " + (light ? "light" : "")}>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            const k = String(new FormData(e.currentTarget).get("key")).trim();
            sessionStorage.keyAB = k;
            login(k);
            warn("");
          }}
        >
          {brand}
          <h2>连接开发者控制台</h2>
          <p>使用本地 API Key 访问沙箱工作区。</p>
          <input
            type="password"
            required
            name="key"
            placeholder="API Key"
            autoComplete="off"
          />
          <button className="primary">
            连接工作区
            <ChevronRight />
          </button>
          {error && <p className="error">{error}</p>}
        </form>
      </div>
    );
  const total = pool.Hits + pool.Misses,
    hit = total ? ((100 * pool.Hits) / total).toFixed(1) + "%" : "—";
  const newBtn = (
    <button
      className="primary"
      disabled={busy}
      onClick={() => create().catch(handle)}
    >
      <Plus />
      新建会话
    </button>
  );
  const recentTable = (
    <Grid
      rows={recent.slice(0, 6)}
      cols={execCols}
      local={false}
      action={(r) => <button onClick={() => show(r)}>详情</button>}
    />
  );
  const resourcesList: Row[] = dash.resources || [];
  return (
    <div className={"app " + (light ? "light" : "")}>
      <aside>
        {brand}
        <small>WORKSPACE</small>
        <nav>
          {pages.map((p, i) => {
            const Icon = icons[i];
            return (
              <button
                key={i}
                className={page === i ? "active" : ""}
                onClick={() => {
                  go(i);
                  next(0);
                  warn("");
                  update([]);
                  reveal("");
                }}
              >
                <Icon />
                {p}
              </button>
            );
          })}
        </nav>
        <button
          onClick={() => {
            active.current?.abort();
            sessionStorage.removeItem("keyAB");
            location.reload();
          }}
        >
          <LogOut />
          断开连接
        </button>
      </aside>
      <main>
        <header>
          <span>工作区</span>
          <ChevronRight />
          {labels[page]}
          <div className="stretch" />
          <button
            title="刷新"
            onClick={() => {
              warn("");
              refresh().catch(handle);
            }}
          >
            <RefreshCw />
          </button>
          <button
            title="切换主题"
            onClick={() => {
              localStorage.themeAB = light ? "dark" : "light";
              theme(!light);
            }}
          >
            {light ? <Moon /> : <Sun />}
          </button>
        </header>
        <section>
          <div className="bar">
            <h1>{pages[page]}</h1>
            {page < 3 && newBtn}
          </div>
          {error && (
            <p className="error" onClick={() => warn("")}>
              {error}
            </p>
          )}
          {!dash.pool ? (
            <p>正在获取工作区状态…</p>
          ) : (
            <>
              {page === 0 && (
                <>
                  <Cards
                    values={{
                      活跃会话: sessions.length,
                      执行中: pool.Running,
                      预热就绪: pool.Ready,
                      今日执行: dash.today,
                      成功率:
                        dash.success == null
                          ? "—"
                          : Number(dash.success.toFixed(1)) + "%",
                      预热命中率: hit,
                    }}
                  />
                  <div className="split">
                    <Graph
                      data={[...recent]
                        .reverse()
                        .map((r) => ({
                          ...r,
                          time: new Date(r.CreatedAt).toLocaleTimeString(),
                        }))}
                      field="duration_ms"
                      title="近期执行延迟 · ms"
                    />
                    <article>
                      <h3>
                        <Server />
                        运行环境
                      </h3>
                      <div className="bar">
                        {Object.entries(dash.health || {}).map(([k, v]) => (
                          <span className="badge" key={k}>
                            {k} · {v ? "正常" : "异常"}
                          </span>
                        ))}
                      </div>
                      <p>
                        容器内存　
                        {resourcesList.length
                          ? mem(
                              resourcesList.reduce(
                                (n, r) => n + (r?.memory || 0),
                                0,
                              ),
                            )
                          : "—"}
                      </p>
                      <p>
                        CPU 累计　
                        {resourcesList.length
                          ? (
                              resourcesList.reduce(
                                (n, r) => n + (r?.cpu_ns || 0),
                                0,
                              ) / 1e9
                            ).toFixed(2) + " s"
                          : "—"}
                      </p>
                      <p>
                        {["p50", "p95", "p99"]
                          .map(
                            (k) =>
                              k.toUpperCase() + " " + (dash[k] ?? "—") + " ms",
                          )
                          .join("　")}
                      </p>
                    </article>
                  </div>
                  <h3>最近执行</h3>
                  {recentTable}
                </>
              )}
              {page === 1 && (
                <div className="studio">
                  <article>
                    <h3>
                      <Layers />
                      Python · {sessions.length}
                    </h3>
                    {!sessions.length && <p>新建会话后即可运行代码</p>}
                    {sessions.map((s) => (
                      <div
                        key={s.ID}
                        className={"session " + (s.ID === sid ? "picked" : "")}
                      >
                        <button
                          disabled={busy}
                          onClick={() => {
                            select(s.ID);
                            stats({});
                          }}
                        >
                          {s.ID.slice(0, 12)} {badge(s.Status)}
                        </button>
                        <small>{date(s.CreatedAt)}</small>
                        <div className="bar">
                          {ttl(s.Expires)}
                          <button
                            title="删除会话"
                            onClick={() => close(s.ID).catch(handle)}
                          >
                            <Trash2 />
                          </button>
                        </div>
                      </div>
                    ))}
                  </article>
                  <div className="work">
                    <article>
                      <div className="bar">
                        <select
                          aria-label="示例"
                          value=""
                          onChange={(e) =>
                            edit(samples[Number(e.target.value)][1])
                          }
                        >
                          <option value="" disabled>
                            Python 示例
                          </option>
                          {samples.map(([s], i) => (
                            <option key={s} value={i}>
                              {s}
                            </option>
                          ))}
                        </select>
                        <div className="stretch" />
                        <small>Ctrl + Enter</small>
                        {busy ? (
                          <button
                            onClick={() =>
                              task
                                ? api(
                                    "executions/" + task + "/cancel",
                                    "POST",
                                  ).catch(handle)
                                : active.current?.abort()
                            }
                          >
                            <Square />
                            停止
                          </button>
                        ) : (
                          <button
                            className="primary"
                            disabled={!selected}
                            onClick={() => run().catch(handle)}
                          >
                            <Play />
                            运行
                          </button>
                        )}
                      </div>
                      <Suspense fallback={<p>加载编辑器…</p>}>
                        <Editor
                          code={code}
                          change={edit}
                          light={light}
                          run={() => run().catch(handle)}
                        />
                      </Suspense>
                    </article>
                    <article>
                      <div className="bar">
                        <h3>
                          <SquareTerminal />
                          终端
                        </h3>
                        {busy && badge(started ? "执行中" : "排队中")}
                        <small>
                          {selected ? mem(resources.memory) : "未选择会话"}
                        </small>
                        <button onClick={() => write({ ...logs, [sid]: "" })}>
                          清空
                        </button>
                      </div>
                      <pre ref={term}>{logs[sid] || "等待运行…"}</pre>
                    </article>
                  </div>
                </div>
              )}
              {page === 2 && (
                <Grid
                  rows={sessions}
                  cols={{
                    会话: (r) => r.ID.slice(0, 14),
                    状态: (r) => badge(r.Status),
                    用户: (r) => r.Owner,
                    运行时: () => "Python",
                    创建: (r) => date(r.CreatedAt),
                    活跃: (r) => date(r.Active),
                    次数: (r) => r.Runs,
                    内存: (r) => dash.session_resources?.[r.ID] ? (dash.session_resources[r.ID].memory / 1048576).toFixed(1)+" MiB" : "—",
                    剩余: (r) => ttl(r.Expires),
                  }}
                  action={(r) => (
                    <div className="bar">
                      <button
                        onClick={() =>
                          api("sessions/" + r.ID)
                            .then(show)
                            .catch(handle)
                        }
                      >
                        详情
                      </button>
                      <button onClick={() => close(r.ID).catch(handle)}>
                        关闭
                      </button>
                    </div>
                  )}
                />
              )}
              {page === 3 && (
                <>
                  <Cards
                    values={{
                      容器总数: pool.Total + " / " + pool.Max,
                      空闲: pool.Ready,
                      创建中: pool.Creating,
                      活跃: pool.Running + pool.Bound,
                      回收中: pool.Destroying,
                      排队: pool.Queued,
                      待重试: pool.Retry,
                      命中率: hit,
                    }}
                  />
                  <Graph
                    data={history}
                    field="idle"
                    title="空闲容器 · 当前页面采样"
                  />
                  <Cards
                    values={{
                      命中: pool.Hits,
                      未命中: pool.Misses,
                      补货毫秒: pool.ReplenishMS,
                      冷启动毫秒: pool.ColdMS,
                      预热认领毫秒: pool.WarmMS,
                    }}
                  />
                  <h3>容器生命周期 · 最近 64 条（管理员）</h3>
                  <Grid
                    rows={[...(dash.changes || [])].reverse()}
                    cols={{
                      时间: (r) => date(r.At),
                      沙箱: (r) => r.Sandbox,
                      原状态: (r) => r.From,
                      新状态: (r) => badge(r.To),
                    }}
                  />
                </>
              )}
              {page === 4 && (
                <>
                  <Grid
                    key={batch}
                    rows={rows}
                    cols={execCols}
                    action={(r) => (
                      <button onClick={() => show(r)}>详情</button>
                    )}
                  />
                  <div className="bar">
                    <button disabled={!batch} onClick={() => next(batch - 1)}>
                      前一批
                    </button>
                    第 {batch + 1} 批
                    <button
                      disabled={rows.length < 100}
                      onClick={() => next(batch + 1)}
                    >
                      后一批
                    </button>
                  </div>
                </>
              )}
              {page === 5 && (
                <>
                  <form
                    className="bar"
                    onSubmit={(e) => {
                      e.preventDefault();
                      const f = new FormData(e.currentTarget);
                      api("api-keys", "POST", {
                        Owner: f.get("owner"),
                        Scope: f.get("scope"),
                        Hours: Number(f.get("hours")),
                      })
                        .then((v) => {
                          reveal(v.key);
                          return refresh();
                        })
                        .catch(handle);
                    }}
                  >
                    <input name="owner" required placeholder="用户 ID" />
                    <select name="scope">
                      <option value="execute">执行权限</option>
                      <option value="read">只读</option>
                    </select>
                    <label>
                      有效小时{" "}
                      <input
                        name="hours"
                        type="number"
                        min="1"
                        defaultValue="24"
                        required
                      />
                    </label>
                    <button className="primary">生成密钥</button>
                  </form>
                  {token && (
                    <article>
                      仅本次显示，请妥善保管<pre>{token}</pre>
                      <div className="bar">
                        <button
                          onClick={() =>
                            navigator.clipboard.writeText(token).catch(handle)
                          }
                        >
                          <Copy />
                          复制
                        </button>
                        <button onClick={() => reveal("")}>隐藏</button>
                      </div>
                    </article>
                  )}
                  <Grid
                    rows={rows}
                    cols={{
                      密钥编号: (r) => r.ID.slice(0, 12),
                      用户: (r) => r.Owner,
                      权限: (r) => r.Scope,
                      到期: (r) => date(r.Expires),
                      最近使用: (r) => date(r.LastUsed),
                    }}
                    action={(r) =>
                      r.Revoked
                        ? "已撤销"
                        : r.ID !== "bootstrap" && (
                            <button
                              onClick={() =>
                                confirm("确认撤销该密钥？") &&
                                api("api-keys/" + r.ID, "DELETE")
                                  .then(refresh)
                                  .catch(handle)
                              }
                            >
                              撤销
                            </button>
                          )
                    }
                  />
                  <div className="bar">
                    <button disabled={!batch} onClick={() => next(batch - 1)}>
                      前一批
                    </button>
                    第 {batch + 1} 批
                    <button
                      disabled={rows.length < 100}
                      onClick={() => next(batch + 1)}
                    >
                      后一批
                    </button>
                  </div>
                </>
              )}
              {page === 6 && (
                <>
                  <Cards
                    values={{
                      版本: dash.version,
                      ...Object.fromEntries(
                        Object.entries(dash.health).map(([k, v]) => [
                          k,
                          v ? "正常" : "异常",
                        ]),
                      ),
                    }}
                  />
                  <article>
                    <h3>资源限制</h3>
                    <pre>{JSON.stringify(dash.limits, null, 2)}</pre>
                    <a href="http://127.0.0.1:19090" target="_blank">
                      Prometheus ↗
                    </a>
                    　
                    <a href="http://127.0.0.1:13000" target="_blank">
                      Grafana ↗
                    </a>
                  </article>
                </>
              )}
            </>
          )}
        </section>
      </main>
      {detail && (
        <div className="overlay" onClick={() => show(null)}>
          <article onClick={(e) => e.stopPropagation()}>
            <div className="bar">
              <h3>详情</h3>
              <button onClick={() => show(null)}>关闭</button>
            </div>
            <pre>{JSON.stringify(detail, null, 2)}</pre>
          </article>
        </div>
      )}
    </div>
  );
}
createRoot(document.getElementById("root")!).render(<App />);
