![Historical Honey Ledger banner](hb-classic-banner.svg)

# Farthing Register

<!-- hbu-portfolio-badges -->
[![Ci](https://github.com/HoneyBadgerUniverseLLC/Farthing_Register/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/HoneyBadgerUniverseLLC/Farthing_Register/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/HoneyBadgerUniverseLLC/Farthing_Register?include_prereleases)](https://github.com/HoneyBadgerUniverseLLC/Farthing_Register/releases) [![License](https://img.shields.io/github/license/HoneyBadgerUniverseLLC/Farthing_Register)](https://github.com/HoneyBadgerUniverseLLC/Farthing_Register/blob/main/LICENSE)
<!-- /hbu-portfolio-badges -->

[Project Wiki](https://github.com/HoneyBadgerUniverseLLC/Farthing_Register/wiki)

Farthing Register is an independent, local-first personal finance application for Windows, macOS and Linux. Manage everyday accounts, transactions and spending with local storage, reports, reconciliation statements, backups and multiple currencies. Start fresh or selectively import existing records. The current source and historical builds may still display the Honey Ledger name; the Farthing Register identity is being developed separately.

## Optional imports

Supported Microsoft Money `.mny` files and `.mbf` backups can be read directly without Microsoft Money installed. Other supported formats include CSV, TSV, QIF and OFX/QFX. Import compatibility varies with the source and complexity of records; Farthing Register is not positioned as a replacement for Microsoft Money or other finance software.

Large or complex imports may produce duplicates, unresolved transfers, investment discrepancies or missed records. Retain originals, back up the target ledger, preview and review imported rows, and reconcile totals. The current register does not provide full investment accounting. See the [FAQ](docs/FAQ.md) and [roadmap](docs/ROADMAP.md).

[HB SunRise](https://github.com/HoneyBadgerUniverseLLC/HB_SunRise) is a separate, optional offline application for financial data recovery, conversion, export and analysis. Neither application requires the other. The copy under `apps/sunrise/` is a pinned mirror; changes to SunRise belong in its authoritative upstream repository, not in this directory. See the [migration guide](docs/USER_GUIDE.md#migrating-from-microsoft-money-or-quicken) for supported formats and import limitations.

[Downloads](https://github.com/HoneyBadgerUniverseLLC/Farthing_Register/releases) | [Installation](docs/INSTALLATION.md) | [User guide](docs/USER_GUIDE.md)

```sh
./run.sh
```

[Documentation](docs/) | [Security and privacy](SECURITY.md) | [GPL-3.0-or-later](LICENSE)

Copyright (C) 2026 Honey Badger Universe LLC (Farthing Register contributions, formerly Honey Ledger). Farthing Register is an independently developed derivative of [ezBookkeeping](https://github.com/mayswind/ezbookkeeping) by MaysWind (MIT). See [NOTICE](NOTICE) for the original copyright and complete MIT license. Farthing Register (formerly Honey Ledger) as a combined work remains GPL-3.0-or-later.

Microsoft Money is a product of Microsoft Corporation. Farthing Register and HB SunRise are independently developed applications and are not affiliated with, endorsed by, or sponsored by Microsoft Corporation. References to Microsoft Money identify compatible file formats only.

[Shared decoder maintenance](docs/MONEY_ENGINE_PARITY.md)
