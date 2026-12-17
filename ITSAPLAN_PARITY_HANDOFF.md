# Handoff — It's a Plan PostgreSQL edition (`itsaplan-go`)

Last updated: 2026-12-18.

- Repo: `/home/ubuntu/go-ports/itsaplan-go`
- Remote: `https://github.com/neurorune/itsaplan.git`
- Sibling SQLite edition: `/home/ubuntu/go-ports/itsaplan-sqlite`
  (its `ITSAPLAN_PARITY_HANDOFF.md` carries the detailed local E2E results)
- Upstream reference: `/tmp/opencode/itsaplan-upstream` (v1.15.0, commit
  `b4c9897`)

> **Deployment note:** synteq runs the **SQLite edition only**. Never install,
> pull or run PostgreSQL on synteq. This edition is for local/dev and
> Postgres-capable deployments; the 2026-12-17 E2E runs were done against the
> SQLite edition.

## Architecture (current)

- Go 1.27.5 module `github.com/neurorune/itsaplan`; direct deps
  `pgx/v5`, `robfig/cron/v3`, `x/crypto`.
- One binary, several modes: `all` (default), `api`, `worker`, `bot`, `web`,
  `migrate`; entrypoint `cmd/itsaplan`, with `cmd/{api,worker,bot,web,migrate}`
  as thin wrappers.
- HTTP: `net/http` ServeMux, no framework. Handlers in `internal/api`;
  every route is also registered under `/api/...`.
- SQL: only in `internal/store` (pgx v5, hand-written queries, no ORM).
- Migrations: embedded SQL in `internal/migrations`, applied in filename
  order at startup under the Postgres advisory lock `4771201`; applied names
  are tracked in `schema_migrations` (so a migration is applied once).
- Embedded web SPA in `internal/web` (server-rendered shell + vanilla JS).
  Documents are a simplified step log, not full CRDT; storage is local disk
  with an optional S3-compatible backend; passkeys are not implemented.
- Background components: `internal/worker` (webhooks, schedules, agent runs,
  notifications, imports, web push, cleanup), `internal/bot` +
  `internal/telegram` (Telegram long polling), `internal/runner` (agent
  runtime), `internal/imports`.
- Deployment shapes: `docker-compose.yml` (postgres 17 + api / worker / bot /
  web / migrate) and `docker-compose.allinone.yml`.

## Migrations (`internal/migrations/`)

| File | Purpose |
|---|---|
| `0001_init.sql` | Base schema |
| `0002_extra.sql` | Extra indexes/tables |
| `0003_misc.sql` | Misc tables |
| `0004_platform.sql` | Platform tables |
| `0005_runtime_integrations.sql` | Runtime + integration tables (OIDC/API keys, git accounts, etc.) |
| `0006_docs_notes_parity.sql` | Documents / notes / notification settings parity |
| `0007_backend_c_integrations.sql` | Agents, MCP, SCIM, webhooks, git integration parity |
| `0008_core_planning.sql` | Favorites/folders, `initiative.team_id`, planning parity |
| `0008_runtime_followup.sql` | Runtime follow-up (lease/claim columns, etc.) |

Note: there are **two `0008_*` files**. They are applied in filename order
(`0008_core_planning.sql` before `0008_runtime_followup.sql`) and tracked by
full filename, so both run, but renumber one before adding more migrations.

SQLite counterpart migrations: `0010_backend_a_parity`,
`0030_backend_c_parity`, `0031_backend_c_extra`, `0040_runtime_queue`,
`0050_backend_b_parity`, `0060_core_planning`, `0070_runtime_followup`.

## What was implemented/ported

The Postgres tree received the same parity round as the SQLite tree, adapted
to pgx/Postgres SQL. Batches overlap; file names are the current tree.

### Batch A — core API/workspace parity

- Upstream-shaped DTOs and handlers for workspaces, teams, members, roles,
  invites, projects, issues and attachments.
- Issue contract work in `internal/api/issue_contract.go` and
  `internal/api/webcompat_issues.go` (+ `webcompat_helpers.go`): project
  scaffold, board, issue detail with watchers, feed `{items,nextCursor}`,
  grouped feed/counts, upstream `FeedItem` with top-level reactions,
  camelCase `PATCH /issues/{id}` normalization, `IssueLink` links, checklist
  `{id,content,done,position}`, watcher DTOs.
- Store support in `internal/store/issue_web_parity.go`,
  `member_parity.go`, `field_values_extra.go`, `actions_extra.go`,
  `roles_extra.go`, `invites_extra.go`, `users_extra.go`.
- `0008_core_planning.sql`: favorites/folders, `initiative.team_id`.

### Batch B — documents / notes / search / notifications

- `0006_docs_notes_parity.sql` + `internal/store/backend_b_store.go`:
  document spaces/members/favorites, project document members, note-board
  members, team notification settings.
- Project-scoped and global document routes (35 aliases onto the global
  handlers), revisions/comments/assets/shares/steps/export, notes boards,
  dashboards, search hit shaping, notification list/unread shapes.

