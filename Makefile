.PHONY: all build up down test test-go test-py lint sim evals clean

all: build

build:
	@echo "==> Building EconoSim binaries..."
	mkdir -p bin
	go build -o bin/sim-api ./cmd/api
	go build -o bin/sim ./cmd/sim

up:
	@echo "==> Starting EconoSim services via Docker Compose..."
	docker compose up -d

down:
	@echo "==> Stopping EconoSim services..."
	docker compose down

test: test-go test-py

test-go:
	@echo "==> Running Go unit and integration tests with race detector..."
	go test -race -v ./...

test-py:
	@echo "==> Running Python analytics tests..."
	@if [ -d "analytics/.venv" ]; then \
		./analytics/.venv/bin/pytest -v analytics/tests; \
	elif command -v uv >/dev/null 2>&1; then \
		cd analytics && uv run pytest -v tests; \
	else \
		python3 -m unittest discover -s analytics/tests; \
	fi

lint:
	@echo "==> Linting Go code..."
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run; else go vet ./...; fi
	@echo "==> Linting Python code..."
	@if [ -d "analytics/.venv" ]; then \
		./analytics/.venv/bin/ruff check analytics; \
	elif command -v ruff >/dev/null 2>&1; then \
		ruff check analytics; \
	fi

sim: build
	@echo "==> Running local simulation CLI..."
	./bin/sim --config configs/economy.default.yaml --archetypes configs/archetypes.yaml --seed 42 --days 30 --players 500

evals:
	@echo "==> Running detector and advisor evaluations..."
	@if [ -d "analytics/.venv" ]; then \
		./analytics/.venv/bin/python evals/run_evals.py; \
	elif command -v uv >/dev/null 2>&1; then \
		cd analytics && uv run python ../evals/run_evals.py; \
	else \
		python3 evals/run_evals.py; \
	fi

clean:
	rm -rf bin/
