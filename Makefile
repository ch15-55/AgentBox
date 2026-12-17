PYTHON ?= python
.PHONY: help setup dev build build-runner up down test test-race test-integration lint fmt benchmark migrate demo verify
help:
	@echo "setup | dev | build | build-runner | up | down | test | test-race | test-integration | lint | fmt | benchmark | migrate | demo | verify | coverage | soak | campaign"
setup:
	$(PYTHON) scripts/setup.py
	go mod download
	cd web && npm ci
dev: setup build-runner
	docker compose up -d --wait mysql redis
	cd web && npm run build
	go build -o .tools/api.exe .
	$(PYTHON) scripts/local.py
build:
	go build ./...
	cd web && npm run build
build-runner:
	docker build -t agentbox-runner:local runner
up: build-runner
	$(PYTHON) scripts/setup.py
	docker compose up -d --build
down:
	docker compose --profile monitor down
test:
	go test ./...
	$(PYTHON) tests/runner_test.py
test-race:
	go test -race ./...
test-integration:
	$(PYTHON) tests/integration.py
	$(PYTHON) scripts/coverage.py
lint:
	go vet ./...
	golangci-lint run
fmt:
	go fmt ./...
benchmark:
	$(PYTHON) benchmarks/scripts/run.py BCDEFG
migrate:
	docker compose run --rm api migrate
demo:
	$(PYTHON) examples/demo.py
verify: build test test-race lint

.PHONY: coverage soak campaign
coverage:
	$(PYTHON) scripts/coverage.py
soak:
	docker build -t agentbox-review:local .
	$(PYTHON) benchmarks/scripts/campaign.py soak
campaign:
	docker build -t agentbox-review:local .
	$(PYTHON) benchmarks/scripts/campaign.py all
