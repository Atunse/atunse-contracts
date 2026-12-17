BUF ?= buf
export BUF

.PHONY: lint breaking generate generate-ts test codegen-openapi contract-test

lint:
	python scripts/check-format.py
	$(BUF) lint

breaking:
	python scripts/check-breaking.py

generate:
	$(BUF) generate

generate-ts:
	cd gen/ts && pnpm install --frozen-lockfile && pnpm run codegen:openapi

codegen-openapi:
	cd gen/ts && pnpm install --frozen-lockfile && pnpm run codegen:openapi

test:
	$(BUF) build
	uv sync --directory gen/python --locked
	uv run --directory gen/python --locked python ../../scripts/check-fixtures.py
	uv build --directory gen/python
	uv sync --directory testdata/consumers/python --locked
	uv run --directory testdata/consumers/python --locked python -m unittest -v
	cd gen/go && go test ./...
	cd testdata/consumers/go && go test ./...
	cd fakes/go && go test ./...
	cd gen/ts && pnpm install --frozen-lockfile && pnpm exec tsc --noEmit && pnpm run build && pnpm run pack:check
	cd testdata/consumers/typescript && pnpm install --frozen-lockfile && pnpm exec tsc --noEmit

contract-test:
	cd gen/ts && pnpm install --frozen-lockfile && pnpm run test:staging
