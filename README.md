# It's a Plan — Go port

A complete Go rewrite of [croffasia/itsaplan](https://github.com/croffasia/itsaplan): an
AI-native project tracker with issues, cycles, initiatives, documents, notes,
dashboards and agents. The API surface, database naming and UI conventions are
kept close to the original TypeScript/Bun monorepo, but everything ships as one
static Go binary plus Postgres.

> Upstream is AGPL-3.0-only. This port is distributed under the same license.

## Why a Go port

- **One static binary** — API, web UI, worker, Telegram bot and migrations.
  No Node/Bun runtime, no separate Next.js server.
- **Same mental model** — `KEY-42` issue keys, workflow columns, cycles,
  initiatives, projects inside teams inside workspaces, API keys, webhooks.
- **Postgres-native** — the schema mirrors the upstream tables; existing SQL
  knowledge transfers directly.
- **Deploy small** — one all-in-one container, or split api / worker / bot / web
  containers from the same image.

The web UI is a server-rendered SPA shell with vanilla JavaScript, embedded in
the binary. It is not a byte-for-byte copy of the Next.js client, but it follows
the same layout, navigation, dark theme, OKLCH palette and interaction patterns.

## Quick start — all-in-one

```bash
cp .env.example .env
# Optionally set POSTGRES_PASSWORD and APP_ENCRYPTION_KEY in .env
docker compose -f docker-compose.allinone.yml up -d --build
```

Open <http://localhost:8080>. The first visit asks you to create the admin
account and workspace.

Migrations run automatically on start. The binary also accepts an explicit
mode:

```bash
docker compose -f docker-compose.allinone.yml run --rm app migrate
```

## Split deployment

`docker-compose.yml` runs each component from the same image:

| Service    | Mode     | Responsibility |
|------------|----------|----------------|
| `postgres` | —        | Postgres 17 |
| `api`      | `api`    | REST API, embedded UI, uploads |
| `worker`   | `worker` | Webhook delivery, schedules, agent runs, notifications, session cleanup |
| `bot`      | `bot`    | Telegram long polling, account linking, `/issues`, `/issue` |
| `web`      | `web`    | HTTP reverse proxy in front of the API for a separate web service |
| `migrate`  | `migrate`| One-shot schema migration |

```bash
docker compose up -d --build
# UI on http://localhost:3000, API on the internal network
```

All modes share the same environment variables and the same database.

## Local development

Requirements: Go 1.27+ and Postgres 17.

```bash
createdb itsaplan
export DATABASE_URL='postgres://localhost:5432/itsaplan?sslmode=disable'
make run          # or: go run ./cmd/itsaplan all
```

Other entrypoints:

```bash
go run ./cmd/itsaplan api
go run ./cmd/itsaplan worker
go run ./cmd/itsaplan bot
go run ./cmd/itsaplan web
go run ./cmd/itsaplan migrate
```

`MODE` is also read from the environment, so the same binary works as a single
image for every container.

## Configuration

Everything is environment-driven. See `.env.example` for the full list.

| Variable | Default | Notes |
|----------|---------|-------|
| `DATABASE_URL` | — | Required except for `web` mode |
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

## Feature map

| Area | Status |
|------|--------|
| Auth: setup, login, logout, sessions, API keys, password change, OIDC config | Implemented |
| Workspaces, teams, members, roles, invites, project defaults/templates | Implemented |
| Projects, workflow states, issue types, labels and label groups | Implemented |
| Issues: create/edit/archive/delete, subtasks, checklists, comments, reactions, watchers, favorites, links, attachments, history, timeline | Implemented |
| Views: list, board (drag & drop), timeline, calendar, overview stats | Implemented |
| Cycles, initiatives, custom fields, issue templates, issue actions | Implemented |
| Documents: collaborative step log, revisions, comments, assets, sharing, linking to issues/initiatives | Implemented (simplified step log, not full CRDT) |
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

# List projects in the current workspace
curl -b cookies.txt http://localhost:8080/projects

# Create an issue
curl -b cookies.txt -H 'Content-Type: application/json' \
  -d '{"title":"Ship the Go port","priority":"high"}' \
  http://localhost:8080/projects/PLAN/issues

# API key auth
curl -H 'x-api-key: plan_…' http://localhost:8080/me
```

Errors are always JSON: `{"error":"..."}`. Authentication accepts the session
cookie, `x-api-key`, or `Authorization: Bearer <key>`.

## Project layout

```
cmd/
  itsaplan/        all-in-one + mode dispatcher
  api/ worker/ bot/ web/ migrate/
internal/
  api/             HTTP routes and handlers
  store/           the only place with SQL (pgx v5)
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

No ORM. No web framework. `net/http` ServeMux, `pgx/v5`, hand-written SQL.

## Tests

```bash
make test                      # unit tests, no database needed
make test-integration          # requires Postgres on :55432
```

The store integration test applies the real migrations, then exercises user →
workspace → team → project → issue → comment → notification.

## Migrations

Migrations are embedded and applied in filename order with a Postgres advisory
lock, so multiple containers can start at once. `schema_migrations` records what
has run. Add a new `internal/migrations/000N_*.sql` file and restart any
database-using component.

## License

AGPL-3.0-only. See [LICENSE](LICENSE). The original project is
[croffasia/itsaplan](https://github.com/croffasia/itsaplan).
