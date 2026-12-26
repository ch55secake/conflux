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
* **Tachyon:** preserve the root Go executable, `gh` dependency and release version injection. Use Conflux release proposals and pass the approved tag to the Go workflow.

## Release pull requests

Run `conflux propose --repo owner/project` from a full checkout with tags. Add `--cargo` for a single root Cargo package. Use `--json` for a plan with `none`, `propose` or `publish` in `action`. `--write` updates the proposed `CHANGELOG.md` and, for Cargo, the manifest and any checked-in lockfile. It never pushes.

Changes since the highest reachable stable `vX.Y.Z` tag determine the next version. `fix`, `perf`, `revert` and `chore(deps)` bump the patch, `feat` bumps the minor, and `!` or a `BREAKING CHANGE:` footer bumps the major (minor before 1.0). Merge messages and CI-only changes do not trigger releases. The first release uses the Cargo package version or `1.0.0`.

Call the [proposal workflow](../.github/workflows/propose.yml) on default-branch pushes after CI with `contents: write` and `pull-requests: write`. Set `cargo: true` for Cargo. Supply `secrets.token` if Actions cannot create PRs or you need automatic PR checks. Retire the old release bot and close its pending proposals before switching.

Conflux maintains one `automation/conflux-release` PR. **The triggering SHA may
not be the release SHA.** Choose the publication mode below. Pin the reusable
workflows to the same full Conflux revision in place of `CONFLUX_SHA`.

### Source releases (including Go modules)

For a library distributed from its Git tag, replace the separate `gh release
create` job with `publication: source`. Keep your existing CI dependency and
token. Add `cargo: true` under `with` for a root Cargo package.

```yaml
name: release
on:
  push:
    branches: [main]
  workflow_dispatch:
permissions:
  contents: read
jobs:
  check:
    uses: ./.github/workflows/ci.yml
  release:
    needs: check
    permissions:
      contents: write
      pull-requests: write
    uses: ch55secake/conflux/.github/workflows/propose.yml@CONFLUX_SHA
    with:
      publication: source
    secrets:
      token: ${{ secrets.CONFLUX_TOKEN }}
```

Every surviving run checks out the current default branch with full history.
Conflux looks for the first changelog change after the latest **published**
stable tag, verifies the merged same-repository release PR and recomputes its
metadata in a separate checkout of the merge commit. It creates a lightweight
tag at that commit, verifies the ref, and publishes a source-only GitHub release
with generated notes. It then fetches the branch again and opens or refreshes
the proposal for any later changes. No second push or tag-triggered run is
required. Obsolete ordinary proposals are discarded before opening a PR.

### External packaging and publication

Use `publication: handoff` when a separate job must build, sign or upload
assets. It **reserves the tag before packaging**, so run prerequisite checks
before calling it. A new tag is lightweight. Do not use this mode if the
publisher must create its own signed or annotated tag. Keep tag-triggered
publishers separate from this flow.

1. Serialize the **entire caller workflow**, including publication and resume,
   with `concurrency: {group: release-main, cancel-in-progress: false}`. Use a
   distinct group from Conflux's job locks. Pending runs may be replaced;
   each surviving run rediscovers any unfinished release from Git and GitHub.
2. Call `propose.yml` as `version` with `publication: handoff`. Gate the
   publisher with `if: needs.version.outputs.tag != ''`. Pass **both**
   `tag: ${{ needs.version.outputs.tag }}` and
   `commit: ${{ needs.version.outputs.commit }}` to `go.yml` with
   `changelog: true`, or check out that commit explicitly for a native build.
   Pass the same pair to the composite action with `changelog: 'true'`,
   `publish: 'true'` and no `create-tag`. Never substitute `github.sha`.
3. Add a job with `needs: publish` calling the same `propose.yml` with
   `publication: resume`, the same Cargo setting, permissions and secret.
   It rechecks publication and refreshes the next proposal. It fails if an
   approval is still pending. Do not run it on failed or skipped publication.

The default `event` mode preserves existing tag-only callers. It emits a tag
only for the triggering merge, never an older SHA to a publisher assuming
`github.sha`. It fails explicitly when recovery would require another commit.
Upgrade the caller to `source` or `handoff` for automatic recovery and resume.

### Recovering a skipped or interrupted release

Dispatch the migrated release workflow on the **default branch**. Use a new
dispatch rather than rerunning an old workflow pinned to the superseded-commit
guard. No version bump, changelog edit, or manual SHA input is needed.

For a read-only diagnosis, in a fresh full checkout of the default branch
with all tags, run `GH_TOKEN=$(gh auth token) conflux propose --repo owner/project
--github-branch main --json` (add `--cargo` when configured). For `publish`,
compare `pr`, `commit` and `tag` with the reviewed PR. A missing release with
a matching lightweight or annotated tag resumes at that tag. If a draft
already has assets, retry the failed publisher with the **original artifacts**.
Published tags are not moved or recreated. Conflicting refs, missing public
tags, mismatched metadata or an unapproved changelog stop reconciliation.
Investigate the reported discrepancy before retrying. Once publication
completes, another dispatch is safe and can refresh a missing follow-up PR.

