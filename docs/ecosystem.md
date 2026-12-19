# Optional integrations

These candidates are independent of the CLI, terminal dashboard and GitHub release pipeline. Enable a destination per repository and channel. Unconfigured destinations should perform no discovery or credential lookup.

| Priority | Destination | First useful operation | Adoption signal |
| --- | --- | --- | --- |
| 1 | Winget and Scoop | Compare manifest URLs, architectures and SHA-256 with published archives; propose an owned rolling PR | A project publishes Windows binaries |
| 2 | npm, PyPI and crates.io | Compare registry metadata and package digests before considering upload | A project produces native registry packages |
| 3 | apt and RPM repositories | Verify repository index signatures and selected package versions | A maintained signing and mirror policy exists |
| Independent | Notifications | Report a stage failure or resolved distribution delay | A team opts into an existing webhook destination |

## Distribution adapter contract

1. Observe a pinned repository, release, channel and package set. Return observation time, remote revision, installed-source version, checksums, open proposal and any missing evidence. A timeout is unknown.
2. Plan from that observation and the verified inventory. A matching version with different bytes is a conflict. A newer target is superseded. Report whether the backend can repair metadata without changing the package.
3. Apply only after an explicit request, with destination-scoped credentials. Recheck the revision and use a conditional write or stop. Key retries by destination, package set, channel and manifest digest. Never select a new version or replace public artifacts.
4. Reobserve, record the outcome and report distribution latency separately from build time. A successful upload request is insufficient evidence of availability.

Start with captured responses and a local writer. Exercise missing permissions, partial uploads, races, duplicate delivery and recovery before introducing a live backend. Each integration owns its dependencies; neither registry clients nor credentials belong in the release model.

Notifications consume redacted ledger events and never trigger release commands. Deduplicate by repository, tag, stage, attempt and transition. Delivery failure belongs to the notification destination and cannot invalidate publication.
