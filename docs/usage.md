# Using Conflux

## Installation

With Homebrew on macOS or Linux:

```sh
brew install ch55secake/tap/conflux
gh auth login
```

### Download an archive

The [latest release](https://github.com/ch55secake/conflux/releases/latest) includes four archives: `darwin` for macOS or `linux`, each for `amd64` (Intel or AMD) and `arm64` (including Apple Silicon).

With the [GitHub CLI](https://cli.github.com/) installed and authenticated, download and verify the archive for your machine:

```sh
(
  set -eu
  work=$(mktemp -d)
  trap 'rm -rf "$work"' EXIT
  cd "$work"
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  case "$(uname -m)" in
    arm64|aarch64) arch=arm64 ;;
    x86_64) arch=amd64 ;;
    *) echo "Unsupported architecture" >&2; exit 1 ;;
  esac
  gh release download -R ch55secake/conflux \
    -p "conflux_*_${os}_${arch}.tar.gz" -p checksums.txt
  shasum -a 256 conflux_*.tar.gz > actual
  grep -Fx -f actual checksums.txt
  mkdir -p "$HOME/.local/bin"
  tar -xzf ./*.tar.gz -C "$HOME/.local/bin" conflux
)
export PATH="$HOME/.local/bin:$PATH"
conflux --version
```

Add the `export` line to your shell profile if `~/.local/bin` isn’t already on `PATH`.

To build from source with Go 1.26.5 or newer, run `go build -o bin/conflux .` at the repository root. Use `gh auth status` to check access to the source and tap.

## Release overview

Run `conflux` or `conflux releases` anywhere. The overview uses your authenticated `gh` account to read non-archived GitHub repositories you own or collaborate on and the repositories visible in your organizations. It looks for a root `conflux.toml` naming the repository or a default-branch Actions workflow that calls the Conflux action, reusable workflow or release CLI.

```sh
conflux
conflux releases --owner my-org
conflux --json | jq '.[] | {Repository, Tag, PublishedAt, ReleaseURL, run: .Workflow.URL}'
```

Each row shows the latest stable GitHub release, newest first. Narrow terminals show age instead of the full UTC date. Duration is elapsed time from creation to completion of the matching Actions run, including queue time. Conflux matches the workflow at the tag and the publication time against runs on that commit, or its parent when explicitly identified by a `Release source:` trailer. Newer activity on the default branch is separate from the published tag.

`No workflow` means the tag has no recognized Conflux workflow, for example a release before migration. `No match` means no corresponding run was found. `No release` means the project has no stable release yet. Use `verify` to check the actual downloads.

`--json` returns an array with full timestamps, release URLs, commit IDs and available workflow details. If a lookup fails, Conflux reports the error on stderr and exits with 1, retaining any results from other repositories.

## Inspect and plan

Run `conflux --help` for the command list and `conflux help status` or `conflux status --help` for command flags. Help and results go to stdout. Invocation errors go to stderr.

`status` uses `conflux.toml` in the working directory and falls back to the release overview if the file is absent. An explicit `--config` or `--tag` always selects project mode. With no `--tag`, the reader selects GitHub’s latest stable release. Use an explicit tag to investigate an earlier release.

```sh
conflux status
conflux plan --tag v1.0.29 --json
conflux verify --tag v1.0.29
conflux history --stage verify --json releases/*.json
```

`consistent` means the checksum file agrees with the expected asset inventory and GitHub digests. `verified` means the downloaded bytes also match. `status`, `plan` and `verify` exit with 1 for blocked decisions or output failures and 2 for invocation or configuration errors.

`verify` shows each file and its SHA-256 prefix after checking the full digest. Use `--json` for full digests and stable status fields. Human-readable output uses color in terminals and GitHub Actions. Set `NO_COLOR=1` to disable color or `CLICOLOR_FORCE=1` to enable it in other logs.

## Check several projects

Pass directories containing `conflux.toml` or paths to individual configuration files. Put flags before the paths. For a saved list, set `CONFLUX_PROJECTS` to colon-separated paths on macOS or Linux.

```sh
conflux status examples/nova examples/helios/conflux.toml
export CONFLUX_PROJECTS=examples/nova:examples/helios:examples/caelum
conflux status --all
conflux status --all --json | jq '.[] | {Repository, action: .Report.Action}'
```

The table and JSON array follow the requested order. If any release is blocked, Conflux prints all results and exits with 1. Only `--all` reads `CONFLUX_PROJECTS`. `conflux status --json` still returns a single object for the current project.

Use `conflux history` to read `release.json` or pass manifest paths explicitly, for example `conflux history releases/*.json`. `propose`, `coordinate` and `rollback` print summaries in a terminal and JSON when piped or redirected. Use `--json` to request JSON in a terminal too.

## Release and resume

For a reviewed version bump, run `conflux propose --repo owner/project` in a full checkout. Add `--cargo` for a root Cargo package. See [release pull requests](migration.md#release-pull-requests) to automate the proposal, changelog and publication on GitHub.

Set `[release]` keys `build`, `package` and `verify` to arrays of command arguments. Scripts receive `RELEASE_TAG` and `RELEASE_COMMIT`. The [Conflux contract](../conflux.toml) is a working example.

```sh
conflux release                         # Preview the next version
conflux release --apply                 # Create a local tag and run through verification
conflux recover --tag v1.0.1 --apply    # Resume that tag from release.json
```

Keep one manifest per version. Use `--manifest` to select its path and `--assets` for the output directory (default `dist`). Keep the manifest outside the asset directory. Add `--github` for publication with `GH_TOKEN` and a remote lightweight tag at the pinned commit.

In a terminal, release progress appears on stdout. When you capture `conflux release` in a script, stdout contains the repository, tag and full commit on one line and progress goes to stderr. A retry marks completed stages with `↷` and runs only the remaining work.

For a schema-1 manifest with known output hashes, run individual stages in a disposable checkout: `conflux stage prepare`, `conflux stage build -- make build`, `conflux stage package -- make package`, then `conflux stage verify`. Preparation creates a local tag and recovery ref.

### Version and execution settings

- The default patch policy uses the highest stable Git tag reachable from `HEAD`. `--latest` supplies a floor in a shallow checkout. For Cargo, set `cargo.members = ["cli", "core"]` at the top level. Preview the workspace and lockfile edits and commit them before releasing. A deliberately higher workspace version takes precedence.
- `release.executor` selects `local` (default), `nova`, or `actions` inside a GitHub Actions job. Configure Nova artifact retrieval for commands whose output is needed later. Retries use the recorded executor.
- To batch tap updates, set `quiet_period = "10m"` and `maximum_delay = "30m"` under `[homebrew]`. Plans wait until the quiet period ends or the oldest pending stable release reaches the cap.

### CI telemetry

Conflux can send best-effort release spans to Resonance from trusted GitHub Actions jobs. It is disabled unless the job sets `CONFLUX_RESONANCE_PROJECT` to the registered project alias (for example `nova`) and grants `id-token: write`. Only `push` to `refs/heads/main` and `workflow_dispatch` on `refs/heads/main` are accepted. For `ch55secake/vela` and `caelurium/caelum`, strict `vX.Y.Z` tag `push` and `workflow_dispatch` runs are also accepted. Pull requests and other events or refs are ignored even if the variable is set.

`conflux release --version VERSION --apply` reports its `package` stage, `conflux stage publish --github` and `conflux publish --apply` report `publish`, and applied promotions (`conflux release --promote ... --apply` or `conflux package oci --tag ... --apply`) report `promote`. The composite action uses `conflux publish --apply`; previews without `--apply` never emit, and failures emit a failure outcome. Conflux requests a GitHub Actions OIDC token for the exact audience `https://ingest.caelurium.dev/github/v1/traces` using the runner's `ACTIONS_ID_TOKEN_REQUEST_URL` and `ACTIONS_ID_TOKEN_REQUEST_TOKEN`, then POSTs OTLP/HTTP protobuf spans to the same URL with service `conflux`.

Spans share an opaque `task`, `release` and trace ID derived from `GITHUB_REPOSITORY_ID`, `GITHUB_RUN_ID` and `GITHUB_RUN_ATTEMPT`; each stage has a distinct span ID. The project alias, task, release and outcome are always sent; `resonance.commit` is included only when the release commit equals `GITHUB_SHA`.

An opted-in stage starts one local worker alongside the release work. At
completion the CLI writes the stage result to a private pipe and returns
without waiting for OIDC or the upload. Only the worker makes those requests,
with a shared five-second deadline and no redirects or retries. It does not
inherit `GH_TOKEN` or keep the step's output streams open. A failed handoff,
network failure or runner cleanup can lose a span without changing the
release exit status.

```yaml
permissions:
  contents: read
  id-token: write
env:
  CONFLUX_RESONANCE_PROJECT: nova
```

Keep the alias and `id-token: write` off pull request jobs. Conflux's own
trusted release job opts in with `CONFLUX_RESONANCE_PROJECT=conflux`.
`handed off` on stderr only confirms the local handoff. On runners with
`RUNNER_TEMP`, workers write a single result line to a private
`conflux-delivery-*.log` file there. The existing verification step in
Conflux's own release job prints any available `Resonance accepted` receipts
with a short release reference. A missing receipt is inconclusive.

Each opted-in span POST can carry one `X-Resonance-Health` header (compact
ASCII JSON, version 1, at most 512 bytes). `since_ms` and `at_ms` are Unix
milliseconds immediately before attribute preparation and after protobuf
encoding. With one observation per stage (`samples: 1`), `p95_us` is that
elapsed time in whole microseconds. `bytes` counts the protobuf body alone.
The measurement excludes OIDC, header construction and network time. Conflux
has no queue or retries and cannot know the upload result in advance, so it
omits `depth`, `dropped` and `errors`. No extra requests or setup are needed.

For distribution-only repairs, follow [cutover and recovery](migration.md#cutover-and-recovery). Use the published tag, even if a tap dispatch failed.
