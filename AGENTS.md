# PlanetScale CLI — agent guide

For **any** automated agent or script using `pscale`. Always pass **`--format json`**. Substitute placeholders from the user's request or from prior command output (`org list`, `database list`, `branch list`).

If you only have the installed `pscale` binary and this guide is not already in your context, load it and check auth:

```bash
pscale --skill
pscale auth check --format json
```

Use direct CLI automation for shell commands and scripts. Use the hosted PlanetScale MCP server for MCP clients.

This file documents **how to invoke `pscale`**. For database assessment, safety review, and operational workflows, install the [PlanetScale skills pack](https://github.com/planetscale/skills) (`planetscale-pscale-cli-automation` covers CLI automation; `planetscale-safe-orchestrator` runs the full review). In application repositories, add a separate **project** `AGENTS.md` with org, database, branch, and approval rules (see skill `planetscale-mcp-agent-operating-model` in that repo).

## Public repository safety

This repository is public. Do not include internal or sensitive information in commits, commit messages, pull request titles, or pull request descriptions. Do not name or link private repositories, internal issues or pull requests, Slack conversations, customer details, credentials, or private infrastructure. Include references only when the referenced resource is public.

## Concepts

PlanetScale is a serverless database platform for **MySQL** (via Vitess), **PostgreSQL**, and **Neki** (sharded Postgres). Resources are namespaced: an **organization** (org) owns **databases**, and each database contains **branches** — isolated database environments that work like git branches (Vitess/MySQL branches copy the schema; Postgres and Neki branches start empty unless created from a backup with `--restore` or `--restore-point`). The default branch is typically `main` (production). Most commands target a database + branch and take `--org` to say which organization they belong to. Throughout this guide, `<org>`, `<database>`, and `<branch>` are placeholders for those names — pick a branch with `"ready": true` from `branch list`.

On Vitess/MySQL, schema changes ship via **deploy requests**: online, non-blocking migrations you review and then deploy.

Many commands are engine-specific, and some operations use different commands per engine. Schema changes: Vitess/MySQL uses `deploy-request`; Postgres and Neki branches apply DDL directly. Access: Vitess/MySQL uses `password`; Postgres and Neki use `role`. Resize: Vitess/MySQL uses `keyspace resize`; Postgres uses `branch resize`; Neki uses `branch config-profile`, `router`, and `shard`. Vitess/MySQL-only: `deploy-request`, `keyspace` (including `keyspace create-external`), `branch vtctld move-tables`, `connect`, `password`. `pscale workflow` is deprecated; use `pscale branch vtctld move-tables` to move tables. Postgres-only: `traffic-control`, `pgbouncer`, branch `switchover`/`parameters`, `branch extensions enable`/`disable`, `branch maintenance window`/`event`, and `import d1`. Postgres and Neki: `role`, `branch maintenance run`. Neki-only: `branch shard`, `external-shard`, `config-profile`, `router`, `sidecar`, `admin`, `data-topology`, `changes`. The rest (`database`, `branch`, `sql`, `shell`, `insights`, `metrics`, `backup`, `org`, `auth`, `api`) work on all three.

When a database is "weird" (slow, erroring, locked, bloated):

- **`insights`** — historical analysis computed from production traffic. Start here.
- **`inspect`** — live, point-in-time state over a direct connection (locks, in-flight queries, sizes).
- **`metrics`** — time-series for latency, throughput, connections.

See "Diagnostics: insights + inspect" below for the full commands.

## Flag placement

- **`--org`** is a flag on resource subcommands (`database`, `branch`, `sql`, `api`, …). It is **not** on root `pscale` — `pscale --org …` fails.
- **`--format json`** is a global flag. It can go on `pscale` or on the subcommand.
- Commands with positional args (`sql`, `branch list`, …): put **positionals first**, then flags.

```bash
# Correct
pscale auth check --format json
pscale org list --format json
pscale database list --org <org> --format json
pscale branch list <database> --org <org> --format json
pscale sql <database> <branch> --org <org> --format json --query "SELECT 1"

# Also valid — global --format
pscale --format json database list --org <org>

# Wrong — unknown flag: --org
pscale --org <org> database list --format json
```

## Workflow

1. **Guide** — if this file is not already in your context, load the skill:

   ```bash
   pscale --skill
   ```

2. **Auth** — check before anything else:

   ```bash
   pscale auth check --format json
   ```

   `"status": "ok"` and `"authenticated": true` with no blocking `issues` means proceed. `"status": "action_required"` exits non-zero — log in, pick an org, or fix credentials (see `issues` and `next_steps`).

3. **Login** (when not authenticated):

   ```bash
   pscale auth login --format json
   ```

   Pending JSON is written to **stderr** while waiting; **stdout** has a single final JSON object when login completes (`status: ok` or `action_required` if org setup fails after credentials are saved). Fields include `verification_url`, `user_code`, and `browser_opened`. Open `verification_url` manually if the browser does not open. Do not retry login in a loop without browser access.

4. **Organization** — use `"organization"` from `auth check`, ask the user, or list orgs:

   ```bash
   pscale org list --format json
   ```

   Pass `--org <org>` on resource commands (`database`, `branch`, `sql`, `api`, …). Not on `org list`.

   Organization settings:

   ```bash
   pscale org update --org <org> --format json --billing-email billing@example.com
   pscale org update --org <org> --format json --idp-managed-roles=false
   pscale org update --org <org> --format json --idp-sso-managed-roles=true
   pscale org update --org <org> --format json --spend-alert=true --spend-alert-amount 2500
   pscale org update --org <org> --format json --spend-alert=false
   ```

   Organization members (email or the USER_ID from list):

   ```bash
   pscale org member list --org <org> --format json
   pscale org member list --org <org> --format json --page 2 --per-page 25
   pscale org member show user@example.com --org <org> --format json
   pscale org member update user@example.com --org <org> --format json --role member
   pscale org member remove user@example.com --org <org> --format json --force
   ```

   Only org admins can change another member's role or remove someone else. Nobody can change their own role. `--role` is a built-in name (`admin`, `member`, or `analyst`) or a custom role slug.

   Organization custom roles (identified by slug). `--permissions` is repeatable or comma-separated and must include `show_organization`. Delete needs `--force` in JSON:

   ```bash
   pscale org custom-role list --org <org> --format json
   pscale org custom-role list --org <org> --format json --page 2 --per-page 25
   pscale org custom-role show <slug> --org <org> --format json
   pscale org custom-role create --org <org> --format json --name "Billing admin" --permissions show_organization,show_invoice
   pscale org custom-role update <slug> --org <org> --format json --name "Billing admin" --description "Can view billing" --permissions show_organization,show_invoice
   pscale org custom-role delete <slug> --org <org> --format json --force
   ```

   Organization SSO (admin session, or a token with `manage_sso`). Disable, directory disable, and domain delete need `--force` in JSON. Success JSON includes `next_steps`. Configure, directory enable, and domain verify return `portal_url` and `browser_opened`; if `browser_opened` is false, open `portal_url`. `enable` JSON includes `domain_verification_url` when present. `domain verify` does not return a domain id. Prefer `domain verify --wait`: it prints the portal URL, polls `domain list` until a new domain id appears, then polls `domain show` until that domain is verified or failed. Without `--wait`, open `portal_url`, then `domain list` and `domain show <domain-id>` to check state. `--idp-sso-managed-roles` is for SSO profile roles; `--idp-managed-roles` is for directory sync roles. They are mutually exclusive: enabling one turns the other off, and enabling both in one call is rejected.

   ```bash
   pscale org sso show --org <org> --format json
   pscale org sso enable --org <org> --format json
   pscale org sso configure --org <org> --format json
   pscale org sso disable --org <org> --format json --force
   pscale org sso directory enable --org <org> --format json
   pscale org sso directory disable --org <org> --format json --force
   pscale org sso domain list --org <org> --format json
   pscale org sso domain show <domain-id> --org <org> --format json
   pscale org sso domain verify --org <org> --format json
   pscale org sso domain verify --org <org> --format json --wait
   pscale org sso domain delete <domain-id> --org <org> --format json --force
   pscale org sso changes --org <org> --format json
   pscale org sso changes --org <org> --format json --kind role --exclude-no-changes
   pscale org sso changes --org <org> --format json --user-id <user-id>
   ```

   `org sso changes` lists role and team changes from SSO sign-in and directory
   sync in the last 90 days (cursor pagination: `--starting-after`,
   `--ending-before`, `--limit`). `--kind` is `role` or `team`. Tokens need SSO
   management and member read access; a signed-in member can pass their own
   `--user-id`.

Organization teams and team members:

```bash
pscale org team list --org <org> --format json
pscale org team list --org <org> --format json --page 2 --per-page 25
pscale org team show <team-id-or-name> --org <org> --format json
pscale org team create --name <name> --description <description> --org <org> --format json
pscale org team update <team> --name <name> --description <description> --org <org> --format json
pscale org team delete <team> --org <org> --format json --force
pscale org team member list <team> --org <org> --format json
pscale org team member list <team> --org <org> --format json --page 2 --per-page 25
pscale org team member add <team> <email-or-id> --org <org> --format json
pscale org team member remove <team> <email-or-id> --org <org> --format json --force
```

Team identifiers may be IDs, names, or slugs. Team and membership deletion requires approval before using `--force`. SSO/directory-managed teams cannot be updated, deleted, or have members added or removed through the API.

Organization and database approval requests (second-admin actions such as
deleting a database). A request stays open for 72 hours; cancel your own to
withdraw it. Cancel needs `--force` in JSON:

```bash
pscale org approval-request list --org <org> --format json
pscale org approval-request cancel <id> --org <org> --format json --force
pscale database approval-request list <database> --org <org> --format json
pscale database approval-request cancel <database> <id> --org <org> --format json --force
```

Authentication attempts as a live NDJSON stream. One-shot JSON is
`{data, next_cursor, has_more}`. `--cursor` cannot combine with `--start-at`.
`--follow` keeps polling (5 requests/minute/org); without `--cursor` or
`--start-at` it starts one minute ago. Rows appear about a minute after they
are recorded.

```bash
pscale audit-log auth-attempts list --org <org> --format json --start-at 2026-07-22T11:00:00Z
pscale audit-log auth-attempts list --org <org> --format json --cursor <next_cursor>
pscale audit-log auth-attempts list --org <org> --format json --follow
```

5. **Discover resources** before SQL:

   ```bash
   pscale database list --org <org> --format json
   pscale database regions list <database> --org <org> --format json
   pscale database read-only-regions list <database> --org <org> --format json
   pscale database event list <database> --org <org> --format json --type branch.ready
   pscale branch list <database> --org <org> --format json
   ```

   `database regions list` returns the regions available to that database for
   its engine. `database read-only-regions list` returns configured Vitess
   read-only regions for the database's default branch. `database event list`
   requires `--type` (webhook event names; see `pscale webhook event-types`).

6. **Query** (read-only default):

   ```bash
   pscale sql <database> <branch> --org <org> --format json --query "SELECT 1"
   ```

## Cloudflare-billed databases

To create a database billed to a Cloudflare account, Cloudflare must mint an HMAC billing proof. Pass the JSON proof directly:

```bash
pscale database create <database> --org <org> --format json \
  --cloudflare-billing '{"account_id":"<cloudflare_account_id>","timestamp":"<unix_timestamp>","signature":"<hmac_hex>"}'
```

For automation, pass `@-` to read the proof from stdin so the signature is not exposed in process arguments:

```bash
printf '%s' "$CLOUDFLARE_BILLING_JSON" | \
  pscale database create <database> --org <org> --format json --cloudflare-billing @-
```

The CLI does not mint the signature. The JSON object must contain non-empty `account_id`, `timestamp`, and `signature` strings.

## Flags

| Flag | Purpose |
|------|---------|
| `--format json` | JSON on stdout |
| `--org <org>` | Organization (on resource subcommands only) |
| `--api-url` | Non-production API base URL — pass on every command when not using production |
| `--cloudflare-billing` | Cloudflare billing proof JSON on `database create`; pass `@-` to read it from stdin |

## JSON errors

With `--format json`, any command that fails prints exactly one JSON envelope on **stdout**:

```json
{
  "status": "error",
  "error": "human-readable message",
  "issues": [{ "code": "NOT_FOUND", "message": "human-readable message" }],
  "next_steps": ["pscale org list --format json", "pscale database list --org <org> --format json"]
}
```

- `status` is `"error"` or `"action_required"`. `action_required` means an agent can recover by following `next_steps` (log in, ask the user for approval, fix the invocation). Exit code is `1` for `action_required` and `2` for `error`.
- `issues[].code` is stable and machine-readable; branch on it, not on message text.
- `next_steps` are concrete commands or instructions, ordered by likelihood.

Some commands add fields to this envelope (for example `query_kind` on destructive SQL or `migration_id` on imports) but `status`, `issues`, and `next_steps` are always present on failure.

| Code | Meaning |
|------|---------|
| `NO_AUTH` | Not authenticated or token expired; run `pscale auth login --format json` |
| `AUTH_INVALID` | Stored credentials rejected by the API; log in again |
| `SERVICE_TOKEN_INVALID` | Service token id/secret rejected; verify the values |
| `NO_ORG` | Authenticated but no organization configured |
| `INVALID_FLAG_PLACEMENT` | `--org` was passed on `pscale` root; move it to the subcommand |
| `INVALID_USAGE` | Missing arguments or required flags; the message names them |
| `UNKNOWN_COMMAND` | Command does not exist; check `pscale --help` |
| `UNKNOWN_FLAG` | Flag does not exist on this command; check `--help` |
| `TTY_REQUIRED` | Command needs an interactive terminal; use the JSON alternative in `next_steps` |
| `CONFIRMATION_REQUIRED` | Destructive or gated action; ask the user, then re-run with `--force` |
| `DESTRUCTIVE_SQL` | Query would delete data or schema; ask the user, then re-run with `--force` |
| `NOT_FOUND` | Org, database, branch, or resource does not exist; run the discovery commands |
| `NETWORK_ERROR` | Transport-level failure; check connectivity and `--api-url`, then retry |
| `COMMAND_FAILED` | Unclassified failure; read `error` and rule out auth first |

## Authentication

`pscale auth login` stores credentials in the OS keychain; agents on the same machine reuse them.

Headless / CI: pass `--service-token-id` and `--service-token` on the subcommand that needs auth.

## SQL

Non-interactive queries. Default **`--role` is `reader`** (unlike `pscale shell`, which defaults to admin). Use `pscale shell` for interactive sessions.

```bash
# Read (default)
pscale sql <database> <branch> --org <org> --format json --query "SELECT 1"

# Read from replica
pscale sql <database> <branch> --org <org> --format json --replica --query "SELECT 1"

# Postgres or Neki — optional --dbname (default postgres)
pscale sql <database> <branch> --org <org> --format json --query "SELECT 1"

# MySQL multi-keyspace — optional --keyspace (default @primary)
pscale sql <database> <branch> --org <org> --format json --keyspace <keyspace> --query "SELECT 1"
```

| Flag | Purpose |
|------|---------|
| `--role` | `reader` (default), `writer`, `readwriter`, `admin` — same names as `pscale shell` |
| `--replica` | Route reads to replicas |
| `--dbname` | Postgres or Neki database name (default `postgres`) |
| `--keyspace` | MySQL keyspace (default `@primary`); may include a shard and tablet type: `mykeyspace/-80`, `mykeyspace/-80@replica` |
| `--force` | Allow destructive SQL after explicit user approval |

**`--role` by engine** (same as `pscale shell`; Neki uses the Postgres behavior):

| `--role` | MySQL (Vitess) | PostgreSQL |
|----------|----------------|------------|
| `reader` | Branch password, reader role | Ephemeral role inheriting `pg_read_all_data` |
| `writer` | Branch password, writer role | Role inheriting `pg_write_all_data` |
| `readwriter` | Branch password, readwriter role | Role inheriting read + write |
| `admin` | Branch password, admin role | Role inheriting `postgres` |

### Destructive SQL

`DELETE`, `DROP`, and `TRUNCATE` anywhere in a query are blocked by default (word match, not substring — `deleted_at` is fine). Returns `"status": "action_required"` with `"query_kind": "destructive"`.

1. Ask the user to approve the query.
2. Re-run with `--force` only after they approve:

```bash
pscale sql <database> <branch> --org <org> --format json --force --query "DELETE FROM ..."
```

Never use `--force` without explicit user approval.

### SQL JSON

Success: `status`, `database`, `branch`, `kind` (`mysql` or `postgresql`), `role`, `row_count`, `columns`, `rows`; `replica` when `--replica` was used.

MySQL may return synthetic column names (e.g. `:vtg1 /* INT64 */`). PostgreSQL may use names like `?column?`.

Error: one JSON object on stdout with `status: "error"`, `error`, `issues`, and `next_steps` (see JSON errors above).

Destructive SQL without `--force`: `status: "action_required"`, `query_kind: "destructive"`, `issues`, and `next_steps` (includes `--force` retry command).

## Branch logs

`pscale logs` queries recent logs for a PostgreSQL or Neki branch. It obtains a signed logs URL from the API and prints parsed entries; API credentials are not sent to the signed logs host.

```bash
# Last hour from the primary server (default)
pscale logs <database> <branch> --org <org> --format json

# Search errors across the last six hours
pscale logs <database> <branch> --org <org> --format json --period 6h --level ERROR --query "connection refused"

# Query an exact ISO 8601 time range
pscale logs <database> <branch> --org <org> --format json --from <RFC3339> --to <RFC3339>

# Query selected Neki shards and pods
pscale logs <database> <branch> --org <org> --format json --shard <shard> --server <pod>

# Fetch the next page (100 entries per page by default)
pscale logs <database> <branch> --org <org> --format json --page 2
```

| Flag | Purpose |
|------|---------|
| `--query` | Text or LogsQL expression; pipeline stages after `\|` are preserved |
| `--period` | `15m`, `1h` (default), `3h`, `6h`, `12h`, `1d`, `7d`, or `8d` |
| `--from` | Start of a custom ISO 8601 time range; must be used with `--to` and cannot be combined with `--period` |
| `--to` | End of a custom ISO 8601 time range; must be used with `--from` and cannot be combined with `--period` |
| `--level` | Comma-separated or repeatable `DEBUG`, `INFO`, `WARNING`, or `ERROR` filters |
| `--server` | Comma-separated or repeatable server filters; `primary` (default) selects the primary role, other values select pod names |
| `--shard` | Comma-separated or repeatable Neki shard filters |
| `--limit` | Maximum entries per page (default `100`) |
| `--page` | Page number; translated to a LogsQL offset (default `1`) |

Human output prints one event per line as `<time> <level> <message>`, escaping embedded newlines and tabs. Success JSON is an array of parsed entries with `time`, `level`, `message`, `role`, `shard`, `container`, `availability_zone`, `pod`, `stream_id`, and `raw_message`. Malformed individual log lines are skipped. PostgreSQL and Neki branches are supported; other engines return `NOT_FOUND` from the signature endpoint.

## Metrics

Query historical or current branch metrics through the public metrics API:

```bash
pscale metrics show <database> <branch> --org <org> --format json --metric queries --metric latency_p99 --period 1h
pscale metrics instant <database> <branch> --org <org> --format json --metric planetscale_volume_usage_percentage
pscale metrics show <database> <branch> --org <org> --format json --metric planetscale_primary_pods_cpu_util_percentages --config-profile <profile>
pscale metrics show <database> <branch> --org <org> --format json --metric planetscale_neki_router_queries --router <router>
pscale metrics report <database> <branch> --org <org> --format json --period 1d
pscale metrics queries <database> <branch> --org <org> --format json --metric latency_p99 --fingerprint <fingerprint> --keyspace <keyspace> --period 1h
pscale metrics tables <database> <branch> --org <org> --format json
pscale metrics keyspace-tables <database> <branch> --org <org> --format json
pscale metrics tablets <database> <branch> --org <org> --format json --metric replication_lag --period 1h
pscale metrics tablets instant <database> <branch> --org <org> --format json --metric replication_lag
pscale metrics tags <database> <branch> --org <org> --format json --metric queries --tag-set Busername=alice --tag-set Busername=bob --period 1h
```

- `--metric` is required for series and instant commands and may be repeated or comma-separated.
- Specialized query, tablet, and tag metrics accept the filters exposed by their API endpoints. `--metric` and `--query-id` may be repeated or comma-separated. `--tag-set` is repeated for independent series; comma-separate keys inside one set (`Busername=alice,Senv=production`). Tag keys need the Insights type prefix from `insights tags`.
- `metrics queries` requires a query selector. Use `--fingerprint` with `--keyspace`, or `--query-id` as `<fingerprint>-<keyspace>`. The short `id` from `insights queries` is not a query pattern ID.
- `metrics tags` requires at least one `--tag-set`. `--budget-id` and `--rule-id` apply only to the `traffic_control_warnings` and `traffic_control_throttled` metrics.
- `metrics tablets --workflow` applies only to `--metric vreplication_lag` and must name an existing workflow on the branch.
- Filters that match nothing return zero-filled series rather than an empty response, so check the point values, not the series count.
- `metrics tables` and `metrics keyspace-tables` preserve the untyped storage-metrics API response in JSON.
- `metrics report` detects whether the database uses MySQL, PostgreSQL, or Neki and queries a curated set of performance sections. Neki sections include shard-grained resource metrics and router query/latency series. It supports `--period`, custom `--from`/`--to` ranges, and `--steps`; JSON returns a composite report and CSV includes the section name on each row.
- Historical queries support `--period`, or a custom `--from`/`--to` ISO 8601 range, plus `--steps` and dimension filters such as `--tablet-type`, `--keyspace`, `--shard`, `--role`, `--pod`, and `--pods`.
- JSON preserves the API response: historical results contain `start_date`, `end_date`, `interval`, and `series`; each series contains `metric`, `label`, `labels`, and `[Unix timestamp, value]` points. Instant results contain current values grouped by their dimensions.
- Human output summarizes each historical series with latest/min/average/max values and a sparkline. CSV flattens historical samples or instant values to one row each.

## Diagnostics: insights + inspect

Two complementary read-only surfaces. When diagnosing database health or performance, **check both** — they see different things.

**`pscale insights`** — server-side analysis computed from production traffic (works even when you can't or don't want to connect to the database):

```bash
pscale insights queries <database> <branch> --org <org> --format json --sort totalTime   # top queries; sorts: totalTime, count, p99Latency, rowsRead, rowsReadPerReturned, errorCount, ...
pscale insights queries samples <database> <branch> <fingerprint> --org <org> --format json --keyspace <keyspace>  # recent executions; keyspace from queries list
pscale insights queries traffic-budgets <database> <branch> <fingerprint> --org <org> --format json --keyspace <keyspace> --page <n> --per-page <n>  # traffic budgets affecting a query fingerprint
pscale insights queries show <database> <branch> <query-id> --org <org> --format json     # one execution; query-id comes from the samples list
pscale insights queries summary <database> <branch> <fingerprint> --org <org> --format json --keyspace <keyspace>  # aggregate stats for one query pattern
pscale insights errors <database> <branch> --org <org> --format json                     # failing queries with error messages
pscale insights errors show <database> <branch> <fingerprint> --org <org> --format json  # individual queries behind one error fingerprint (use error_fingerprint from the errors list)
pscale insights anomalies <database> <branch> --org <org> --format json                  # detected resource anomalies (CPU, memory, IOPS, rows)
pscale insights anomalies show <database> <branch> <id> --org <org> --format json        # one anomaly plus its correlated queries
pscale insights tags <database> <branch> --org <org> --format json                       # query tag keys (sqlcommenter / system); use names with summaries
pscale insights tags summaries <database> <branch> --org <org> --format json --tags username  # stats grouped by tag; names match the Insights UI Key picker
pscale insights recommendations <database> --org <org> --format json                     # schema recommendations with ready-to-apply DDL
pscale insights recommendations show <database> <number> --org <org> --format json        # one recommendation plus full DDL (number from list)
pscale insights recommendations dismiss <database> <number> --org <org> --format json --force  # dismiss a recommendation
pscale insights agent runs <database> <branch> --org <org> --format json                  # Insights Agent runs, newest first
pscale insights agent runs show <database> <branch> <number> --org <org> --format json    # one run with its stages and pull request
pscale insights agent runs create <database> <branch> --org <org> --format json --force --fingerprint <fingerprint> --keyspace <keyspace>  # review up to 5 slow queries
pscale insights agent runs create <database> <branch> --org <org> --format json --force --schema-recommendation <number>  # implement up to 5 recommendations
pscale insights agent runs create <database> <branch> --org <org> --format json --force --branch-tuning  # suggest cluster size, replica, and parameter changes
pscale insights agent runs create <database> <branch> --org <org> --format json --force --schema-recommendation <number> --wait  # block until the run finishes (default --wait-timeout 30m)
pscale insights agent runs cancel <database> <branch> <number> --org <org> --format json --force
pscale insights agent runs feedback <database> <branch> <number> --org <org> --format json --rating not_useful --reason too_risky --note "..."  # rate a completed run; --reason and --note optional
pscale insights agent suggestions <database> <branch> <number> --org <org> --format json  # a branch tuning run's suggestions
pscale insights agent suggestions accept <database> <branch> <number> <id>... --org <org> --format json --force
pscale insights agent suggestions dismiss <database> <branch> <number> <id> --org <org> --format json --force
pscale insights agent schedules <database> <branch> --org <org> --format json
pscale insights agent schedules update <database> <branch> <run-type> --org <org> --format json --enabled --frequency week --day-of-week 1 --time 03:00 --time-zone UTC
pscale branch query-patterns list <database> <branch> --org <org> --format json
pscale branch query-patterns show <database> <branch> <report-id> --org <org> --format json
pscale branch query-patterns delete <database> <branch> <report-id> --org <org> --format json --force
```

`queries show` takes an individual execution/sample `id`; `queries samples` and `queries summary` take a query `fingerprint`. These identifiers are not interchangeable. `queries summary` requires the keyspace from the queries list and accepts `--period`, or a paired `--from`/`--to` ISO 8601 range.

To fix a slow query or schema recommendation, offer `pscale insights agent runs create` with its `--fingerprint` and `--keyspace`, or `--schema-recommendation <number>`. Runs may open a pull request, so ask the user first, then pass `--force`. Runs take up to about 23 minutes. `--wait` polls until the run finishes and prints the finished run (JSON: the run object with `pull_request.url` and `html_url`). It exits non-zero when the run fails or is cancelled (the error includes `failure_message`), or does not finish within `--wait-timeout`; the run keeps going after a timeout, so follow it with `runs show`.

Branch tuning (`runs create --branch-tuning`) suggests cluster size, replica, and parameter changes. Accepting suggestions queues branch changes that may restart the database, so ask the user first, then pass `--force`.

`branch query-patterns download` generates a new report, waits, and writes CSV. Use list/show/delete for reports that already exist.

**`pscale inspect`** — live, point-in-time checks run over a direct connection (same credentials model as `pscale sql`, always read-only):

```bash
pscale inspect all <database> <branch> --org <org> --format json    # every applicable check, one report
pscale inspect <check> <database> <branch> --org <org> --format json
pscale inspect all <database> <branch> --org <org> --format json --shard <shard-id>   # Neki: pin one shard
pscale inspect locks <database> <branch> --org <org> --format json --router <router>  # Neki: pin a router group
```

Checks: `table-sizes`, `index-sizes`, `unused-indexes`, `redundant-indexes`, `seq-scans`, `long-running-queries`, `locks`, `outliers`, `calls`, `bloat`, `vacuum-stats`, `replication-slots`, `subscriptions`. Checks adapt per engine; ones that don't apply explain the alternative. JSON results include `next_steps` pointing at the matching `insights` command — follow them.

Caveats:
- Statistics are since last server restart and per-connection-target: on sharded Vitess databases they reflect a single shard's MySQL instance. Use `--keyspace` to pick a keyspace, or pin an exact shard with `--keyspace 'mykeyspace/-80'` (enumerate with `pscale sql <database> <branch> --org <org> --format json --query "SHOW VITESS_SHARDS"`; rows are `keyspace/shard`). On Neki, use `--shard` to pin a shard (list with `pscale branch shard list <database> <branch> --org <org> --format json`) or `--router` to pick a router group (`pscale branch router list`). Databases can have hundreds of shards — inspect one shard at a time rather than fanning out. On PostgreSQL, stats are scoped to one database (use `--dbname`; if CONNECT is denied, retry with `--role admin`).
- `outliers`/`calls` need `pg_stat_statements` on PostgreSQL; if missing, use `pscale insights queries` instead (no extension needed).
- Rule of thumb: start with `insights` (traffic-aware, historical), use `inspect` for live state (locks, in-flight queries) and physical layout (sizes, bloat, index usage).

## Vitess database throttler

Database-level default for future deploy request migrations (not per-DR, not tablet/vtctl):

```bash
pscale database throttler show <database> --org <org> --format json
pscale database throttler update <database> --org <org> --format json --ratio 25
pscale database throttler update <database> --org <org> --format json \
  --configuration main=10 --configuration sharded=40
```

`--ratio` is 0–95 (0 disables throttling; 95 is slowest). Use either `--ratio` or `--configuration keyspace=ratio`, not both. Vitess only.

## Vitess aggressive cutover

Database-level setting for future deploy requests (not the same as `deploy-request force-cutover`, and not the same as `deploy-request create --aggressive-cutover`):

```bash
pscale database aggressive-cutover show <database> --org <org> --format json
pscale database aggressive-cutover enable <database> --org <org> --format json
pscale database aggressive-cutover disable <database> --org <org> --format json
```

Vitess only. See https://planetscale.com/docs/vitess/schema-changes/aggressive-cutover

## Vitess deploy requests (inspect + throttler)

Core lifecycle is already covered (`list/create/show/diff/review/deploy/apply/retry/unblock/update/cancel/close/revert/skip-revert`). `update` (`edit` is an alias) sets auto-apply, auto-delete-branch, and per-request aggressive cutover. `unblock` clears the queue after a failed deploy or revert (dashboard “Unblock deploy queue”); it is not `apply`. These inspect commands are read-only:

```bash
pscale deploy-request queue <database> --org <org> --format json                         # database deploy queue (first page)
pscale deploy-request operations <database> <number> --org <org> --format json           # per-table schema ops + progress
pscale deploy-request reviews <database> <number> --org <org> --format json              # existing reviews (create with review)
pscale deploy-request deployment <database> <number> --org <org> --format json           # deployment detail (cutover flags, queue state)
pscale deploy-request storage-check <database> <number> --org <org> --format json        # enough_storage / bytes needed
pscale deploy-request throttler show <database> <number> --org <org> --format json       # per-DR throttler ratios (not database throttler)
```

Throttler update mutates the deploy request (use after `throttler show`):

```bash
pscale deploy-request throttler update <database> <number> --org <org> --format json --ratio 25
pscale deploy-request throttler update <database> <number> --org <org> --format json \
  --configuration main=10 --configuration sharded=40
```

Alias: `pscale dr …` works the same. Vitess only. `--ratio` is 0–95 (0 disables throttling; 95 is slowest). Use either `--ratio` or `--configuration keyspace=ratio`, not both.

```bash
pscale deploy-request update <database> <number> --org <org> --format json --enable-auto-apply
pscale deploy-request update <database> <number> --org <org> --format json --auto-delete-branch=false
pscale deploy-request create <database> <branch> --org <org> --aggressive-cutover --format json
pscale deploy-request update <database> <number> --org <org> --format json --aggressive-cutover
pscale deploy-request update <database> <number> --org <org> --format json --aggressive-cutover=false
```

`--aggressive-cutover` opts this deploy request into aggressive cutover: Vitess kills blocking queries and transactions on the first cutover attempt instead of retrying for up to an hour. It does not change the database setting (`pscale database aggressive-cutover`) and other deploy requests are unaffected. Create sends `aggressive_cutover: true` only when the flag is set. Update sends `{ "enable": <bool> }` to `PUT .../deploy-requests/:number/aggressive-cutover`, including `enable: false` when `--aggressive-cutover=false` is passed. Unset flags are not sent. The opt-in can be changed while the deployment is `pending`, `ready`, `error`, `no_changes`, or `queued`. After submission the API rejects the update. `show`, `deployment`, and `queue` JSON include `deployment.aggressive_cutover`. Human `show` and `queue` tables include an `aggressive_cutover` column. This is not `deploy-request force-cutover`.

After a failed deploy or revert (`complete_error` / `complete_revert_error`), unblock the queue. This is not `apply` (gated cutover) and it cannot fix a deploy-check `error`:

```bash
pscale deploy-request unblock <database> <number> --org <org> --format json
```

Retry failed table operations on an in-progress deploy request. Only the failed tables are retried. The API rejects the call when the deploy is not in progress, when no operation has failed, or when a retry was already requested.

```bash
pscale deploy-request retry <database> <number> --org <org> --format json
```

## Vitess keyspaces

List and show keyspaces on a branch. Create an **internal** keyspace with `keyspace create`. Attach an existing MySQL database as an **external** keyspace on a **production** branch with `keyspace create-external`. `--source-database` is the remote MySQL database name, not the PlanetScale database. `--cluster-size` is optional; when omitted, PlanetScale chooses a size from the source storage. List external sizes with `pscale size cluster list --org <org> --format json --external`. Do not pass `--additional-replicas` or `--rdonly-replicas` for external keyspaces.

Ask the user for the source password; do not invent credentials. `--dry-run` checks connectivity and prints schema lint errors without creating the keyspace. A source can still be created when it connects, even if lint reports table-level errors.

```bash
pscale keyspace list <database> <branch> --org <org> --format json
pscale keyspace show <database> <branch> <keyspace> --org <org> --format json
pscale keyspace approval-request list <database> <branch> <keyspace> --org <org> --format json
pscale keyspace approval-request cancel <database> <branch> <keyspace> <id> --org <org> --format json --force
pscale size cluster list --org <org> --format json --external
pscale keyspace create-external <database> <branch> <keyspace> --org <org> --format json \
  --host <host> --source-database <remote-db> --username <user> --password <password> \
  --ssl-mode required --cluster-size PS_10E --wait
pscale keyspace create-external <database> <branch> <keyspace> --org <org> --format json \
  --host <host> --source-database <remote-db> --username <user> --password <password> \
  --ssl-mode required --dry-run
pscale keyspace resize <database> <branch> <keyspace> --org <org> --format json --cluster-size PS_20E
pscale keyspace resize <database> <branch> <keyspace> --org <org> --format json --rdonly-replicas 2  # 0 removes them
pscale keyspace resize status <database> <branch> <keyspace> --org <org> --format json
```

External create required flags: `--host`, `--source-database`, `--username`, `--password`, `--ssl-mode` (`disabled`, `preferred`, `required`, `verify_ca`, `verify_identity`). Default `--port` is `3306`.

Keyspace VTTablet and MySQL parameters: list them with current and default values, then change them with `parameters set`. Prefix each parameter with its namespace (`vttablet.` or `mysqld.`); `--reset` sets a parameter back to its default. Changes for both namespaces are submitted together and roll out to the keyspace; follow them with `parameters changes list`. Only one unfinished change per namespace can exist on a keyspace at a time.

```bash
pscale keyspace parameters list <database> <branch> <keyspace> --org <org> --format json
pscale keyspace parameters list <database> <branch> <keyspace> --org <org> --format json --namespace vttablet
pscale keyspace parameters set <database> <branch> <keyspace> --org <org> --format json \
  --parameters vttablet.vreplication-parallel-insert-workers=4 \
  --parameters vttablet.vreplication_max_time_to_retry_on_error=720h
pscale keyspace parameters set <database> <branch> <keyspace> --org <org> --format json \
  --reset vttablet.vreplication-parallel-insert-workers
pscale keyspace parameters changes list <database> <branch> <keyspace> --org <org> --format json
pscale keyspace parameters changes show <database> <branch> <keyspace> <change-id> --org <org> --format json
pscale keyspace parameters changes cancel <database> <branch> <keyspace> <change-id> --org <org> --format json
```

Branch VTGate parameters: list them with `branch vtgate parameters`, then change them with `branch vtgate update`. Prefix each parameter with `vtgate.`; `--reset` sets a parameter back to its default. The change rolls out to the branch's VTGates; follow it with `branch vtgate changes list`. Only one unfinished VTGate change can exist on a branch at a time. VTGate size and count are changed with `branch vtgate resize`, not `update`.

```bash
pscale branch vtgate parameters <database> <branch> --org <org> --format json
pscale branch vtgate update <database> <branch> --org <org> --format json \
  --parameters vtgate.max_memory_rows=500000 \
  --parameters vtgate.query-timeout=30000
pscale branch vtgate update <database> <branch> --org <org> --format json \
  --reset vtgate.query-timeout
pscale branch vtgate changes list <database> <branch> --org <org> --format json
pscale branch vtgate changes show <database> <branch> <change-id> --org <org> --format json
pscale branch vtgate changes cancel <database> <branch> <change-id> --org <org> --format json
```

## Vitess MoveTables

Copy tables between keyspaces with `pscale branch vtctld move-tables`. `pscale workflow` is deprecated; use `move-tables` instead. JSON output includes `next_steps` — follow those commands. Typical order: create the target keyspace (`keyspace create` or `keyspace create-external`), create the workflow, poll `status`, switch replica traffic, then primary traffic (ask the user first), then `complete --dry-run` and `complete` after approval. Create with `--auto-start=false` to leave streams stopped, then `start` when you are ready.

`--workflow` is the workflow name you choose. `--source-keyspace` and `--target-keyspace` are required on create. Pass `--tables t1,t2` or `--all-tables` (mutually exclusive). Omit `--cells`, or pass `--all-cells`, to select source tablets in every cell. `--cells` restricts that selection to the listed cells and cannot be combined with `--all-cells`. `list` without `--target-keyspace` returns workflows in every keyspace on the branch.

```bash
pscale branch vtctld move-tables list <database> <branch> --org <org> --format json
pscale branch vtctld move-tables list <database> <branch> --org <org> --format json --target-keyspace <target>
pscale branch vtctld move-tables create <database> <branch> --org <org> --format json \
  --workflow <workflow> --source-keyspace <source> --target-keyspace <target> --tables <table>
pscale branch vtctld move-tables create <database> <branch> --org <org> --format json \
  --workflow <workflow> --source-keyspace <source> --target-keyspace <target> --tables <table> --auto-start=false
pscale branch vtctld move-tables start <database> <branch> --org <org> --format json \
  --workflow <workflow> --target-keyspace <target>
pscale branch vtctld move-tables stop <database> <branch> --org <org> --format json \
  --workflow <workflow> --target-keyspace <target>
pscale branch vtctld move-tables status <database> <branch> --org <org> --format json \
  --workflow <workflow> --target-keyspace <target>
pscale branch vtctld move-tables switch-traffic <database> <branch> --org <org> --format json \
  --workflow <workflow> --target-keyspace <target> --tablet-types REPLICA,RDONLY
pscale branch vtctld move-tables switch-traffic <database> <branch> --org <org> --format json \
  --workflow <workflow> --target-keyspace <target> --tablet-types PRIMARY --initialize-target-sequences
pscale branch vtctld move-tables reverse-traffic <database> <branch> --org <org> --format json \
  --workflow <workflow> --target-keyspace <target>
pscale branch vtctld move-tables complete <database> <branch> --org <org> --format json \
  --workflow <workflow> --target-keyspace <target> --keep-data=true --keep-routing-rules=false --dry-run
pscale branch vtctld move-tables cancel <database> <branch> --org <org> --format json \
  --workflow <workflow> --target-keyspace <target> --keep-data=false --keep-routing-rules=false
```

On `complete`, `--keep-data=true` keeps the source tables and `--keep-data=false` drops them. Always use `--keep-data=true` when the source is an external keyspace, since those tables are in the user's own database. If the source keyspace has been deleted or is unreachable, `complete` and `cancel` take `--ignore-source-keyspace` to finish without touching it; only use it after confirming the source is gone.

Always pass `--initialize-target-sequences` when switching `PRIMARY` traffic: it advances sequences in the target VSchema past existing IDs (needed for unsharded-to-sharded moves, or new inserts collide with existing rows) and is a no-op when none are defined.

Ask the user before `switch-traffic` with `PRIMARY`, `complete` without `--dry-run`, and `cancel`.

## Maintenance schedules (Vitess Enterprise)

Read-only visibility into planned maintenance windows for a Vitess database (Enterprise plans):

```bash
pscale maintenance list <database> --org <org> --format json
pscale maintenance show <database> <schedule-id> --org <org> --format json
pscale maintenance windows <database> <schedule-id> --org <org> --format json
```

`--org` is required. Schedules include next/last window times, frequency, and any pending Vitess/MySQL version updates. Vitess Enterprise only.

Each schedule names the branch it belongs to: `database_branch` (`id`, `name`, `created_at`, `updated_at`, `deleted_at`) in JSON, and the `branch` column in human and CSV output.

## Postgres branch changes (size, replicas, parameters) — Postgres only

`pscale branch resize` queues a single asynchronous **change request** for a Postgres branch covering cluster size, replica count, and configuration parameters in any combination. Track it with `resize status`; cancel it with `resize cancel` while queued.

```bash
# Read the parameter catalog first (names, current/default values, restart flags)
pscale branch parameters list <database> <branch> --org <org> --format json
pscale branch parameters list <database> <branch> --org <org> --format json --namespace pgconf

# Extensions available on the cluster image (not CREATE EXTENSION state)
pscale branch extensions list <database> <branch> --org <org> --format json

# Toggle an extension with "can_enable": true (not CREATE EXTENSION). This queues a
# branch change that may restart the database; warn the user first. Track it with
# resize status, or pass --wait (default timeout 10m; tune with --wait-timeout).
# Postgres only; Neki uses `branch config-profile extensions enable|disable`.
pscale branch extensions enable <database> <branch> <extension> --org <org> --format json
pscale branch extensions enable <database> <branch> <extension> --org <org> --format json --wait
pscale branch extensions disable <database> <branch> <extension> --org <org> --format json

# Default postgres role (read-only; reset-default rotates the password)
pscale role default <database> <branch> --org <org> --format json
pscale role reset-default <database> <branch> --org <org> --format json --force

# Create a role. Neki also accepts neki_viewer (with pg_read_all_data) and neki_operator (with postgres)
pscale role create <database> <branch> <name> --org <org> --format json --inherited-roles pg_read_all_data
pscale role create <database> <branch> <name> --org <org> --format json --inherited-roles neki_viewer,pg_read_all_data
pscale role create <database> <branch> <name> --org <org> --format json --inherited-roles neki_operator,postgres

# Role connection details for a branch replica, dedicated read replica, or PgBouncer
pscale role get <database> <branch> <role-id> --org <org> --format json --replica
pscale role get <database> <branch> <role-id> --org <org> --format json --dedicated-read-replica <replica-name>
pscale role get <database> <branch> <role-id> --org <org> --format json --bouncer <bouncer-name>

# Neki: router is a username suffix; replica and shard are libpq options on the URL
pscale role get <database> <branch> <role-id> --org <org> --format json --router <router>
pscale role get <database> <branch> <role-id> --org <org> --format json --replica
pscale role get <database> <branch> <role-id> --org <org> --format json --shard <shard_name>
pscale role get <database> <branch> <role-id> --org <org> --format json --replica --shard <shard_name> --router <router>

# Change parameters (repeat --parameters; keys are namespace.name)
pscale branch resize <database> <branch> --org <org> --format json --parameters pgconf.max_connections=200

# Combine size, replicas, and parameters into one change request
pscale branch resize <database> <branch> --org <org> --format json \
  --cluster-size PS_10_GCP_X86 --replicas 2 --parameters pgconf.max_connections=500

# Block until the change finishes (default timeout 10m; tune with --wait-timeout)
pscale branch resize <database> <branch> --org <org> --format json --parameters pgconf.work_mem=64MB --wait

# Inspect the latest change request / cancel a queued one
pscale branch resize status <database> <branch> --org <org> --format json
pscale branch resize cancel <database> <branch> --org <org> --format json
```

- At least one of `--cluster-size`, `--replicas`, or `--parameters` is required.
- Neki `--inherited-roles` may include `neki_viewer` (must also include `pg_read_all_data`) and `neki_operator` (must also include `postgres`). The API rejects those pairings if the required role is missing.
- `--replica`, `--dedicated-read-replica`, and `--bouncer` are mutually exclusive. `--dedicated-read-replica` and `--bouncer` are Postgres-only and cannot combine with `--router` or `--shard`. The deprecated `--read-only-replica` flag is a compatibility alias for `--dedicated-read-replica`. On Neki, `--replica`, `--shard`, and `--router` can be combined. `--router` rewrites `username` to `user|<name>`. `--replica` and `--shard` set `options` (`-c __neki.target=REPLICA`, `-c __neki.shard=…`) and add them to `database_url`. List names with `pscale branch router list` and `pscale branch shard list` (use the shard name, not the API id).
- `--parameters` values are validated against the changeable parameters in the catalog before submission; parameters that don't exist or can't be changed fail fast. Parameters with `"restart": true` in the catalog restart the database when applied — surface this to the user before changing them.
- Change request `state` is one of `queued`, `pending`, `resizing`, `completed`, `canceled`. Only `completed` and `canceled` are terminal. Without `--wait`, poll `resize status` instead of assuming completion.
- A no-op (branch already matches the requested configuration) prints `{"result": "no_change", "branch": "<branch>"}` in JSON mode instead of a change request.
- `resize cancel` prints `{"result": "canceled", "branch": "<branch>"}` in JSON mode.
- MySQL databases are rejected: use `pscale keyspace resize` for Vitess keyspaces.

## PostgreSQL version discovery

```bash
pscale org postgres-versions --org <org> --format json
pscale org postgres-versions --org <org> --engine neki --format json
pscale branch postgres-versions <database> <branch> --org <org> --format json
```

The organization command lists versions from the default update channel for each engine. Use `--engine neki` or `--engine postgresql` to select one. The branch command uses the engine and update channel of the existing branch. Results include the full version, `default`, `default_for_major_version`, and `preview`.

## Postgres dedicated read replicas

Dedicated read replicas provide dedicated regional capacity for Postgres
queries that can tolerate replication lag. They are separate from the replicas
in the primary branch cluster and from Vitess read-only regions.

```bash
pscale dedicated-read-replica list <database> <branch> --org <org> --format json
pscale dedicated-read-replica show <database> <branch> <name> --org <org> --format json
pscale dedicated-read-replica create <database> <branch> <name> --region <region> --org <org> --format json
pscale dedicated-read-replica create <database> <branch> <name> --region <region> --replicas 2 --cluster-size PS_10_GCP_X86 --org <org> --format json
pscale dedicated-read-replica update <database> <branch> <name> --replicas 3 --org <org> --format json
pscale dedicated-read-replica update <database> <branch> <name> --cluster-size PS_20_GCP_X86 --parameters pgconf.max_connections=300 --org <org> --format json
pscale dedicated-read-replica delete <database> <branch> <name> --org <org> --format json --force
pscale dedicated-read-replica detach <database> <branch> <name> --org <org> --format json --force
pscale dedicated-read-replica upgrade <database> <branch> <name> --major-version 18 --org <org> --format json --force
```

- `create` requires a name and `--region`. The API defaults to one instance and the primary cluster size when `--replicas` and `--cluster-size` are omitted.
- `show`, `update`, `delete`, `detach`, and `upgrade` identify the dedicated read replica by name.
- `update` requires at least one of `--replicas`, `--cluster-size`, or repeatable `--parameters namespace.name=value`. Parameter values must be greater than or equal to the primary's corresponding values.
- Creating and updating dedicated read replicas is asynchronous; inspect `state` and `ready` in the returned object or with `list`.
- `upgrade` detaches the dedicated read replica into a new branch with the same name, then upgrades that branch to `--major-version`. The upgrade continues after the command returns; check it with `pscale branch show`.
- `delete`, `detach`, and `upgrade` require explicit approval before using `--force`.
- `read-only-replica` remains available as a backwards-compatible command alias. It prints a deprecation warning on stderr; stdout is unchanged.
- PostgreSQL only. For Vitess/MySQL, use `pscale keyspace read-only-regions`.

## Postgres switchovers

`pscale branch switchover` moves the primary of a Postgres branch to a replica. It is Postgres-only; Vitess/MySQL databases are rejected before any API call.

```bash
# Promote an automatically selected replica
pscale branch switchover <database> <branch> --org <org> --format json

# Promote a specific replica (names from `pscale branch infra`)
pscale branch switchover <database> <branch> --org <org> --format json --candidate <replica-name>

# List switchovers for a branch (supports --page and --per-page)
pscale branch switchover list <database> <branch> --org <org> --format json

# Show current status and details for one switchover
pscale branch switchover show <database> <branch> <id> --org <org> --format json
```

- The command returns the created switchover (`id`, `state`, `method`) and exits; it does not wait. A fresh switchover is `pending` and `method` is empty until the operator picks one.
- `method` is `switchover` (replica promoted) for branches with replicas, or `restart` for single-node branches, which are restarted in place and unreachable while they come back. Warn the user before running this against a single-node branch.
- Writes are briefly interrupted while the switch completes. A branch accepts one switchover at a time.
- A switchover that ends in `failed` has an unconfirmed outcome: the primary may still have moved and nothing is rolled back. Check the current primary with `pscale branch infra <database> <branch> --org <org> --format json` before retrying.
- `--candidate` is rejected for branches without replicas. Poll status with `pscale branch switchover show <database> <branch> <id> --org <org> --format json`.

## Postgres PgBouncer restarts

`pscale pgbouncer restart` restarts a dedicated PgBouncer one instance at a time. Pass `primary` as the name to restart the primary's local PgBouncer. Postgres only.

```bash
pscale pgbouncer restart <database> <branch> <name> --org <org> --format json --force
pscale pgbouncer restart <database> <branch> primary --org <org> --format json --force --wait

# Latest restart, or one restart by id
pscale pgbouncer restart status <database> <branch> <name> --org <org> --format json
pscale pgbouncer restart status <database> <branch> <name> <restart-id> --org <org> --format json
```

- Ask the user before running `restart`. Each instance drains for up to two minutes, then closes any remaining connections and interrupts their in-flight transactions.
- JSON output requires `--force`. Without `--wait`, the command returns the restart (`id`, `state`) and exits. `--wait` polls until the restart finishes or `--wait-timeout` expires (default 30m). A timeout leaves the restart running. JSON returns `action_required` with code `PGBOUNCER_RESTART_WAIT_TIMEOUT` and exits 1. Poll `restart status` instead of starting another restart.
- A `failed` or `canceled` restart prints a JSON error with code `PGBOUNCER_RESTART_FAILED` or `PGBOUNCER_RESTART_CANCELED` and exits 2. A failed restart may have restarted some instances; nothing is rolled back.
- After a restart is created, `--wait` errors include its `id`, `state`, and a `restart status` next step. Check its status before starting another restart.
- `restart status` without an id prints `[]` when the PgBouncer has never been restarted.

## Branch maintenance

`pscale branch maintenance run` upgrades a Postgres or Neki branch to the latest cluster image. This is how regular version bumps, bugfixes, and quality-of-life improvements reach a branch right away. On Postgres, PlanetScale also schedules some updates in the branch's maintenance window (see the sections below).

```bash
# Run maintenance now
pscale branch maintenance run <database> <branch> --org <org> --format json

# Also upgrade to the latest PostgreSQL minor version
pscale branch maintenance run <database> <branch> --org <org> --format json --update-postgres-minor-version
```

- The upgrade is applied to the replicas first, followed by a switchover from the old primary to an upgraded replica. That failover leads to a short period of database unavailability (seconds) and terminates all direct connections. A branch running a single instance has no replica to switch over to and is unavailable until it comes back. Warn the user before running this.
- The command returns `{"result": "maintenance started", "database": "<database>", "branch": "<branch>"}` and exits; it does not wait. Check progress with `pscale branch infra <database> <branch> --org <org> --format json`.
- Rejected while a change request from `pscale branch resize` is still in progress — check `pscale branch resize status` first.
- `--update-postgres-minor-version` is rejected when the branch is already on the latest minor version or the upgrade is unavailable for it.
- Postgres and Neki only; Vitess/MySQL databases are rejected before any API call.
- See https://planetscale.com/docs/postgres/operations-philosophy

### Maintenance window (Postgres only)

A Postgres branch can have a weekly maintenance window: the day and hour, in UTC, when scheduled maintenance is allowed to start. `window show` reads it and `window set` moves it.

```bash
pscale branch maintenance window show <database> <branch> --org <org> --format json
pscale branch maintenance window set <database> <branch> --org <org> --format json --day sunday --hour 3
pscale branch maintenance window set <database> <branch> --org <org> --format json --hour 14
```

- `--day` is a day name (`sunday` to `saturday`) or a number from `0` (Sunday) to `6` (Saturday). `--hour` is `0`-`23`. Both are UTC. At least one is required; a flag that is omitted keeps its current value.
- JSON is the branch's maintenance schedule object, the same shape as `pscale maintenance show`: `day` (a number, `0` = Sunday), `hour`, `duration` (hours), `next_window_datetime`, and `database_branch`.
- `set` returns the schedule unchanged, without updating anything, when the window already has the requested day and hour.
- The API refuses a change while the window is open, and when maintenance already scheduled for the branch could no longer run before its deadline. The refusal message is returned as the error; do not retry it unchanged.
- The window is addressed by branch name; there is no schedule ID to pass.
- Fails with `maintenance windows are not available for database <database>` when the database does not have maintenance windows, and with `branch <branch> in database <database> has no maintenance window` when the branch has none.
- Postgres only; Vitess/MySQL and Neki databases are rejected before any API call. `set` needs `write_database` on a service token.

### Maintenance events (Postgres only)

A maintenance event is an update PlanetScale has scheduled for a Postgres branch, such as an image update that restarts it. It runs in the branch's maintenance window and must run by its deadline (`not_after`).

```bash
# List events for a branch, latest scheduled time first (supports --page and --per-page)
pscale branch maintenance event list <database> <branch> --org <org> --format json
pscale branch maintenance event list <database> <branch> --org <org> --format json --state scheduled

# Show one event, including the times it can be rescheduled to
pscale branch maintenance event show <database> <branch> <id> --org <org> --format json

# Move an event to one of its available times
pscale branch maintenance event reschedule <database> <branch> <id> --org <org> --format json --to <RFC3339>
```

- Fields: `id`, `state`, `what`, `why`, `expected_impact`, `scheduled_at`, `not_after`, `completed_at`, `reschedules_remaining`, `branch`, and `available_times`.
- `state` is `scheduled`, `in_progress`, `completed`, `canceled`, or `expired`. `--state` takes one of those values.
- `--to` is an RFC 3339 time (for example `2026-10-25T03:00:00Z`) and must be one of the event's `available_times`, which are upcoming openings of the branch's maintenance window before `not_after`. Read them from `event show` first. Any other time fails before the request and the error lists the valid times.
- An event with no `available_times` cannot be rescheduled right now, for example because it is no longer `scheduled`, has no reschedules left (`reschedules_remaining` is `0`), or its maintenance window is open.
- Rescheduling changes when the branch restarts. Ask the user before running `reschedule`.
- Moving the maintenance window with `window set` also moves the branch's scheduled events to the new window; check them with `event list` afterwards.
- `event list` fails with `maintenance events are not available for database <database>` when the database does not have maintenance events. `event show` and `event reschedule` report the event as not existing instead.
- Postgres only; Vitess/MySQL and Neki databases are rejected before any API call. `reschedule` needs `write_database` on a service token.

## Neki data topology

Neki branches expose their cluster-wide data topology through the branch resource:

```bash
# Read the cached data topology and its last synchronization time
pscale branch data-topology get <database> <branch> --org <org> --format json

# Show database, table, shard-group, shard-index, key-range, and shard relationships
pscale branch data-topology ls <database> <branch> --org <org> --format json

# Group the topology by physical shard and list the data hosted by each placement
pscale branch data-topology ls <database> <branch> --org <org> --shards --format json

# Replace the data topology using a JSON object from standard input
pscale branch data-topology update <database> <branch> --org <org> --format json < data-topology.json
```

- `ls` JSON output uses the topology's structured `databases`, `shard_groups`, and `shard_indexes` domains. Human output renders the relationships as a tree.
  The `--shards` option reverses the view to physical shard → shard-group key range → hosted data; its JSON output is keyed by shard UID and uses structured
  placements, key ranges, tables, reference tables, and sequences.
- `update` reads the topology from standard input.
- `--format json` controls command output; it does not describe the input format.
- The input must be a JSON object. Empty input, arrays, scalar values, and malformed JSON are rejected before the API request.
- `get` returns the API's cached topology with `synced_at`. When the cached value is stale, the API schedules a refresh asynchronously, so the response may briefly contain the previous topology.
- The command is only supported for Neki branches. Other branches return `NOT_FOUND`.

## Neki change requests

Use `pscale branch changes` to list, show, and cancel change requests across a Neki branch (admin, cluster, configuration profile, router, and sidecar). Per-resource `changes` commands still exist on those resources. Neki only.

```bash
# List every change, or filter by state and target
pscale branch changes list <database> <branch> --org <org> --format json
pscale branch changes list <database> <branch> --org <org> --format json --state pending --target-type admin
pscale branch changes list <database> <branch> --org <org> --format json --target-type config-profile --target-type sidecar --target-id <profile-id>

# Show one change or cancel a request that is still cancelable
pscale branch changes show <database> <branch> <change-id> --org <org> --format json
pscale branch changes cancel <database> <branch> <change-id> --org <org> --format json
```

- `--target-type` is `admin`, `cluster`, `config-profile`, `router`, or `sidecar`. Repeat or comma-separate to combine types. `--target-id` requires `--target-type`.
- `--state` may be repeated or comma-separated. `--period` and `--completed-at` match the per-resource change list filters.
- JSON preserves the API object, including resource-specific fields such as size and parameters. Human output shows id, state, target, name, and created time.
- `cancel` is rejected for maintenance and other uncancellable states. Ask the user before canceling.

## Neki shards

Use `pscale branch shard` to manage the physical shards of a Neki branch:

```bash
# List every shard, or focus the list on one configuration profile
pscale branch shard list <database> <branch> --org <org> --format json
pscale branch shard list <database> <branch> --org <org> --config-profile <profile> --format json

# Show one shard (includes whether it is the authoritative copy)
pscale branch shard show <database> <branch> <shard-id> --org <org> --format json

# Create shards in a configuration profile (--count defaults to 1)
pscale branch shard create <database> <branch> --org <org> --config-profile <profile> --count 2 --format json

# Move existing shards to a configuration profile
pscale branch shard assign <database> <branch> <shard-id>... --org <org> --config-profile <profile> --format json

# Set or clear a shard's display name
pscale branch shard update <database> <branch> <shard-id> --org <org> --display-name reporting --format json
pscale branch shard update <database> <branch> <shard-id> --org <org> --display-name "" --format json

# Delete after explicit user approval
pscale branch shard delete <database> <branch> <shard-id> --org <org> --force --format json
```

- `list` and `show` include `authoritative` — whether the shard is the authoritative copy from the branch data topology.
- `list` accepts `--query`, `--page`, and `--per-page`. Use `--exclude-config-profile <profile>` to omit shards assigned to one profile.
- `assign` returns one result per shard with `status` set to `assigned`, `unchanged`, or `failed`. A response can contain both successful and failed assignments, so inspect every result.
- Assigning a shard reconciles it toward the target configuration profile's infrastructure settings.
- `delete` is destructive. Ask the user to approve the exact shard before adding `--force`.

## Neki external shards

Use `pscale branch external-shard` to attach Postgres databases outside the Neki cluster to a Neki branch. Each external shard connects through a sidecar. `<shard>` is an external shard ID or name.

```bash
pscale branch external-shard list <database> <branch> --org <org> --format json
pscale branch external-shard show <database> <branch> <shard> --org <org> --format json

# Connect to any Postgres server; read the password from stdin
printf '%s' "$PASSWORD" | pscale branch external-shard create <database> <branch> <name> --org <org> --format json \
  --primary-host <host> --primary-database <dbname> --primary-user <user> --primary-password @-

# Connect to a PlanetScale Postgres branch in the same organization
pscale branch external-shard create <database> <branch> <name> --org <org> --format json \
  --postgres-branch <postgres-database>/<postgres-branch> --postgres-dbname <dbname>

pscale branch external-shard update <database> <branch> <shard> --org <org> --format json --replicas 1 --cluster-size PS_20E_AWS_X86_NEKI
pscale branch external-shard update <database> <branch> <shard> --org <org> --format json --remove-replica

# Delete after explicit user approval
pscale branch external-shard delete <database> <branch> <shard> --org <org> --format json --force
```

- `create` needs either `--postgres-branch` or the `--primary-*` flags (`host`, `database`, `user`, `password`; `port` defaults to 5432). `--replica-*` adds an optional replica connection. Connections always use SSL.
- `--postgres-branch` is `<database>/<branch>` or a branch ID. PlanetScale creates a role for the external shard on that branch and deletes it with the shard. `--postgres-dbname` (default `postgres`) picks the database on that branch. A development Neki branch cannot connect to a production Postgres branch.
- `--primary-password` and `--replica-password` accept `@-` to read from stdin; only one of them can.
- `--replicas` is the number of sidecar replicas, `--cluster-size` the full external sidecar SKU name for the branch's cloud provider (for example `PS_20E_AWS_X86_NEKI`; short names like `PS-20E` are rejected; the default is `PS_10E` for that provider), and `--read-only` (create only) makes the primary sidecar read-only. Size and replica changes are applied asynchronously.
- `update` sends only the flags you pass. Changing a connection's host, port, user, or database also requires its password.
- `delete` is destructive. Ask the user to approve the exact external shard before adding `--force`. The external database is not changed.

## Neki configuration profiles

Use `pscale branch config-profile` to manage the infrastructure configuration shared by a set of Neki shards:

```bash
# Discover profiles and inspect the current default
pscale branch config-profile list <database> <branch> --org <org> --format json
pscale branch config-profile show <database> <branch> <profile> --org <org> --format json
pscale branch config-profile default <database> <branch> --org <org> --format json

# Create, duplicate, or update a profile
pscale branch config-profile create <database> <branch> <profile> --org <org> --cluster-size <size> --replicas 2 --format json
pscale branch config-profile create <database> <branch> <profile> --org <org> --read-only-replicas 2 --format json
pscale branch config-profile create <database> <branch> <profile> --org <org> --min-storage 10737418240 --max-storage 107374182400 --storage-autoscaling --format json
pscale branch config-profile duplicate <database> <branch> <profile> <new-name> --org <org> --format json
pscale branch config-profile update <database> <branch> <profile> --org <org> --cluster-size <size> --replicas 2 --format json
pscale branch config-profile update <database> <branch> <profile> --org <org> --read-only-replicas 0 --format json
pscale branch config-profile update <database> <branch> <profile> --org <org> --parameters pgconf.max_connections=200 --format json
pscale branch config-profile update <database> <branch> <profile> --org <org> --extensions=hll --parameters pgconf.hll.force_groupagg=on --format json
pscale branch config-profile update <database> <branch> <profile> --org <org> --extensions= --format json
pscale branch config-profile update <database> <branch> <profile> --org <org> --min-storage 21474836480 --storage-autoscaling=false --format json

# Select the default used for new shards
pscale branch config-profile set-default <database> <branch> <profile> --org <org> --format json

# Inspect available settings and asynchronous changes
pscale branch config-profile parameters <database> <branch> <profile> --org <org> --format json
pscale branch config-profile extensions <database> <branch> <profile> --org <org> --format json
pscale branch config-profile extensions enable <database> <branch> <profile> <extension> --org <org> --format json
pscale branch config-profile extensions disable <database> <branch> <profile> <extension> --org <org> --format json
pscale branch config-profile changes list <database> <branch> <profile> --org <org> --format json
pscale branch config-profile changes show <database> <branch> <profile> <change-id> --org <org> --format json
pscale branch config-profile changes cancel <database> <branch> <profile> <change-id> --org <org> --format json

# Run maintenance on one profile or several
pscale branch config-profile maintenance <database> <branch> <profile> --org <org> --format json
pscale branch config-profile maintenance <database> <branch> <profile> <profile> --org <org> --format json

# Delete after explicit user approval
pscale branch config-profile delete <database> <branch> <profile> --org <org> --force --format json
```

- Create and update flags are optional in the API request unless explicitly supplied. Repeat `--parameters namespace.name=value` to update multiple settings together.
- `duplicate` creates a profile on the same branch with the source profile's settings and customized parameters. Other parameters use their current defaults.
- `--read-only-replicas` sets the total number of read-only replicas per shard in the profile (0-8, excluding the primary and separate from `--replicas`). Creation defaults to zero; omit it on update to leave the count unchanged, or pass `--read-only-replicas 0` to remove them. Profile output includes `read_only_replicas`; change JSON includes that count and `previous_read_only_replicas`.
- `--extensions` replaces the enabled extension set. Omit it to leave extensions unchanged, or pass `--extensions=` to disable all customer-managed extensions. Do not combine it with preload library parameters.
- Storage flags are `--min-storage` and `--max-storage` in bytes, `--storage-autoscaling`, `--storage-iops`, and `--storage-throughput` (MiB/s). `list` and `show` include the current storage configuration.
- `parameters` accepts `--namespace`, `--extension`, and `--internal` filters.
- `extensions enable` / `extensions disable` toggle an extension that the catalog marks as enablable. Not every listed extension can be toggled.
- Updates may create asynchronous change requests. Use `changes list` to inspect their state and `changes show` to see human-readable before → after differences, including storage; `changes cancel` cancels a request that is still cancelable.
- `maintenance` upgrades one or more profiles to the latest image. It returns immediately; check profile `state` and `changes list` for progress. Warn the user about a short unavailability window before running it. Use `pscale branch maintenance run` to maintain every profile on the branch.
- `delete` is destructive. Ask the user to approve the exact configuration profile before adding `--force`.

## Neki routers

Use `pscale branch router` to manage router groups for a Neki branch.

```bash
# List routers, inspect one, and list available sizes
pscale branch router list <database> <branch> --org <org> --format json
pscale branch router show <database> <branch> <router> --org <org> --format json
pscale branch router sizes <database> <branch> --org <org> --format json

# Create or update a router
pscale branch router create <database> <branch> <router> --org <org> --size NKR-5 --replicas-per-cell 1 --format json
pscale branch router update <database> <branch> <router> --org <org> --size NKR-10 --replicas-per-cell 2 --format json
pscale branch router update <database> <branch> <router> --org <org> --autoscaling --max-replicas-per-cell 4 --target-cpu-utilization 70 --format json
pscale branch router update <database> <branch> <router> --org <org> --parameters router.replication-lag-tolerable-max=15m --format json

# Inspect asynchronous changes
pscale branch router changes list <database> <branch> <router> --org <org> --format json
pscale branch router changes show <database> <branch> <router> <change-id> --org <org> --format json
pscale branch router changes cancel <database> <branch> <router> <change-id> --org <org> --format json

# Delete after explicit user approval
pscale branch router delete <database> <branch> <router> --org <org> --force --format json
```

- `--size` is a billed SKU name (e.g. `NKR-5`). Underscores are also accepted. Use `router sizes` to list valid SKUs.
- Updates are applied asynchronously; check router `state` and `changes list` for progress. `changes show` prints human-readable before → after differences; `changes cancel` cancels a request that is still cancelable.
- `delete` is destructive. Ask the user to approve the exact router before adding `--force`.

## Neki sidecars

Use `pscale branch sidecar` to inspect and update the connection-pool sidecar for a Neki configuration profile. Sidecars are created and deleted with their profile; there is no create or delete command.

```bash
# List sidecars and inspect one (by sidecar ID or configuration profile name)
pscale branch sidecar list <database> <branch> --org <org> --format json
pscale branch sidecar show <database> <branch> <sidecar> --org <org> --format json

# Update parameters (repeat --parameters)
pscale branch sidecar update <database> <branch> <sidecar> --org <org> --parameters pgbouncer.default_pool_size=20 --format json

# Inspect available settings and asynchronous changes
pscale branch sidecar parameters <database> <branch> <sidecar> --org <org> --format json
pscale branch sidecar changes list <database> <branch> <sidecar> --org <org> --format json
pscale branch sidecar changes show <database> <branch> <sidecar> <change-id> --org <org> --format json
pscale branch sidecar changes cancel <database> <branch> <sidecar> <change-id> --org <org> --format json
```

- Each configuration profile has one sidecar. Pass the sidecar ID from `pscale branch sidecar list`, or the configuration profile name.
- `--parameters` is required on `update`. Repeat `--parameters namespace.name=value` to change multiple settings together.
- Updates are applied asynchronously; check sidecar `state` and `changes list` for progress. `changes show` prints human-readable before → after differences; `changes cancel` cancels a request that is still cancelable.
- Sidecars cannot be created or deleted through the CLI or API.

## Neki admin

Use `pscale branch admin` to inspect and update the failover and recovery admin for a Neki branch. Each cluster has one admin, created and deleted with the cluster; there is no create, delete, or list command.

```bash
# Inspect the admin and list available sizes
pscale branch admin show <database> <branch> --org <org> --format json
pscale branch admin sizes <database> <branch> --org <org> --format json

# Update size and parameters (repeat --parameters)
pscale branch admin update <database> <branch> --org <org> --size NKA-0 --format json
pscale branch admin update <database> <branch> --org <org> --parameters admin.recovery-poll-interval=20s --format json

# Inspect available settings and asynchronous changes
pscale branch admin parameters <database> <branch> --org <org> --format json
pscale branch admin changes list <database> <branch> --org <org> --format json
pscale branch admin changes show <database> <branch> <change-id> --org <org> --format json
pscale branch admin changes cancel <database> <branch> <change-id> --org <org> --format json
```

- `--size` is a billed SKU name (e.g. `NKA-0`), not a Singularity slug. Underscores are also accepted. Use `admin sizes` to list valid SKUs.
- At least one of `--size` or `--parameters` is required on `update`. Repeat `--parameters namespace.name=value` to change multiple settings together.
- Updates are applied asynchronously; check admin `state` and `changes list` for progress. `changes show` prints human-readable before → after differences; `changes cancel` cancels a request that is still cancelable.
- The admin cannot be created or deleted through the CLI or API.

## Billing payment methods

Update the organization's card through Stripe-hosted Checkout. The CLI never collects PAN; the human must finish Checkout in a browser. There is only one current card.

```bash
pscale billing payment-method update --org <org> --format json
pscale billing payment-method status <setup-id> --org <org> --format json
pscale billing payment-method show --org <org> --format json
pscale billing payment-method delete --org <org> --format json --force
```

`--org` is required (same as other resource commands). `status <setup-id>` takes the `id` returned by `update` (pending JSON on stderr, or the setup object on stdout). That id is a **setup** id, not the saved card id. `show` and `delete` operate on the organization's current card.

**Happy path — leave `update` running.** It creates a setup, opens Checkout when possible, and **polls until a terminal state**. Do not poll `status` yourself unless `update` was interrupted.

Same JSON shape as `auth login`: pending object on **stderr** immediately; a single setup object on **stdout** when polling finishes.

```json
{
  "status": "pending",
  "id": "<setup-id>",
  "checkout_url": "https://checkout.stripe.com/...",
  "browser_opened": true,
  "message": "Complete Stripe Checkout in the browser to continue",
  "next_steps": [
    "Complete Stripe Checkout",
    "pscale billing payment-method status <setup-id> --org <org> --format json"
  ]
}
```

1. Surface `checkout_url` to the user. If `browser_opened` is false, tell them to open it. You cannot complete Checkout.
2. Keep `update` running. Do not start a second `update` while the first is waiting — that creates a new Checkout session.
3. When `update` exits, read **stdout**. Branch on `state`: `completed`, `failed`, or `expired`. `failed` includes a user-facing `error`.

A non-`completed` terminal state exits non-zero and prints an error envelope on **stdout** carrying `id`, `state`, and the recovery command:

| Code | Meaning |
|------|---------|
| `PAYMENT_METHOD_SETUP_FAILED` | Verification failed; `error` has the user-facing reason. The Checkout session is spent — run `update` again. |
| `PAYMENT_METHOD_SETUP_EXPIRED` | Checkout was not completed in time; run `update` again. |
| `PAYMENT_METHOD_SETUP_INTERRUPTED` | Polling stopped while the setup was still pending. `action_required`; resume with `status <setup-id>`, do not run `update` again. |

Follow `next_steps`. Only `PAYMENT_METHOD_SETUP_INTERRUPTED` is resumable; for the other two, `status` will keep returning the same terminal state.

**If `update` is killed or times out**, take `id` from the pending stderr object (do not call `update` again) and GET once:

```bash
pscale billing payment-method status <setup-id> --org <org> --format json
```

`status` does **not** poll. If `state` is still `pending`, wait and call `status` again with the same setup id. Same terminal states as `update`.

**Current card.** `show` returns the saved card. `delete` requires user approval, then `--force` in JSON (`CONFIRMATION_REQUIRED` without it). Failures print the same envelope as other agent commands (`status`, `error`, `issues`, `next_steps`):

| Code | Meaning |
|------|---------|
| `NOT_FOUND` | No current card. Next step is `pscale billing payment-method update --org <org> --format json`. |
| `UNPAID_INVOICES` | `delete` rejected because the organization has unpaid invoices. Pay them, then retry. |

## Billing invoices

Read-only invoice history for an organization. `--org` is required.

```bash
pscale billing invoice list --org <org> --format json
pscale billing invoice show <invoice-id> --org <org> --format json
pscale billing invoice line-items <invoice-id> --org <org> --format json
```

- `list` and `line-items` are paginated and return **one page per call**: `--page` (default 1) and `--per-page` (default 25). Invoices with thousands of line items are common, so walk pages deliberately. Human output prints the next page number; in JSON compare the row count to `--per-page` to decide whether to fetch again.
- JSON preserves the API objects. Line items include the billed database and nested resource (usually a branch).
- Requires `read_invoices` on a service token.

## Emergency backups

`pscale backup create` normally schedules a backup through the regular backup pipeline. `--emergency` instead clones data directly from a live tablet, skipping the wait for the next scheduled backup.

```bash
pscale backup create <database> <branch> --org <org> --format json \
  --emergency --emergency-source replica
```

- `--emergency-source` is `primary` or `replica`. `rdonly` is rejected. It is **required** when `--emergency` is set, and **rejected** when `--emergency` is not set — there is no default source. The create request sends it as `emergency_source`.

## Neki backup restore

Restoring a Neki backup creates a new branch. Configuration profiles and routers are restored; omitted sizes inherit the source. Sidecar, admin, and parameter settings are not restored.

```bash
# Preview the live source sizes restore will use if you send no overrides
pscale backup restore show <database> <source-branch> <backup> --org <org> --format json

# Restore and inherit source sizes
pscale backup restore <database> <new-branch> <backup> --org <org> --format json
pscale branch create <database> <new-branch> --org <org> --format json --restore <backup>

# Override individual configuration profiles and routers (repeatable)
pscale backup restore <database> <new-branch> <backup> --org <org> --format json \
  --config-profile name=default,cluster-size=PS_40,replicas=2 \
  --config-profile name=analytics,replicas=0 \
  --router name=default,size=NKR_20,replicas-per-cell=1
```

- `--config-profile` is `name=<profile>[,cluster-size=<size>][,replicas=<n>]`. `--router` is `name=<router>[,size=<sku>][,replicas-per-cell=<n>]`. `name` is required; size and replica count are optional per entry.
- `backup restore show` lists the source branch's current configuration profiles and routers. That is what an empty restore uses. It is live source state, not a snapshot stored on the backup.
- `backup restore show` `<branch>` is the **source** branch the backup belongs to. `backup restore` `<branch>` is the **new** branch name.
- `--cluster-size` is a shorthand for the default configuration profile. For Neki, `backup restore` omits it unless you pass it, so the source default is kept.
- MySQL and PostgreSQL restores reject these flags. Profile and router parameters, admin size, and autoscaling are not accepted on restore.

## Imports (Cloudflare D1) — Postgres only

`pscale import d1` migrates a Cloudflare D1 (SQLite) export into a PlanetScale Postgres branch. Every subcommand supports `--format json` and returns `status`, `issues`, and `next_steps`; stateful steps return a `migration_id` — pass it back with `--migration-id` to resume.

```bash
pscale import d1 doctor --format json                              # check prerequisites (pgloader, psql)
pscale import d1 lint --input <file> --format json                 # pre-import checks; errors block import
pscale import d1 start <database> --org <org> --input <file> --dry-run --format json  # plan + migration ID, no writes
pscale import d1 start <database> --org <org> --input <file> --format json            # run the import
pscale import d1 verify <database> --org <org> --migration-id <id> --sqlite <file> --format json
pscale import d1 complete <database> --org <org> --migration-id <id> --format json
```

Branch is an optional second positional (defaults to the default branch). `status --migration-id <id>` shows saved migration state; `convert-schema --input <file>` converts schema only.

**`start` in JSON mode does not prompt.** The confirmation prompt is human-format only; with `--format json`, `start` loads data immediately. Run `start --dry-run` first, show the user the plan, and only run the real `start` after they approve.

## API passthrough

```bash
pscale api --org <org> organizations/<org>/databases
```

## MCP

For MCP clients, use the hosted PlanetScale MCP server:

```text
https://mcp.pscale.dev/mcp/planetscale
```

See the current MCP docs: https://planetscale.com/docs/connect/mcp

## PlanetScale agent skills

Operational workflows (inventory, safety review, Insights, schema recommendations, Traffic Control) live in the public skills repo — not in this file.

```bash
git clone https://github.com/planetscale/skills.git && cd skills && script/setup
# or: npx skills add planetscale/skills -g -y
```

After installing skills, load `planetscale-pscale-cli-automation` for CLI conventions (or run `pscale --skill` from any `pscale` binary to print this reference). Use `planetscale-safe-orchestrator` when the user asks for a full PlanetScale assessment.
