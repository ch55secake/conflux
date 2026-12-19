# Conflux

Inspect releases and plan Homebrew reconciliation without a server. Requires Go 1.26 and `gh` with read access to the source and tap.

```sh
go build -o bin/conflux .
./bin/conflux status --config examples/nova/conflux.toml
./bin/conflux verify --config examples/nova/conflux.toml
./bin/conflux plan --config examples/nova/conflux.toml --tag v1.0.29 --json
./bin/conflux recover --config examples/nova/conflux.toml --tag v1.0.29 --only homebrew --dry-run
```

All commands read fresh GitHub evidence. `consistent` compares the manifest with GitHub digests; `verify` also streams and hashes every pinned release asset. The initial formula reader targets Nova's literal URLs and rolling branch. Exit 1 means blocked or output failure; exit 2 indicates invocation or configuration errors.

Omit `--config` to use `conflux.toml` in the working directory.

For batched tap updates, set `quiet_period = "10m"` and `maximum_delay = "30m"` under `[homebrew]`. Plans wait until the quiet period ends or the oldest pending stable release reaches the cap.
