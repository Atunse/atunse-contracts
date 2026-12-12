# Go in-memory contract fakes

The Go module uses the generated contracts module through a local `replace`
directive. Run `go test ./...` from this directory, or use `make test` from the
repository root. The fakes implement generated Connect service-handler interfaces
and must remain deterministic, tenant-scoped, and free of live network or provider
calls.
