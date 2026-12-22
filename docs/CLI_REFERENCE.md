# CLI Reference

Complete reference for the Farthing Register command-line interface.

---

## Table of Contents

- [Global Options](#global-options)
- [server run](#server-run)
- [database update](#database-update)
- [userdata Commands](#userdata-commands)
- [security gen-secret-key](#security-gen-secret-key)
- [cron Commands](#cron-commands)
- [utility Commands](#utility-commands)
- [farthingtools API Script](#farthingtools-api-script)

---

## Global Options

These options apply to all commands:

| Flag | Description | Default |
|------|-------------|---------|
| `--conf-path <path>` | Path to configuration file | `conf/farthing-register.ini` |
| `--no-boot-log` | Suppress startup log messages | `false` |

Example:

```bash
./farthing-register --conf-path /etc/farthing-register/farthing-register.ini server run
```

---

## server run

Start the HTTP server.

```bash
./farthing-register server run
```

The backend binds to the address and port specified in the configuration file (`[server]` section). Default: `127.0.0.1:8080`. In the desktop app, the port is assigned automatically by Electron.

### Behavior

1. Loads configuration from INI file (with environment variable overrides).
2. Loads the secret key; if unset, generates one and persists it with `0600` permissions.
3. Initializes all subsystems (database, storage, mail, etc.).
4. Creates the default admin user if no users exist.
5. Starts the HTTP listener.
6. Runs background cron jobs (token cleanup, scheduled transactions).

---

## database update

Synchronize the database schema with the current application version.

```bash
./farthing-register database update
```

This creates or updates all tables:

| Table | Description |
|-------|-------------|
| `user` | User accounts |
| `two_factor` | 2FA configuration |
| `two_factor_recovery_code` | 2FA recovery codes |
| `token_record` | Session and API tokens |
| `account` | Financial accounts |
| `transaction` | Financial transactions |
| `transaction_category` | Transaction categories |
| `transaction_tag_group` | Tag groups |
| `transaction_tag` | Tags |
| `transaction_tag_index` | Tag-transaction join table |
| `transaction_template` | Transaction templates |
| `transaction_picture_info` | Picture metadata |
| `user_custom_exchange_rate` | Custom exchange rates |
| `user_application_cloud_setting` | Cloud-synced app settings |
| `user_external_auth` | OAuth2 linked accounts |
| `insights_explorer` | Saved insight queries |

This runs automatically on server startup when `auto_update_database = true` (the default).

---

## userdata Commands

User management commands for the CLI. All require `--username` / `-n` to identify the user.

### user-add

Create a new user.

```bash
./farthing-register userdata user-add \
  --username alice \
  --email alice@example.com \
  --nickname "Alice Smith" \
  --password "securepassword" \
  --default-currency USD
```

| Flag | Short | Required | Description |
|------|-------|----------|-------------|
| `--username` | `-n` | Yes | Username |
| `--email` | `-m` | Yes | Email address |
| `--nickname` | `-i` | Yes | Display name |
| `--password` | `-p` | Yes | Password |
| `--default-currency` | `-c` | Yes | Default currency code |

### user-get

Display user information.

```bash
./farthing-register userdata user-get --username alice
```

### user-modify-password

Change a user's password.

```bash
./farthing-register userdata user-modify-password --username alice --password "newpassword"
```

### user-enable / user-disable

Enable or disable a user account.

```bash
./farthing-register userdata user-enable --username alice
./farthing-register userdata user-disable --username alice
```

### user-set-restrict-features

Replace a user's feature restrictions with the comma-separated list of feature types given in `--features` (`-t`).

```bash
./farthing-register userdata user-set-restrict-features --username alice --features "9,10,11"
```

### user-add-restrict-features

Add the feature types in `--features` (`-t`) to a user's existing restrictions.

```bash
./farthing-register userdata user-add-restrict-features --username alice --features "13"
```

### user-remove-restrict-features

Remove the feature types in `--features` (`-t`) from a user's restrictions.

```bash
./farthing-register userdata user-remove-restrict-features --username alice --features "9,10"
```

| Feature Type | Description |
|-------------|-------------|
| 1 | Update Password |
| 2 | Update Email |
| 3 | Update Profile Basic Info |
| 4 | Update Avatar |
| 5 | Logout Other Sessions |
| 6 | Enable 2FA |
| 7 | Disable 2FA |
| 8 | Forget Password |
| 9 | Import Transactions |
| 10 | Export Transactions |
| 11 | Clear All Data |
| 12 | Sync Application Settings |
| 13 | MCP Access |
| 15 | OAuth 2.0 Login |
| 16 | Unlink Third-Party Login |
| 17 | Generate API Token |

### user-resend-verify-email

Resend the email verification message.

```bash
./farthing-register userdata user-resend-verify-email --username alice
```

### user-set-email-verified / user-set-email-unverified

Manually set a user's email verification status.

```bash
./farthing-register userdata user-set-email-verified --username alice
./farthing-register userdata user-set-email-unverified --username alice
```

### user-delete

Permanently delete a user and all their data.

```bash
./farthing-register userdata user-delete --username alice
```

### user-2fa-disable

Disable two-factor authentication for a user (admin recovery).

```bash
./farthing-register userdata user-2fa-disable --username alice
```

### user-session-list

List all active sessions for a user.

```bash
./farthing-register userdata user-session-list --username alice
```

### user-session-new

Create a new session token for a user (outputs the token). `--type` selects `api` (default) or `mcp`, and `--expiresInSeconds` sets the lifetime (0 - 4294967295, `0` means no expiration).

```bash
./farthing-register userdata user-session-new --username alice --expiresInSeconds 2592000
```

### user-session-revoke

Revoke a specific session by token.

```bash
./farthing-register userdata user-session-revoke --token <token>
```

### user-session-clear

Revoke all sessions for a user.

```bash
./farthing-register userdata user-session-clear --username alice
```

### send-password-reset-mail

Send a password reset email to a user.

```bash
./farthing-register userdata send-password-reset-mail --username alice
```

### transaction-check

Verify transaction and account data integrity for a user.

```bash
./farthing-register userdata transaction-check --username alice
```

### transaction-tag-index-fix-transaction-time

Fix transaction time values in the tag index table.

```bash
./farthing-register userdata transaction-tag-index-fix-transaction-time --username alice
```

### transaction-import

Import transactions from a file via the CLI.

```bash
./farthing-register userdata transaction-import \
  --username alice \
  --file /path/to/transactions.csv \
  --type honey_ledger_csv
```

| Flag | Short | Required | Description |
|------|-------|----------|-------------|
| `--username` | `-n` | Yes | Username |
| `--file` | `-f` | Yes | Path to import file |
| `--type` | `-t` | Yes | File type identifier |

### transaction-export

Export transactions to a file via the CLI.

```bash
./farthing-register userdata transaction-export \
  --username alice \
  --file /path/to/export.csv \
  --type csv
```

---

## security gen-secret-key

Generate a random secret key for JWT signing.

```bash
./farthing-register security gen-secret-key
```

| Flag | Description | Default |
|------|-------------|---------|
| `--length` | Key length in bytes | `32` |

Output: A hex-encoded random string. Copy this into `conf/farthing-register.ini`:

```ini
[security]
secret_key = <generated-key>
```

---

## cron Commands

### cron list

List all registered cron jobs.

```bash
./farthing-register cron list
```

### cron run

Manually trigger a cron job.

```bash
./farthing-register cron run --name <job-name>
```

| Job Name | Description |
|----------|-------------|
| `RemoveExpiredTokens` | Clean up expired session tokens |
| `CreateScheduledTransaction` | Create pending scheduled transactions |

---

## utility Commands

### parse-default-request-id

Decode a request ID into its component parts for debugging.

```bash
./farthing-register utility parse-default-request-id --id <request-id>
```

Output includes: server ID, instance ID, timestamp, sequence number, and client IP address.

### send-test-mail

Send a test email to verify SMTP configuration.

```bash
./farthing-register utility send-test-mail --to user@example.com
```

Requires SMTP to be configured in `[mail]` section.

---

## farthingtools API Script

`scripts/farthingtools.sh` (Linux/macOS) and `scripts/farthingtools.ps1` (Windows) provide a CLI tool for calling Farthing Register API endpoints from the terminal or AI agents.

### Environment Variables

| Variable | Required | Description |
|----------|----------|-------------|
| `FARTHINGTOOL_SERVER_BASEURL` | Yes | Server URL (e.g., `http://localhost:8080`) |
| `FARTHINGTOOL_TOKEN` | Yes | API or session token |

The pre-rename names `RATELTOOL_SERVER_BASEURL` and `RATELTOOL_TOKEN` are still read when the current names are unset.

### Usage

```bash
export FARTHINGTOOL_SERVER_BASEURL="http://localhost:8080"
export FARTHINGTOOL_TOKEN="your-api-token"

# List available commands
./scripts/farthingtools.sh list

# Get help for a command
./scripts/farthingtools.sh help accounts-list

# Run a command
./scripts/farthingtools.sh accounts-list
./scripts/farthingtools.sh transactions-list --count 10
```

### Available Commands

The script provides CLI wrappers for the most common API operations:

| Command | API Endpoint |
|---------|-------------|
| `tokens-list` | `GET /api/v1/tokens/list.json` |
| `tokens-revoke` | `POST /api/v1/tokens/revoke.json` |
| `accounts-list` | `GET /api/v1/accounts/list.json` |
| `accounts-add` | `POST /api/v1/accounts/add.json` |
| `transactions-list` | `GET /api/v1/transactions/list.json` |
| `transactions-add` | `POST /api/v1/transactions/add.json` |
| `categories-list` | `GET /api/v1/transaction/categories/list.json` |
| `tags-list` | `GET /api/v1/transaction/tags/list.json` |
| `exchange-rates-latest` | `GET /api/v1/exchange_rates/latest.json` |

Run `./scripts/farthingtools.sh list` for the full list of available commands and `help <command>` for detailed parameter information.

### MCP / AI Agent Integration

The farthingtools script is designed for use as an AI skill. AI agents can use it to:

- Read financial data (accounts, transactions, balances)
- Create transactions
- Query statistics
- Manage exchange rates

Provide the script path and environment variables to your AI agent configuration.
