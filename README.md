# Email Barrelman

<a href="#contributors"><img src="https://img.shields.io/badge/all_contributors-0-orange.svg?style=flat-square" alt="All Contributors"></a>

Delivers HarborMaster alerts as plain-text email over SMTP (STARTTLS by default).

Subject: `[<SEVERITY>] <alert title>`. Body: the alert body (job error, or your rendered template), followed by cluster, job, event, and time lines.

## Installation via HarborMaster CLI

Install this barrelman into HarborMaster from its GitHub release
(SHA-256-verified) with one command:

```bash
harbormaster barrelman install goharbormaster/barrelman-email
# or by bare name via the plugin index (latest release):
harbormaster barrelman install email
```

Requires the `barrelmen:manage` permission on the HarborMaster server.
Afterwards the barrelman appears in the Barrelmen view — configure its
connection and routing in Settings → Barrelmen (global scope), a domain's
detail view, or a cluster's Barrelmen tab. Building from source is covered
below.

## Connection fields

| Field | Required | Default | Description |
|---|---|---|---|
| `host` | yes | — | SMTP server host |
| `port` | no | `587` | SMTP port (1–65535) |
| `username` | no | — | SMTP auth user (PLAIN auth; sent only when set) |
| `password` | no | — | SMTP auth password |
| `from` | yes | — | Envelope/header sender address, e.g. `alerts@example.com` |
| `to` | yes | — | Recipients, comma-separated, e.g. `ops@example.com, oncall@example.com` |
| `useTLS` | no | `true` | `true` = STARTTLS (TLS 1.2+); `false` = plain connection (submission on port 587 will usually reject this) |

## Setup

1. In HarborMaster, add this barrelman to a scope (Settings → Barrelmen for the global scope, a domain detail, or a cluster's Barrelmen tab) and fill in the fields above.
2. Add a routing rule targeting `email` and use the editor's **Send test alert** button to verify delivery.

Many providers require an app-specific password rather than the account password (e.g. Gmail/Workspace), and the `from` address must be an identity the SMTP account is allowed to send as.

## Example rule

```json
{
  "name": "failures-mail",
  "events": ["job.failed"],
  "actions": ["deploy", "k8s-upgrade"],
  "targets": ["email"]
}
```

## Binary

Built by `cmd/tools/buildplugins` into `plugins/barrelmen/<os>/<arch>/email.hbp` (+ this README as `email.md`) like every plugin, or upload the binary in the Barrelmen view / `harbormaster barrelman install`.

## Notes

- **Scopes are unique:** configure recipients per scope — a domain scope can mail its own list while clusters keep theirs. Settings never inherit between scopes.
- **Message templates:** set the reserved `template` connection key (same editor) to customize the body with a Go `text/template` over the alert fields (`.Title`, `.Severity`, `.Domain`, `.Labels.scope`, …) — see the [Barrelmen documentation](../../../docs/barrelmen.md#message-templates). The subject line is always generated as `[<SEVERITY>] <title>`.
- Connections time out after 30s; the host retries a failed delivery once.
- The password is stored write-only (redacted in API responses).


## Contributors

<!-- ALL-CONTRIBUTORS-LIST:START - Do not remove or modify this section -->
<!-- prettier-ignore-start -->
<!-- markdownlint-disable -->
<!-- markdownlint-restore -->
<!-- prettier-ignore-end -->

<!-- ALL-CONTRIBUTORS-LIST:END -->

This project follows the [all-contributors](https://github.com/all-contributors/all-contributors) specification. Contributions of any kind welcome!
