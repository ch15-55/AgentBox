# AgentBox
Stateful Python execution for local AI agent experiments. One Linux container per session preserves imports, variables and files. No language model credentials are required. [中文](README.md)

[Quick start](docs/quick-start.md) · [HTTP API](docs/api.md) · [Benchmark report](benchmarks/reports/review.md) · [Raw data](benchmarks/raw)

## What does prewarming save?

The pool starts Python before a request arrives. A container becomes available only after the interpreter completes its handshake. Each container serves one session and is discarded afterwards.

| Local benchmark | Cold | Warm |
| --- | ---: | ---: |
| Session creation P50 | 218.37 ms | **6.66 ms** |
| Session creation P99 | 251.97 ms | **9.81 ms** |
| Creation through first completed execution P50 | 228.27 ms | **20.32 ms** |

A single client ran 600 cycles in six blocks of 100 (ABBAAB). All 300 warm requests found an idle container. Two idle containers used 20.32–20.72 MiB combined. First execution alone took 9.30 ms cold and 13.37 ms warm at the median. The savings came from avoiding startup on the request path.

A [60.62-minute soak](benchmarks/reports/stability.md) completed 2,400 create–execute–delete cycles without failures. In a separate three-client test, 3 of 90 deletes hit HTTP 429. All 135 follow-up cycles passed with a three-second pause between batches and bounded cleanup retries. The server limits stayed unchanged.

Measured locally on Windows 11, i7-14700HX, Docker Desktop 29.9.2 and Go 1.25.5.

## Start
Use Docker with Linux containers, Compose v2 and Python 3.11+.
```sh
python scripts/setup.py
docker build -t agentbox-runner:local runner
docker compose up -d --build
curl -fsS http://127.0.0.1:18080/readyz
python examples/demo.py
```
Open [the console](http://127.0.0.1:18080) with ADMIN_KEY generated in .env. The demo creates a session, defines x and streams 150 in a second request. See [curl](docs/api.md), [Python](examples/client.py) and [Go](examples/client.go). The optional agent uses LLM_BASE_URL, LLM_API_KEY and LLM_MODEL. It may send results externally and incur charges.

![Live console](docs/screenshots/playground.png)

## Design
```mermaid
flowchart LR
 Client --> API[Go HTTP + SSE]
 API --> MySQL
 API --> Redis
 API --> Pool --> FIFO --> Attach --> Python
```
[The pool](pool.go#L91) reserves capacity before creation. Ready containers bind once. [Bound sessions](execution.go#L120) serialize requests and return to Bound after ordinary exceptions. A timeout or running cancellation destroys the container. Restart discards state. The default configuration caps CPU at 0.5 cores, memory at 256 MiB and work storage at 64 MiB. See [configuration](configs/config.example.yaml) and [lifecycle](docs/session-lifecycle.md).

Use go test ./..., go vet ./..., go test -race ./... and python tests/integration.py on a development instance. The Go control plane lives at the repository root, with runner, web, tests and benchmarks in separate folders. Enable monitoring with docker compose --profile monitor up -d. Stop with docker compose --profile monitor down.

Native Windows race tests passed 10 runs in all three packages. The instrumented integration run covered 882/1038 Go statements (84.97%). See [evidence](docs/evidence/windows-coverage.txt).

Use a trusted local machine only. The controller has privileged Docker socket access. Docker shares the host kernel. Do not expose this service to arbitrary public workloads. Planned work includes longer soak tests, durable audit recovery and stronger isolation.
