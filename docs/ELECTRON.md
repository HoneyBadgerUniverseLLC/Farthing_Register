# Electron Desktop Application

Guide for building, running, and packaging the Honey Ledger standalone desktop application.

---

## Table of Contents

- [Overview](#overview)
- [Prerequisites](#prerequisites)
- [Running in Development](#running-in-development)
- [How It Works](#how-it-works)
- [Building Distributable Packages](#building-distributable-packages)
- [Updates](#updates)
- [Configuration](#configuration)
- [Troubleshooting](#troubleshooting)

---

## Overview

The Electron shell wraps Honey Ledger into a native desktop application. It:

- Spawns the Go backend as a child process on a random free port
- Serves the Vue.js frontend via a custom `app://honey-ledger` protocol
- Proxies API requests to the Go backend
- Provides native window management (menu bar, window controls, system tray)

Users get a self-contained application with no browser or terminal needed.

---

## Prerequisites

| Tool | Version |
|------|---------|
| Node.js | 22.13+ (required by the Electron 45 toolchain and ESLint 10) |
| npm | 9+ |
| Go | 1.26+ (to build the backend binary) |
| GCC | For SQLite CGO compilation |

---

## Running in Development

### 1. Build the Backend Binary

From the project root:

```bash
go build -o honey-ledger .
```

### 2. Build the Frontend

```bash
npm run build
```

### 3. Start the Electron App

```bash
cd electron
npm ci
npm start
```

The Electron app will:
1. Find a free port
2. Start `../honey-ledger server run` as a child process
3. Wait for the backend TCP port to accept connections
4. Open the main window pointing to `app://honey-ledger/desktop.html`

---

## How It Works

### Process Architecture

```
Electron Main Process (main.js)
│
├── Child Process: Go Backend (honey-ledger server run)
│     └── Listens on 127.0.0.1:<random-port>
│
├── Custom Protocol: app://honey-ledger
│     └── Serves files from dist/ directory
│
├── Request Interception
│     └── Proxies /api/*, /avatar/*, /pictures/*, etc. to Go backend
│
└── BrowserWindow
      └── Loads app://honey-ledger/desktop.html
```

### Custom Protocol

The `app://honey-ledger` protocol serves frontend files directly from the filesystem without an HTTP server, improving security and performance.

### API Proxying

These URL paths are intercepted and forwarded to the Go backend:

| Path Pattern | Description |
|-------------|-------------|
| `/api/` | All REST API calls |
| `/server_settings.js` | Server configuration JavaScript |
| `/avatar/` | User avatar images |
| `/pictures/` | Transaction pictures |
| `/proxy/` | Map tile and annotation proxies |
| `/qrcode/` | QR code images |
| `/mcp` | MCP JSON-RPC endpoint |
| `/oauth2/` | OAuth2 login/callback |
| `/healthz.json` | Health check |
| `/_AMapService/` | Amap API proxy |

### Preload Script

`electron/preload.js` exposes a limited API to the renderer over
`window.honeyLedger`:

| Member | Kind | Purpose |
|--------|------|---------|
| `platform` | value | `'linux'`, `'darwin'` or `'win32'` |
| `isDesktopApp` | value | Always `true`; the renderer uses it to tell desktop from browser |
| `apiBaseUrl` | value | `app://honey-ledger`, the origin API calls go to |
| `showNotification(title, body)` | send | Displays a native notification |
| `onQuickAddTransaction(cb)` | listen | Fires when the quick-add shortcut is used |
| `onImportTransactions(cb)` | listen | Fires when **File → Import Transactions…** is chosen |
| `onExportTransactions(cb)` | listen | Fires with `'csv'` or `'tsv'` when an export menu entry is chosen |
| `saveFile(fileName, data)` | invoke | Opens the native Save dialog and writes the file; resolves `true` when saved, `false` when cancelled |

The main process does not receive file contents back from the renderer, and the
renderer cannot write to disk itself.

### Application Menu

The native menu is built in `buildApplicationMenu()` after the window opens:

| Menu | Entries |
|------|---------|
| **File** | **Import Transactions…** (`Ctrl`/`Cmd`+`O`), **Export Transactions to CSV…**, **Export Transactions to TSV…**, then Quit (Close on macOS) |
| **Edit**, **View**, **Window** | The standard Electron roles |

The import and export entries focus the window and send a message to the renderer,
which routes to the transaction list and opens the matching dialog. They exist so
import and export do not depend on finding the button inside the app.

Exports are written through the native Save dialog (`ipcMain.handle('save-file')`),
which defaults to the Downloads folder and suggests the name the renderer passes.
A cancelled dialog writes nothing.

### Security

- `contextIsolation: true` — Preload runs in an isolated context
- `nodeIntegration: false` — No Node.js APIs in the renderer
- `sandbox: true` — Renderer process is sandboxed
- Content Security Policy is enforced
- All permission requests (camera, microphone, etc.) are denied
- External links open in the system browser, not in the Electron window

### Window Settings

- Default size: 1400 x 900
- Minimum size: 800 x 600
- Frame: Standard OS window frame

### Backend Lifecycle

- **Startup**: The Go binary is spawned with `HONEY_WORK_DIR=<userData>`, `HONEY_SERVER_HTTP_ADDR=127.0.0.1`, and `HONEY_SERVER_HTTP_PORT=<port>`.
- **Readiness**: The main process waits until the backend TCP port accepts connections.
- **Single instance**: A second launch focuses the existing window instead of starting another backend against the same SQLite file.
- **Shutdown**: On app quit, `SIGTERM` is sent to the Go process. If it doesn't exit within 3 seconds, `SIGKILL` is sent.

---

## Building Distributable Packages

### All Platforms

```bash
cd electron
npm run build
```

### Platform-Specific

```bash
# Linux (AppImage + .deb)
npm run build:linux

# macOS (.dmg)
npm run build:mac

# Windows (NSIS installer)
npm run build:win
```

### Build Output

Packages are output to `electron/dist/`.

### CI Packages

The reusable `.github/workflows/build-electron.yml` workflow builds native packages on GitHub-hosted runners:

| Runner | Artifacts |
|--------|-----------|
| `ubuntu-24.04` | AppImage, `.deb`, `latest-linux.yml` |
| `macos-latest` | `.dmg` |
| `windows-latest` | NSIS `.exe` |

The release workflow calls it for `v*.*.*` tags and attaches the installers to the draft GitHub release. Snapshot builds attach the same artifacts to the workflow run. macOS snapshots and local development builds use an ad-hoc signature (`npm run build:mac:local` in `electron`) and are not notarized. Public macOS releases require Developer ID signing and notarization; configure `MAC_CSC_LINK`, `MAC_CSC_KEY_PASSWORD`, `APPLE_ID`, `APPLE_APP_SPECIFIC_PASSWORD`, and `APPLE_TEAM_ID` in repository secrets. CI mounts the DMG and verifies the complete bundle signature, executable architectures, required packaged files, and, for releases, notarization and Gatekeeper acceptance. Do not remove quarantine attributes to install a failed public package.

### Build Configuration

The `electron/package.json` contains the `electron-builder` configuration:

```json
{
  "build": {
    "appId": "com.honeybadger.honeyledger",
    "productName": "Honey Ledger",
    "extraResources": [
      { "from": "../", "to": "backend/", "filter": ["honey-ledger", "honey-ledger.exe"] },
      { "from": "../conf", "to": "backend/conf" },
      { "from": "../templates", "to": "backend/templates" },
      { "from": "../dist", "to": "backend/public" }
    ]
  }
}
```

The backend binary, config template, email templates, and frontend assets are bundled as extra resources.

### Pre-Build Checklist

Before building a distributable package:

1. Build the Go backend binary for the target platform
2. Build the frontend (`npm run build` from project root)
3. Ensure `conf/honey-ledger.ini` has sensible defaults
4. Run `cd electron && npm run build:<platform>`

---

## Updates

Linux AppImage builds check GitHub releases in the background, download a newer
version, and install it the next time the app quits. The user sees a desktop
notification when the download is ready; nothing is installed while the app is
running.

| Install type | Behaviour |
|--------------|-----------|
| AppImage (Linux) | Self-updates |
| NSIS installer (Windows) | Manual download from official GitHub releases; no unsigned automatic update |
| `.deb` (Linux) | Handled by the package manager; the app only logs that self-update is unavailable |
| `.dmg` (macOS) | Manual download; no automatic update feed |
| Development build | Disabled (only packaged builds check) |

How it fits together:

- `build.publish` in `electron/package.json` points at this GitHub repository.
  `electron-builder` turns that into `resources/app-update.yml`, which
  `electron-updater` reads at runtime.
- Only Linux AppImage builds emit `latest-linux.yml`. Windows and macOS do not emit automatic update metadata. Windows users upgrading from older versions must download the installer manually. **The release must be published,
  not left as a draft** — `electron-updater` cannot see draft releases.
- Update failures are logged as warnings and never affect the running app.

To disable the check — for packaging tests or offline verification — set:

```bash
HONEY_DISABLE_UPDATE_CHECK=1
```

The tray menu gains a **Check for Updates** entry on platforms where
self-update is supported; otherwise the tray provides a link to official releases.

---

## Configuration

The Electron app uses `conf/honey-ledger.ini` for configuration. On first launch of a packaged build, the template is copied from the read-only application resources into Electron's per-user data directory (`app.getPath('userData')`):

```
<userData>/
  conf/honey-ledger.ini
  templates/
  data/honey-ledger.db
  log/honey-ledger.log
  storage/
```

Subsequent launches reuse the existing files, so generated secrets and user data survive upgrades. On first launch after the rename, a pre-rename user-data directory (`Ratel Ledger` or `HB Moxie`) and its config file (`conf/ratel-ledger.ini` or `conf/hbmoxie.ini`) are migrated automatically, so an upgrade keeps the accounts, transactions, and settings. The backend binary itself remains in `resources/backend/`. If Electron has already created the destination, migration copies without overwriting existing files and retains the complete legacy directory as a recovery copy. Transient Chromium caches and runtime locks are left behind. An interrupted or conflicting merge blocks startup and keeps both directories; do not delete either directory or remove the incomplete-migration marker before reviewing or restoring the data from a verified backup.

---

## Troubleshooting

### Backend Fails to Start

- Check that the backend binary (`honey-ledger`, or `honey-ledger.exe` on Windows) exists and is executable.
- Check the log output in the terminal (when running `npm start`).
- Ensure no other process is blocking the randomly selected port.

### Blank Window

- The backend may still be starting. Wait a few seconds.
- Check the DevTools console (View → Toggle Developer Tools) for errors.
- Verify the frontend was built (`dist/` directory exists with assets).

### "Cannot find module" Errors

Run `npm ci` in the `electron/` directory to install Electron dependencies.

### Port Conflicts

The Electron app selects a random free port automatically. If you experience issues, check for firewall rules blocking localhost connections.

### Backend Logs

When running in development, backend logs appear in the terminal where `npm start` was executed. In packaged mode, logs are written to the `log/` directory alongside the data directory.