### Batch C — integrations / agents / enterprise

- `0007_backend_c_integrations.sql`, `internal/api/backend_c_routes.go`,
  `backend_c_integrations.go`, `backend_c_webhooks.go`, `webhook_verify.go`,
  `internal/store/backend_c_store.go`, `backend_c_git.go`,
  `backend_c_webhooks.go`.
- MCP JSON-RPC endpoint (`internal/api/mcp.go`), SCIM v2 with bearer auth
  (`scim.go`, `scim_auth.go`, `internal/store/scim.go`), git integrations,
  inbound webhook signature verification (GitHub HMAC / GitLab token / Gitea /
  Forgejo / generic `t=,v1=`), webhook SSRF checks and outbound HMAC signing,
  platform integration handlers, import job records.

### Runtime

- `0005_runtime_integrations.sql`, `0008_runtime_followup.sql`,
  `internal/api/auth_oidc.go`, `oidc_settings.go`, `auth_apikey.go`,
  `internal/auth/oidc.go`, `oidc_settings.go`,
  `internal/store/runtime_oidc.go`, `runtime_apikey.go`, `runtime_store.go`.
- OIDC provider configuration/settings, runtime API keys, web-push
  (`internal/worker/webpush.go`), mailer templates, outbound signing/SSRF
  policy (`internal/security/signing.go`, `ssrf.go`), S3-compatible storage
  (`internal/storage/s3.go`), imports (`internal/imports/`), worker loops.

### API parity / avatars / settings

- `internal/api/planning_web.go` (cycles/initiatives DTOs, reports, capacity,
  groups, velocity, workspace initiative routes), `favorites_web.go`,
  `invites_web.go`, `avatars_web.go` + `avatar_helpers.go` +
  `internal/store/avatar.go` (team/workspace avatar upload/serve),
  `god_settings_defaults.go`.
- Same 2026-12-17 E2E-driven fixes as SQLite where the file exists:
  agent schedules/queue envelopes, agent analytics payload, integration
  catalog `tools`, `agent-tools` pagination, god list `{data,total}`, shares
  `sequence`/`name`, invite `RETURNING` fix, dashboard additive fields,
  search `column` object, project-scoped docs routes.

## Verification status

- **Final integration (2026-12-18):** `go build ./...`, `go vet ./...` and
  `go test ./...` pass in both editions (serial:
  `GOMAXPROCS=1 GOFLAGS=-p=1`).
- Unit tests in this repo: `internal/config/config_defaults_test.go`,
  `internal/security/{security,outbound}_test.go`,
  `internal/storage/{local,local_filesystem}_test.go`. The store integration
  test (`internal/store/integration_test.go`) needs a live Postgres via
  `TEST_DATABASE_URL` (`make test-integration`, Postgres on `:55432`).
- **No Postgres runtime stack was tested locally.** The E2E reports in
  `/tmp/opencode/itsaplan-e2e/` were produced against the SQLite edition;
  the Postgres tree was edited in parallel with the same fixes and shares the
  same handler code, but Postgres-specific SQL paths (pgx, `$n`, `to_char`,
  `jsonb`, migration DDL) have not been exercised end to end.
- Migration dialect audit (`/tmp/opencode/itsaplan-e2e/postgres-migration-audit.md`,
  2026-12-17): no SQLite-only syntax found; migrations use `serial`/
  `bigserial`, `jsonb`, `timestamptz DEFAULT now()`, native booleans,
  `gen_random_uuid()`, partial unique indexes and
  `ADD COLUMN IF NOT EXISTS`. Minor notes: duplicate index definitions in
  `0002`; `gen_random_uuid()` needs PostgreSQL 13+; manual sequence handling
  for `user_git_account.id` in `0005`; the two `0008` files.
- **Disk tip:** this is a 2-core / ~3.7 GiB VPS. Run heavy Go work serially
  with `GOFLAGS=-p=1`, and if the default temp filesystem is tight, point Go
  at a roomy directory first:
  `mkdir -p /tmp/opencode/gotmp && GOTMPDIR=/tmp/opencode/gotmp go build ./...`
  (check `df -h` before heavy builds/tests).

## Remaining gaps

- **No Postgres E2E yet.** Bring up `postgres:17` (or `docker compose up
  postgres`), run `make test-integration`, start the all-in-one stack, and
  smoke the main flows before trusting this edition.
- **Migration parity is a moving target.** The 2026-12-17 audit snapshot
  listed SQLite objects without a Postgres counterpart (document spaces,
  note-board members, SCIM users, team notification settings, several columns
  such as `issue_field_value.option_ids/user_ids`). `0006`-`0008` were written
  after that snapshot; re-run the schema comparison and close whatever is
  still missing.