## Cutover and recovery

For native builds, collect only the finished assets into `dist/` and run `conflux publish --repo owner/project --tag v1.2.3 --commit "$(git rev-parse HEAD)"`. The command checks `conflux.toml`, creates a missing SHA-256 manifest locally, and checks existing manifests without replacing them. If the release signs its checksum file, declare `signature = "checksums.txt.sig"` under `[artifacts]` and supply both files. Check the signature with the project's own trust roots before handing it off.

For a project that has never shipped a checksum file, set `github_digests = true` instead of `checksums` under `[artifacts]`. Conflux compares local hashes with GitHub's digests and downloads the uploads to verify them without adding files to the release.

Use the [composite action](../action.yml) pinned to a full commit on an Ubuntu runner after checking out the contract. Supply `tag` and, when building a separate revision, `commit`. Preview is the default. To publish, grant the job `contents: write` and set `publish: 'true'`. Both lightweight and annotated tags must resolve to the built commit. `create-tag: 'true'` allows a missing tag to be created at the current default branch tip only. `source-only: 'true'` is for projects that ship GitHub's source archives without binary uploads.

The [Go workflow](../.github/workflows/go.yml) takes `binary` and `package`. It uses Conflux for patch selection and GoReleaser for archives. Set `raw: true` to retain four unarchived executables. A caller can supply `tag` to keep an existing version authority. Re-run failed publication jobs with their original artifacts. A draft with conflicting bytes stops publication.

To opt in to [CI telemetry](usage.md#ci-telemetry), set `CONFLUX_RESONANCE_PROJECT` to the project alias and grant `id-token: write` only in trusted `push` to `main` and `workflow_dispatch` jobs, plus strict `vX.Y.Z` tag runs for `ch55secake/vela` and `caelurium/caelum`. Keep pull request jobs without the alias or OIDC permission. Callers of the Go workflow can pass the optional `resonance-project` input; pull request rehearsals can call `.github/workflows/go-rehearse.yml` with the same `binary`, `package` and `raw` inputs using only `contents: read`.

The examples describe observation. Add trusted `[release]` build, package and verify command arrays before local execution. Package commands read `RELEASE_TAG` from their stage. Start with `conflux release --latest 1.0.0` as a preview. Use a fresh manifest and asset directory per release.

For a staged Actions migration, call `.github/workflows/conflux.yml` pinned to an approved commit with `conflux_sha`, an existing `tag` matching the caller commit and `conflux_read` for the private checkout. Leave `publish` false and compare the handoff with the current pipeline. Drain queued jobs and disable the old publisher **before** enabling publication. The reusable workflow needs a pre-existing lightweight tag. A retry can supply `resume_run` to restore the previous artifact.

Keep one distribution writer. For failed local stages use `conflux recover --tag v1.0.1 --apply --manifest release.json` in the original checkout. For distribution-only failures, preview the same published tag with `--only homebrew --dry-run`. Never rerun automatic version selection to repair a tap. If reverting the migration, disable the new writer first and reuse the existing version and bytes.

After cutover, an isolated disposable Homebrew worker can replace `--dry-run` with `--apply --tap-checkout DIR`. Use a clean tap clone at `origin/main` registered with Homebrew, Git author identity, push access and `gh` PR write access. This runs package installation and tests in that worker. Conflux updates only a marked PR with a matching head, using a Git lease. Review and merge separately. If branch creation succeeds but PR submission fails, inspect the reported commit and reconcile the orphan manually before retrying.
## Image promotion and deployment evidence

After testing a pulled digest, preview `conflux package oci --source registry.example/team/app@sha256:… --tag v1.2.3`.
Add `--apply` to tag that manifest in place. Serialize registry writers and restrict
tag permissions: Conflux checks before writing and reads back the digest, but the
registry API does not provide atomic create-only tags. Publish a release asset
containing the version, digest, image repository and source commit for consumers.

For a separate deployment repository, add `conflux-deployment.toml` at its root:

```toml
environment = "production"
application = "owner/app"
workflow = "production.yml"
pin = "environments/production/release.json"
```

Name Actions runs `conflux-production-apply`, `conflux-production-plan` or
`conflux-production-drift`. Only declare success after checking the deployed
image and service health. `conflux deployments --json` and the overview read
the last 100 default-branch runs. The pin (`version` and `digest`) comes from
the successful apply's commit. A failed attempt or drift check does not replace
it. This is historical evidence, not live monitoring. Published versions come
from visible GitHub releases; promotion must verify the digest separately.

