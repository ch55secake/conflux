# Migrating existing releases

Start in a Conflux checkout with the CLI on `PATH`. These requests use `gh` read access. `plan` does not create tags or update the tap.

```sh
for project in nova helios izanami caelum tachyon; do
  conflux plan --config "examples/$project/conflux.toml" --json
done
conflux recover --tag v1.0.29 --only homebrew --dry-run --config examples/nova/conflux.toml
```

Compare the proposed inventory to a known release. A superseded version should require no change. Resolve missing metadata or checksum discrepancies before cutover. Copy the reviewed contract into a disposable checkout of the target repository. `conflux init --dry-run` can suggest a starting point for other projects. Confirm names and targets manually, particularly for projects with multiple deliverables.

## Matching the existing packages

* **Nova:** see the [Nova migration PR](https://github.com/ch55secake/nova/pull/68) for a complete Go example. Run `make workers` in the build stage, then `conflux package go --binary nova --main ./cmd/nova` with GoReleaser on `PATH`. This disables CGO and sets `main.version`. Compare the four archives and tagged Boat resource. Keep the tap's installation tests and its existing rolling branch.
* **Helios:** build `build/Helios.app` with the tagged Swift scripts on Apple Silicon. Use `conflux package swift --binary Helios`. Set `CONFLUX_SIGN_IDENTITY` and `CONFLUX_NOTARY_PROFILE` only when using a Developer ID and a Keychain profile. Otherwise use ad-hoc signing.
* **Izanami:** on each native worker use `conflux package rust --binary izanami --target linux/amd64`, substituting the matching target from the contract. Combine the four output archives in `dist` before `conflux package aggregate`. No tap is required.
* **Caelum:** retain native macOS and Linux packaging scripts and CI smoke tests. Aggregate the CLI, DMG and both AppImages. When recovering older tags, Conflux reads layout markers at the pinned commit. Let outstanding version-specific tap PRs finish before adopting `automation/caelum` for the formula and cask together.
* **Tachyon:** preserve the root Go executable, `gh` dependency and release version injection. Use `conflux package go --binary tachyon`. Keep Release Please as the only version authority until the switch. For new repositories, run `tachyon init --go` before adding a reviewed Conflux contract.

## Cutover and recovery

The examples describe observation. Add trusted `[release]` build, package and verify command arrays before local execution. Package commands read `RELEASE_TAG` from their stage. Start with `conflux release --latest 1.0.0` as a preview. Use a fresh manifest and asset directory per release.

For a staged Actions migration, call `.github/workflows/conflux.yml` pinned to an approved commit with `conflux_sha`, an existing `tag` matching the caller commit and `conflux_read` for the private checkout. Leave `publish` false and compare the handoff with the current pipeline. Drain queued jobs and disable the old publisher **before** enabling publication. The reusable workflow needs a pre-existing lightweight tag. A retry can supply `resume_run` to restore the previous artifact.

Keep one distribution writer. For failed local stages use `conflux recover --tag v1.0.1 --apply --manifest release.json` in the original checkout. For distribution-only failures, preview the same published tag with `--only homebrew --dry-run`. Never rerun automatic version selection to repair a tap. If reverting the migration, disable the new writer first and reuse the existing version and bytes.

After cutover, an isolated disposable Homebrew worker can replace `--dry-run` with `--apply --tap-checkout DIR`. Use a clean tap clone at `origin/main` registered with Homebrew, Git author identity, push access and `gh` PR write access. This runs package installation and tests in that worker. Conflux updates only a marked PR with a matching head, using a Git lease. Review and merge separately. If branch creation succeeds but PR submission fails, inspect the reported commit and reconcile the orphan manually before retrying.