- Renumber the duplicate `0008_*` migration.
- Same functional gaps as the SQLite edition (code is mirrored): join-request
  routes/table; comment create/update returns raw `Activity` instead of
  `FeedItem`; archive/delete `subtasks` disposition; attachment content
  replace; feed grouping/activity payloads; invite result DTOs; team cycles
  (`cycle.team_id`, `POST /teams/{id}/cycles`, `GET /teams/{id}/cycles/velocity`,
  `PUT /teams/{id}/cycle-mode`); best-effort report data (cycle days/moved/
  waiting/time-in-columns, initiative burnup forecast, capacity `usual`).
- Security leftovers recorded in the 2026-12-17 report: anonymous `GET /me`
  returns 200 (upstream 401); `/docs` public; unknown `/api/auth/*` answers
  200; MCP accepts a browser session; runner tokens accepted from `?token=`;
  `testInvocation` has no SSRF check; project-template publish/update/delete
  require only membership; last team owner unprotected; forgot-password has no
  rate limit. The report also said Postgres lacked `COOKIE_DOMAIN` and the
  better-auth compatibility endpoint set at that time — re-verify against
  current source.
- Storage: local disk has unit tests; the S3-compatible backend has no
  integration test against a real S3/RustFS endpoint.
- Working tree is uncommitted: at the time of writing, 34 tracked files
  modified (+8497/−1675) plus ~50 untracked new files (handlers, stores,
  migrations, tests). Review, commit and push when approved.

## Key file map

```
cmd/itsaplan/            mode dispatcher (all|api|worker|bot|web|migrate)
internal/api/            HTTP handlers
  api.go                 route registration
  webcompat_issues.go    project scaffold / board / issue detail DTOs
  issue_contract.go      feed, PATCH normalization, links
  planning_web.go        cycle/initiative DTOs and reports
  mcp.go, scim.go, scim_auth.go, backend_c_routes.go,
  backend_c_integrations.go, backend_c_webhooks.go, webhook_verify.go
  favorites_web.go, invites_web.go, avatars_web.go, god_settings_defaults.go
internal/store/          all SQL (pgx)
  issue_web_parity.go, member_parity.go, backend_b_store.go,
  backend_c_store.go, backend_c_git.go, backend_c_webhooks.go,
  planning_web.go, favorites.go, roles_extra.go, invites_extra.go,
  runtime_*.go, scim.go, avatar.go
internal/migrations/     embedded SQL (0001-0008, see table above)
internal/auth/           sessions, API keys, OIDC
internal/security/       AES-GCM, token hashing, SSRF, signing
internal/storage/        local + S3-compatible
internal/worker/         webhooks, schedules, notifications, imports, webpush
internal/bot/, internal/telegram/
internal/web/            embedded SPA shell + assets
```

## Commands

```bash
cd /home/ubuntu/go-ports/itsaplan-go

# Build / vet / test (serial, low memory)
GOMAXPROCS=1 GOFLAGS=-p=1 go build ./...
GOMAXPROCS=1 GOFLAGS=-p=1 go vet ./...
GOMAXPROCS=1 GOFLAGS=-p=1 go test ./... -count=1

# Postgres-backed integration test (needs Postgres on :55432)
# docker run -d --rm --name itsaplan-test-pg -p 55432:5432 \
#   -e POSTGRES_USER=itsaplan -e POSTGRES_PASSWORD=secret \
#   -e POSTGRES_DB=itsaplan postgres:17-alpine
make test-integration

# Local run (requires Postgres)
export DATABASE_URL='postgres://itsaplan:secret@localhost:5432/itsaplan?sslmode=disable'
go run ./cmd/itsaplan all

# Docker all-in-one
docker compose -f docker-compose.allinone.yml up -d --build
```

## Final confirmation (2026-12-18, 01:38 SQLite rebuild)

- API E2E sweep against the running SQLite edition: **157/162 pass**; same 5
  known data/schema gaps (join-requests x2, `/boards/1`, agent skill/tool
  detail). No shape or missing-route failures.
- God mode pages render on the running rebuild: `/god/users` 2 rows,
  `/god/teams` 1 row, `/god/projects` 1 row, `/god/roles` 1 row; team settings
  members page 1 row. No JS exceptions (CDP smoke, port 9231).
- `app.log` clean: no worker/lease errors.

## Final confirmation (2026-12-18, final round)

- Postgres live E2E: **226/226**.
- SQLite sibling final E2E on its 04:02 rebuild (migration 0090): base
  **159/162** (empty-table 404s only), new probes **115/116** (one old
  `url` assertion; the final share response is `{token, expiresAt}`),
  share/notification assertions **68/68**, browser smoke **11/11**.
- SQLite migration **0090** makes `notification_delivery.project_id`
  nullable; the join-request notification now delivers with NULL
  `project_id` and `app.log` shows no NOT NULL warning, no ERROR and no
  panic since the restart.
- Remaining gaps: the known empty-table 404s, the outdated `url` assertion
  in the SQLite probe script, team velocity listing finished cycles only,
  and the join-request workspace list 403 while personal workspaces are on.
