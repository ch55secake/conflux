# Conflux

Inspect releases and plan Homebrew reconciliation without a server. Requires Go 1.26 and `gh` with read access to the source and tap.

See the [migration cookbook](docs/migration.md) for Nova, Helios, Izanami, Caelum and Tachyon.

Conflux publishes a [GitHub release](https://github.com/ch55secake/conflux/releases) after CI passes on `main`. Download the archive for your OS and architecture, check its SHA-256 against `checksums.txt`, then run `conflux --version`. The first version is `1.0.0`; subsequent releases increment the patch version. Re-running a tagged release reuses its version and verifies existing published bytes.

Run `conflux` in an interactive terminal for the dashboard. Set `CONFLUX_PROJECTS` to a path list of checkout directories or config files, e.g. `CONFLUX_PROJECTS=examples/nova:examples/caelum conflux`. Use ↑/↓ or j/k to select, r to refresh and q to quit. Explicit commands, pipes and CI skip the dashboard.

Tab cycles through overview, stages, assets, history and diagnostics. Page Up/Down scrolls. Local history reads `release.json` and `releases/*.json` beside each configuration.

Press v to verify release bytes, b to preview Homebrew recovery, L to prepare a local patch release or R to resume local stages. Review the repository, commit, tag and scope; press y to confirm or Esc to cancel. Local release actions require a matching origin and push permission. The dashboard records operations in the user configuration directory under `conflux/actions.jsonl`. Publication remains an explicit CLI operation.

```sh
go build -o bin/conflux .
./bin/conflux status --config examples/nova/conflux.toml
./bin/conflux verify --config examples/nova/conflux.toml
./bin/conflux plan --config examples/nova/conflux.toml --tag v1.0.29 --json
./bin/conflux recover --config examples/nova/conflux.toml --tag v1.0.29 --only homebrew --dry-run
```

All commands read fresh GitHub evidence. `consistent` compares the manifest with GitHub digests; `verify` also streams and hashes every pinned release asset. The initial formula reader targets Nova's literal URLs and rolling branch. Exit 1 means blocked or output failure; exit 2 indicates invocation or configuration errors.

Omit `--config` to use `conflux.toml` in the working directory.
Run `conflux init --dry-run` to discover a starter contract. Remove `--dry-run` to create it. `conflux history --stage verify --json releases/*.json` reads local records newest first.

For batched tap updates, set `quiet_period = "10m"` and `maximum_delay = "30m"` under `[homebrew]`. Plans wait until the quiet period ends or the oldest pending stable release reaches the cap.

`release.executor` selects `local` (default), `nova`, or `actions` inside a GitHub Actions job. Configure Nova artifact retrieval for each command that produces files needed by later stages. A retry uses the recorded executor.

The default patch policy uses the highest reachable stable Git tag. `--latest` supplies a floor for shallow checkouts. For Cargo workspaces set `cargo.members = ["cli", "core"]` at the top level. Preview proposed workspace and lockfile edits, commit them, then release from the clean source. A deliberately higher workspace version takes precedence over the patch policy.

For a prepared schema-1 manifest with known output hashes, run `conflux stage prepare --manifest release.json` in a disposable checkout. This creates a local tag and recovery ref. Then use `conflux stage build -- make build`, `conflux stage package -- make package` and `conflux stage verify`. Scripts receive `RELEASE_TAG` and `RELEASE_COMMIT`; `--assets` defaults to `dist`. Keep the manifest outside that directory.

Set `[release]` keys `build`, `package` and `verify` to command arrays. `conflux release --latest 1.0.3` previews the patch version. Add `--apply` to run local stages. Use one `--manifest` path per version; `conflux recover --tag v1.0.4 --apply` resumes from that record. Add `--github` only for publication with `GH_TOKEN` and an existing remote lightweight tag at the pinned commit.
