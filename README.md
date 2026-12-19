# Conflux

Inspect releases and plan Homebrew reconciliation without a server. Requires Go 1.26 and `gh` with read access to the source and tap.

```sh
go run ./cmd/conflux status --config examples/nova/conflux.toml
go run ./cmd/conflux plan --config examples/nova/conflux.toml --tag v1.0.29 --json
```

Both commands read fresh GitHub evidence. `consistent` compares the manifest with GitHub digests; it does not certify archive bytes. The initial formula reader targets Nova's literal URLs and rolling branch. Exit 1 means blocked or output failure; exit 2 indicates invocation or configuration errors.

Run `go test ./...` offline or `go test ./internal/observe -live` for Nova.
