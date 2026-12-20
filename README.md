# Conflux

**Find out what shipped, what’s still pending, and what to do next.**

Conflux is a CLI for tracking releases across your GitHub projects, publishing new versions and checking what users can install through Homebrew.

[Download Conflux](https://github.com/ch55secake/conflux/releases/latest) · [Try the examples](examples) · [Migrate a project](docs/migration.md) · [CLI guide](docs/usage.md)

## See your releases

Install with Homebrew on macOS or Linux, then sign in with the GitHub CLI:

```sh
brew install ch55secake/tap/conflux
gh auth login
conflux
```

Run `conflux` from any directory to see the latest stable release for each Conflux project in your GitHub account and organizations. No local checkout or project list is required.

```console
$ conflux
  ◆ conflux releases  GitHub · newest first

REPOSITORY              TAG      PUBLISHED (UTC)   AGE  DURATION  RELEASE RUN
ch55secake/conflux      v1.0.4   2026-12-20 00:51  22m  2m57s     ✓ Success
ch55secake/evanescent   v0.9.0   2026-12-19 22:21  2h   39m58s    ✓ Success
ch55secake/tachyon      v1.4.0   2026-12-19 22:12  3h   3m30s     ✓ Success
```

Use `conflux releases --owner my-org` to narrow the list, `conflux --json` for timestamps and links, or `conflux --help` for all commands. See [release discovery](docs/usage.md#release-overview) and [other installation options](docs/usage.md#installation).

## Did the release reach Homebrew?

Here’s a real release where GitHub was ahead of the tap:

```console
$ conflux plan --config examples/caelum/conflux.toml
  ◆ conflux plan  caelurium/caelum

  ✓ GitHub      v0.1.318  published  ·  34b890c6
  ✓ Assets      5/5  checksums match GitHub
  ! Homebrew    v0.1.310  update pending
    • PR #319   v0.1.318 · https://github.com/ch55secake/homebrew-tap/pull/319

  → Wait for Homebrew PR #319 to merge  5.4s
```

**Why wait?** [PR #319](https://github.com/ch55secake/homebrew-tap/pull/319) already contained the matching CLI formula and desktop cask. The release was ready. Only the tap PR needed review and merge.

| What Conflux finds | What to do |
| --- | --- |
| The tap matches the release, including checksums | Nothing. Distribution is current. |
| Homebrew is behind and no PR exists | Preview a tap update using the published files. |
| A newer version has shipped | Leave the older release alone. |
| An archive is missing or a digest disagrees | Stop and inspect the release before distributing it. |
| GitHub is unavailable or the evidence changed mid-check | Refresh. Missing information is reported as unknown. |

## Inspect a project

`conflux status` shows the detailed release report in a directory with `conflux.toml`. Elsewhere it shows the release overview.

Try Nova’s live release using the example configuration:

```sh
gh repo clone ch55secake/conflux
cd conflux
conflux status --config examples/nova/conflux.toml
conflux plan --config examples/nova/conflux.toml --tag v1.0.29
conflux verify --config examples/nova/conflux.toml
```

The three Conflux commands are read-only. `status` compares GitHub’s digests with the checksum file and the tap. `plan` recommends a next step for the selected version. `verify` downloads every release asset and hashes the bytes.

## Check several projects at once

```console
$ conflux status examples/nova examples/helios examples/caelum
REPOSITORY         GITHUB    ASSETS      HOMEBREW  NEXT
ch55secake/nova    v1.0.31   consistent  v1.0.31   ✓ No action needed
ch55secake/helios  v0.1.9    consistent  v0.1.9    ✓ No action needed
caelurium/caelum   v0.1.327  consistent  v0.1.326  → Wait for Homebrew PR #331 to merge
```

Pass `--json` before the paths for scripts, or set `CONFLUX_PROJECTS` and run `conflux status --all` to reuse a [saved list](docs/usage.md#check-several-projects).

## Bring your own project

Start alongside your current release workflow. In a Go, Rust or Swift project, check the suggested archive names and targets before saving the configuration:

```sh
conflux init --dry-run   # Inspect the suggested configuration
conflux init             # Create conflux.toml without overwriting an existing file
conflux plan             # Compare the contract with the latest stable release
```

When you’re ready to [publish with Conflux](docs/usage.md#release-and-resume), add your build, package and verification commands to `conflux.toml`. Conflux records each stage, checks the uploaded draft and publishes only after the files match. A retry can resume from the saved manifest.

**Already published?** If you’ve configured Homebrew, substitute your own tag to preview a repair:

```sh
conflux recover --tag v1.0.29 --only homebrew --dry-run
```

See the [migration cookbook](docs/migration.md) for [Nova](examples/nova/conflux.toml), [Helios](examples/helios/conflux.toml), [Izanami](examples/izanami/conflux.toml), [Caelum](examples/caelum/conflux.toml) and [Tachyon](examples/tachyon/conflux.toml).
