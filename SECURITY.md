# Security Policy

Farthing Register stores personal financial records, so security reports are taken
seriously and handled privately.

## Supported Versions

Only the latest published release receives security fixes. Fixes are shipped in
a new patch release; there are no long-term support branches.

| Version | Supported |
|---------|-----------|
| Latest `1.5.x` release | ✅ |
| Older releases | ❌ |

## Network access

Every outbound connection is tied to a feature you enable or a service you
configure. Nothing is sent in the background on its own.

| Feature | Connects to | When | Off switch |
|---------|-------------|------|------------|
| Exchange rates | The `[exchange_rates] data_source` you choose (European Central Bank by default) | When rates are fetched or refreshed | Set `data_source = user_custom` |
| Map tiles | The selected `[map] map_provider` tile server, directly or through the optional backend proxy | Only while a map is displayed | Leave `map_provider` blank |
| Mail | Your `[mail]` SMTP server | Only when a mail action runs | `enable_smtp = false` |
| Object storage | Your MinIO or WebDAV server | Only when a picture or avatar is saved | Keep `[storage] type = local_filesystem` |
| OAuth2/OIDC login | Your identity provider | Only when you sign in through it | `enable_oauth2_auth = false` |
| Update check | GitHub releases | Background check in packaged AppImage and Windows builds | `FARTHING_DISABLE_UPDATE_CHECK=1` |

A remote MySQL or PostgreSQL database is contacted whenever you configure one;
the default SQLite database is a local file. Settings are stored in that
database only; there is no cloud sync.

### No third-party model access

Farthing Register has no built-in large language model integration. Receipt
recognition and the AI assistant were removed in 2.0; financial analysis is
performed locally with deterministic rules (`POST /api/v1/analysis.json`) and
never leaves the machine. If you want to use your own model, export your data or
connect a local tool through the MCP server.

No telemetry, analytics or crash reporting is built in; `scripts/check-no-telemetry.sh`
enforces that in CI.

## Verifying Releases

Release artifacts can be checked without trusting this repository's hosting:

**Build provenance.** GitHub attests that each published file was produced by
the release workflow of this repository. Verify any artifact with:

```bash
gh attestation verify <file> --repo James-HoneyBadger/farthing-register
```

**Detached signature.** Artifacts are signed with
[minisign](https://jedisct1.github.io/minisign/) when signing is configured.
Each release publishes the `minisign.pub` public key next to the installers:

```bash
minisign -V -p minisign.pub -m <file>
```

If a release has no `.minisig` files, signing was not configured for it —
prefer the provenance attestation, or build from source.

## Reporting a Vulnerability

**Do not open a public issue, pull request, or discussion for a security
problem.**

1. **Preferred:** open a private advisory at
   <https://github.com/HoneyBadgerUniverseLLC/Farthing_Register/security/advisories/new>.
   GitHub private vulnerability reporting is enabled for this repository.
2. **Alternative:** email <james@amiga-fan.net> with a description of the
   issue and reproduction steps.

Please include the affected version, platform, and — where possible — a minimal
reproduction. If you plan to publish a write-up, let us know so a fix can ship
first.

### What to expect

| Stage | Target |
|-------|--------|
| Acknowledgement | within 3 business days |
| Assessment and severity rating | within 10 business days |
| Fix or documented mitigation | within 30 days for high and critical issues |
| Public disclosure | coordinated with the reporter after a release is available |

Reporters are credited in the release notes unless they ask to stay anonymous.

## Scope

### In scope

- Authentication and session handling: JWT issuance, token revocation, API and
  MCP token scoping, two-factor authentication, external OAuth2/OIDC login
- Authorization: cross-user data access, feature restrictions, admin-only paths
- Injection: SQL and ORM query construction, template rendering, command
  execution
- File handling: transaction picture uploads, avatar handling, import parsing,
  backup archive extraction (including path traversal and zip-slip)
- Desktop shell: renderer-to-main boundaries, `app://` protocol handler, IPC,
  navigation and window-open restrictions
- Local attack surface: DNS rebinding or CSRF against the loopback HTTP server
- Denial of service caused by malformed input in import parsers

### Out of scope

- Physical access to an unlocked machine, or a compromised OS user account
  (the local user is the trust boundary)
- The database being unencrypted at rest — this is a known, documented
  limitation rather than a vulnerability
- Automatic login in single-user desktop mode, which is an intentional feature;
  it requires exactly one account and is restricted to loopback clients
- Vulnerabilities in third-party services the user configures (mail,
  map tiles, MinIO, WebDAV)
- Reports produced solely by automated scanners without a demonstrated
  exploitation path

## Threat Model

Farthing Register is a single-user desktop application:

- The Go backend binds to loopback only and refuses non-loopback bind
  addresses.
- Each session token carries its own random signing secret stored in the
  database, so revocation is immediate.
- The Electron renderer runs sandboxed with context isolation, no Node
  integration, a restrictive Content-Security-Policy, and all permission
  requests denied.
- Other local processes are **not** trusted; the loopback server must not be
  reachable or controllable from a web page or from other users on the host.

## Safe Harbor

Security research conducted in good faith against your own installation, using
data you own, will not result in legal action. Please avoid privacy violations,
data destruction, and service disruption while testing.
