# AgentBox
Stateful Python execution for local AI agent experiments. One Linux container per session preserves imports, variables and files. No language model credentials are required. [中文](README.md)

![Live console](docs/screenshots/playground.png)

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

## Design
```mermaid
flowchart LR
 Client --> API[Go HTTP + SSE]
 API --> MySQL
 API --> Redis
 API --> Pool --> FIFO --> Attach --> Python
```
The pool reserves capacity before creation. Ready containers bind once. Bound sessions serialize requests and return to Bound after ordinary exceptions. A timeout or running cancellation destroys the container. Restart discards state. The default configuration caps CPU at 0.5 cores, memory at 256 MiB and work storage at 64 MiB. See [configuration](configs/config.example.yaml) and [lifecycle](docs/session-lifecycle.md).

Use go test ./..., go vet ./..., go test -race ./... and python tests/integration.py on a development instance. The Go control plane lives at the repository root, with runner, web, tests and benchmarks in separate folders. Enable monitoring with docker compose --profile monitor up -d. Stop with docker compose --profile monitor down.

On Windows 11 / i7-14700HX / Docker 29.9.2, [300 cold and 300 warm requests](benchmarks/reports/review.md) showed median session creation times of 218.37 and 6.66 ms. Two idle containers consumed 20.32–20.72 MiB combined. The initial mixed run had three rate-limited deletion requests. All 135 repeats passed with a new inter-batch cooldown. The [60.62-minute soak](benchmarks/reports/stability.md) completed 2,400 cycles without failures. Results apply to this development workload only.

Native Windows race tests passed 10 runs in all three packages. The instrumented integration run covered 882/1038 Go statements (84.97%). See [evidence](docs/evidence/windows-coverage.txt).

Use a trusted local machine only. The controller has privileged Docker socket access. Docker shares the host kernel. Do not expose this service to arbitrary public workloads. Planned work includes longer soak tests, durable audit recovery and stronger isolation.
