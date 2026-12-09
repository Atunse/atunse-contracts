BUF ?= buf
export BUF

.PHONY: lint breaking generate test

lint:
	python scripts/check-format.py
	$(BUF) lint

breaking:
	python scripts/check-breaking.py

generate:
	$(BUF) generate

test:
	$(BUF) build
	uv sync --directory gen/python --locked
	uv run --directory gen/python --locked python ../../scripts/check-fixtures.py
	cd gen/go && go test ./...
	cd gen/ts && pnpm install --frozen-lockfile && pnpm exec tsc --noEmit
