# It's a Plan — SQLite edition (Go)

A self-contained Go rewrite of [croffasia/itsaplan](https://github.com/croffasia/itsaplan):
an AI-native project tracker with issues, cycles, initiatives, documents, notes,
dashboards and agents. This edition stores everything in a **single SQLite file**
and ships as **one static binary** — ideal for a small team of 1–3 people.

> Upstream is AGPL-3.0-only. This port is distributed under the same license.

## What you get

- **One binary, one file** — API, web UI, background worker, Telegram bot and
  migrations are all in the same process. No Postgres, no Node, no Redis.
- **Zero external services** — the database is created next to the binary (or at
  `DB_PATH`); uploads live in `STORAGE_DIR`.
- **Same product as the Postgres port** — `KEY-42` issue keys, workflow columns,
  cycles, initiatives, projects inside teams inside workspaces, views, docs,
  note boards, dashboards, webhooks, API keys, AI agents, MCP, SCIM and god-mode.
- **CGO-free** — the SQLite driver is pure Go, so `CGO_ENABLED=0` still produces
  a fully static binary that runs in `scratch`/`alpine`.

The web UI is a server-rendered SPA shell with vanilla JavaScript embedded in
the binary. It follows the upstream layout, dark theme, OKLCH palette and
interaction patterns.

## Quick start with Docker

```bash
cp .env.example .env
# Optional: set APP_ENCRYPTION_KEY, OPENAI_API_KEY, TELEGRAM_BOT_TOKEN…
docker compose up -d --build
```

Open <http://localhost:8080>. The first visit asks you to create the admin
account and workspace. The database (`itsaplan.db`) and uploads are kept in the
`itsaplan-data` volume.

Back up the whole instance by copying the volume (or the database file plus the
uploads directory). A plain `sqlite3 itsaplan.db ".backup backup.db"` also works
while the server is running.

## Run without Docker

Requirements: Go 1.27+.

```bash
make build                 # or: CGO_ENABLED=0 go build ./cmd/itsaplan
DB_PATH=./data/itsaplan.db \
STORAGE_DIR=./data/uploads \
APP_URL=http://localhost:8080 \
./bin/itsaplan
```

The binary also accepts an explicit mode as its first argument:

```bash
./bin/itsaplan migrate     # apply migrations and exit
./bin/itsaplan all         # default: API + UI + worker + bot
./bin/itsaplan worker      # background loops only (not recommended with SQLite)
./bin/itsaplan bot         # Telegram bot only (not recommended with SQLite)
```

For the SQLite edition, run **one process in `all` mode**. SQLite allows only one
writer at a time; running several app processes against the same file works but
serialises writes and is not the intended deployment.

## Configuration

Everything is environment-driven. See `.env.example` for the full list.

| Variable | Default | Notes |
|----------|---------|-------|
| `DB_PATH` | `./data/itsaplan.db` | SQLite file; parent directory is created automatically |
| `DATABASE_MAX_CONN` | `4` | Connection pool size (SQLite is single-writer) |
| `APP_URL` | `http://localhost:8080` | Absolute URL used in links and CORS checks |
| `ADDR` / `PORT` | `:8080` | HTTP listen address |
| `APP_ENCRYPTION_KEY` | — | 32 raw bytes or base64; encrypts stored integration secrets |
| `STORAGE_DIR` | `./data/uploads` | Local attachment storage |
| `ALLOW_SIGNUP` | `true` | Set `false` after onboarding |
| `SESSION_TTL_HOURS` | `720` | Session lifetime |
| `SMTP_*` | — | Transactional email |
| `TELEGRAM_BOT_TOKEN` | — | Enables the bot and Telegram notifications |
| `OPENAI_BASE_URL` / `OPENAI_API_KEY` | OpenAI | Any OpenAI-compatible chat-completions endpoint |
| `AGENT_MODEL` | `gpt-4o-mini` | Default model for agent runs |
| `WORKER_CONCURRENCY` | `4` | Parallel agent runners |

### SQLite tuning

The store opens the database with:

- `journal_mode=WAL` — concurrent readers while a write is in progress,
- `busy_timeout=5000` — wait up to 5 s instead of failing on a busy database,
- `foreign_keys=ON` — enforce the schema's foreign keys,
- `synchronous=NORMAL` — the usual durable/fast balance for WAL.

These settings are applied on every pooled connection. No configuration is
required.

## Feature map

| Area | Status |
|------|--------|
| Auth: setup, login, logout, sessions, API keys, password change, OIDC config | Implemented |
| Workspaces, teams, members, roles, invites, project defaults/templates | Implemented |
| Projects, workflow states, issue types, labels and label groups | Implemented |
| Issues: create/edit/archive/delete, subtasks, checklists, comments, reactions, watchers, favorites, links, attachments, history, timeline | Implemented |
| Views: list, board (drag & drop), timeline, calendar, overview stats | Implemented |
| Cycles, initiatives, custom fields, issue templates, issue actions | Implemented |
| Documents: step log, revisions, comments, assets, sharing, linking to issues/initiatives | Implemented (simplified step log, not full CRDT) |
| Notes boards, dashboards, project/global search | Implemented |
| Notifications: inbox, unread counts, snooze, read/clear, per-project preferences | Implemented |
| Webhooks: CRUD, secret rotation, delivery history, HMAC signing, retries, SSRF guard | Implemented |
| AI agents: agents, runs, schedules (cron + one-shot), chat threads, skills, tools, runner tokens | Implemented |
| Agent runtime: OpenAI-compatible chat completions, issue context, comment write-back | Implemented |
| Telegram bot: account linking, notifications, read-only issue commands | Implemented |
| Sharing: public issue/view/document links | Implemented |
| Imports: Jira/Trello/Linear/GitHub/Asana-style preview and job records | Implemented |
| Git integrations: connections, repositories, mappings, branch/PR links, issue dev panel | Implemented |
| MCP JSON-RPC endpoint and OpenAPI document | Implemented |
| SCIM v2 users/groups/projects/tokens | Implemented |
| God-mode administration (users, teams, workspaces, jobs, storage) | Implemented |
| Web push / VAPID | Config accepted; delivery is queued through notification fan-out |
| Full CRDT editing, S3/RustFS storage, passkeys | Not in this port (local disk + simplified collab) |

The Go port registers **620+ REST routes**, mirroring the upstream paths
(`/projects/{ref}/issues`, `/issues/{id}`, `/teams/{id}`, `/workspaces/{id}`,
`/notifications`, `/webhooks`, `/mcp`, `/scim/v2`, …). Every route is also
available under `/api/…`.

## API examples

```bash
# Login (stores the itsaplan_session cookie)
curl -c cookies.txt -H 'Content-Type: application/json' \
  -d '{"email":"admin@example.com","password":"…"}' \
  http://localhost:8080/auth/login

# List projects
curl -b cookies.txt http://localhost:8080/projects

# Create an issue
curl -b cookies.txt -H 'Content-Type: application/json' \
  -d '{"title":"Ship the SQLite build","priority":"high"}' \
  http://localhost:8080/projects/PLAN/issues

# API key auth
curl -H 'x-api-key: plan_…' http://localhost:8080/me
```

Errors are always JSON: `{"error":"..."}`. Authentication accepts the session
cookie, `x-api-key`, or `Authorization: Bearer <key>`.

## Project layout

```
cmd/
  itsaplan/        the single binary (mode dispatcher: all / migrate / worker / bot)
internal/
  api/             HTTP routes and handlers
  store/           the only place with SQL (database/sql + modernc.org/sqlite)
  migrations/      embedded SQL migrations
  auth/            sessions, API keys, request identity
  security/        AES-256-GCM, token hashing
  web/             embedded SPA shell, assets
  worker/          background loops
  bot/             Telegram bot
  telegram/        Bot API client
  storage/         local upload storage
  mailer/          SMTP
  runner/          shared process wiring
```

No ORM. No web framework. `net/http` ServeMux, `database/sql`, hand-written SQL.

## Tests

```bash
make test        # opens a temporary SQLite database, no external services
make vet
```

The store tests apply the real migrations and exercise user → workspace → team →
project → issue → comment → notification, plus the agent run claim/lease path.

## Migrations

Migrations are embedded and applied in filename order. `schema_migrations`
records what has run; startup is idempotent and guarded by a process-wide mutex.
Add a new `internal/migrations/000N_*.sql` file and restart the binary.

## License

AGPL-3.0-only. See [LICENSE](LICENSE). The original project is
[croffasia/itsaplan](https://github.com/croffasia/itsaplan).
