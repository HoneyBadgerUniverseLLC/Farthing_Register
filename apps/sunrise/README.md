![HB SunRise](hb-classic-banner.svg)

# HB SunRise

<!-- hbu-portfolio-badges -->
[![Ci](https://github.com/HoneyBadgerUniverseLLC/HB_SunRise/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/HoneyBadgerUniverseLLC/HB_SunRise/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/HoneyBadgerUniverseLLC/HB_SunRise?include_prereleases)](https://github.com/HoneyBadgerUniverseLLC/HB_SunRise/releases) [![License](https://img.shields.io/github/license/HoneyBadgerUniverseLLC/HB_SunRise)](https://github.com/HoneyBadgerUniverseLLC/HB_SunRise/blob/main/LICENSE)
<!-- /hbu-portfolio-badges -->

[Project Wiki](https://github.com/HoneyBadgerUniverseLLC/HB_SunRise/wiki)

HB SunRise is an independent, offline financial data recovery, file format conversion, export and analysis toolkit. The free, open-source standard edition for Windows, macOS and Linux reads supported Microsoft Money data files and backups, extracts records for review, and converts them to supported export formats. It is useful on its own; Farthing Register is an optional companion, not a requirement.

## What it does

- Open supported `.mny` data files and `.mbf` backups without modifying the original file.
- Browse recovered accounts and transactions; review validation findings, skipped records and extraction diagnostics.
- Explore recovered data through per-currency income and expense trends, category and payee reports, and transaction filters. Reports are based on recovered records, not verified account balances.
- Export to six formats: CSV, TSV, Honey Ledger-ready CSV, Excel (.xlsx), JSON and QIF.
- Process files locally, offline, without accounts, telemetry or cloud uploads.
- Use the desktop application or the command-line interface for scripted and interactive extraction.

Not every Microsoft Money file, password or record type can be recovered. Older layouts and password-protected files may be unsupported; the application does not bypass passwords or repair source files. Investment activity, opening balances and other unsupported records may be absent. Keep originals, review skipped rows and validation findings, and independently verify recovered data before relying on it. HB SunRise is an independent project, not affiliated with or endorsed by Microsoft.

## Downloads

[Download the standard edition from GitHub Releases](https://github.com/HoneyBadgerUniverseLLC/HB_SunRise/releases/latest).

The free GPL-licensed GitHub edition and the separate Mac App Store distribution are distinct editions. This repository and its releases document the standard cross-platform application; App Store availability is managed separately.

## Development and license

This repository is the authoritative SunRise development source. [Farthing Register (formerly Honey Ledger)](https://github.com/HoneyBadgerUniverseLLC/Farthing_Register/tree/main/apps/sunrise) incorporates a synchronized copy. All functional changes start here, and the shared Money decoder must remain synchronized.

[User guide](docs/USER_GUIDE.md) | [FAQ](docs/FAQ.md) | [Roadmap](docs/ROADMAP.md) | [Building from source](docs/BUILDING_HB_SUNRISE.md) | [Money file format](docs/MONEY_FILE_FORMAT.md) | [Shared decoder maintenance](docs/MONEY_ENGINE_PARITY.md) | [GPL-3.0-or-later](LICENSE) | [Attribution](NOTICE-HB.md)

Maintained by Honey Badger Universe LLC. Existing copyright, license grants and third-party notices remain in effect.
