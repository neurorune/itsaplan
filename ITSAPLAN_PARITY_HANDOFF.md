# Handoff — It’s a Plan → `itsplan` Go/SQLite port (local E2E phase)

## 2026-12-18 update — merged parity round, E2E results, verification

This section supersedes the 2026-12-17 status for the items it covers. The
older handoff is preserved below for context.

### Verification (final integration, 2026-12-18)
- Both editions (`/home/ubuntu/go-ports/itsaplan-sqlite` and
  `/home/ubuntu/go-ports/itsaplan-go`) are clean for `go build ./...`,
  `go vet ./...` and `go test ./...` (serial:
  `GOMAXPROCS=1 GOFLAGS=-p=1`).
- This is the Go unit-test suite. The Postgres-backed integration test
  (`make test-integration`, needs Postgres on `:55432`) was not run.
- No Postgres runtime stack was started locally; Postgres-edition changes are
  source-verified (build/vet/test + migration dialect audit), not E2E-tested.

### Local stack and URL model
- Local E2E stack: `http://localhost:18000` (Caddy) → upstream Next web on
  `:13001` + Go API on `:18082`; API base `http://localhost:18000/api`.
  Data under `/tmp/opencode/itsaplan-local/data/`.
- The upstream web route tree is **team-first**: `/{teamRef}/{projectKey}/...`
  (e.g. `/hello-_te/TST/agents/schedules`). Workspace-first URLs without a
  project (`/hello/settings`) redirect to the team-first form; workspace-first
  URLs that include a project segment (`/hello/hello-_te/TST`) are not
  supported by the web app and produce API 404s for bogus refs like
  `hello.hello-_te`. That is a web-app route-model limitation, not a Go API bug.
- Browser automation is headless Chromium over raw CDP (no Playwright package),
  on dedicated debug ports/profiles, authenticated with
  `/tmp/opencode/itsaplan-local/cookies.txt` (never printed).

### SQLite migrations (`internal/migrations/`)
`0010_backend_a_parity.sql`, `0030_backend_c_parity.sql`,
`0031_backend_c_extra.sql`, `0040_runtime_queue.sql`,
`0050_backend_b_parity.sql`, `0060_core_planning.sql`,
`0070_runtime_followup.sql`, on top of the `0001`-`0004` base schema.
PostgreSQL counterparts are `0005_runtime_integrations` through
`0008_runtime_followup` (see the Postgres handoff).

### E2E pass counts (reports in `/tmp/opencode/itsaplan-e2e/`)
- **API contract sweep** (`api-e2e-report.md`, 162 probes against the 16:02
  binary): **110/162 before → 147/162 after**; 37 probes flipped, none
  regressed. Remaining 15: 1 dashboard shape (wrapped payload; bare Dashboard
  fields were added additively), 3 data-dependent 404s (empty board/agent
  skill/tool tables), 11 REST-convention gap probes (9 got GET detail handlers
  in source; 2 join-request probes remain unimplemented).
- **Browser route sweep** (`route-sweep-report.md`, CDP): batch 1, 140 routes
  → 92 clean, 2 JS exceptions, 43 HTTP>=400 (36 scaffold 404s from the route
  model, 1 docs route, 6 public/legacy); batch 2, 21 routes → 16 clean,
  1 JS exception, 1 HTTP>=400. All previously reported P0/P1 crashes (agent
  queue, schedules, god pages, shares, team AI agents, notifications) are gone
  on the 16:02 binary.
- **Functional UI flows** (`functional-ui-report.md`, 19 flows): 14 PASS on
  the 16:02 binary (issue page, comment, reactions, state change, notes
  list/canvas, agents, schedule create, inbox, docs list, god settings, avatar
  upload/reload, URL redirects, members/API docs/MCP); 3 failed and were fixed
  in source afterwards (search palette `column`, god lists `{data,total}`,
  shares `sequence`/`name`); docs page was a stale-binary 404 (project-scoped
  document routes landed after the build); public share page
  `/share/issue/<token>` still 500s on the Next side although the Go endpoint
  returns 200.
- **Seed** (`seed-report.md`): 19 steps → 18 succeeded, 1 failed. The failure
  was `POST /projects/{key}/invites` masking a store error: aliased `RETURNING`
  in `CreateInvite`/`RespondInvite`/`RenewInvite`. Fixed in both editions; a
  duplicate invite now maps to 409. Team invite fallback worked.
- **Security** (`security-e2e-report.md`): auth boundary, SCIM, MCP, inbound
  webhooks, SSRF, CSRF, reset mail, upload traversal and API keys were probed;
  many fixes applied in both editions (below). Runtime rows describe the 13:33
  binary, so re-probe after a rebuild.

### Key fixes merged (both editions unless noted)
- **Schedules/agents:** `/agent-schedules` returns `{items,total,page,pageSize}`;
  runner queue returns `{failed,items,page,pageSize,queued,running,total}`;
  team/workspace agent analytics return the full web payload
  (`readableProjects`, `totals`, `previous`, `models`, `tokensPerDay`,
  `teams`, `agents`, `projects`); integration catalog items carry
  `key`/`label`/`tools`; `/agent-tools` is paginated with `/agent-tools/options`
  as a plain array; agent tool/skill read/delete verify team ownership.
- **Docs/notes/search/notifications:** 35 project-scoped document route
  aliases (`/projects/{projectRef}/documents/{documentId}/...`) on the global
  handlers; global document detail/revisions/comments/access/issues/steps/
  export and document spaces; note boards visibility/membership/paging;
  search hits carry the `column` object (palette crash); notification list
  `{items,nextCursor}` and unread shape; seeded dashboard/note/cycle/
  initiative detail pages render.
- **Runtime/integrations/security:** SCIM bearer auth on every `/scim/v2`
  route with SCIM error shape; MCP POST auth (GET/DELETE 405); OAuth/OIDC/
  protected-resource discovery docs; inbound git webhook signature
  verification (empty secret refused); SSRF validation for webhook create/
  update and document/import URL fetches; outbound webhook HMAC signing;
  trusted redirects for reset/verify/magic-link callbacks; admin/auth guards
  on god updates, connected apps, permission catalog, initiative attachment
  delete and board create; project-manage checks on project mutations and
  role mutations; anonymous issue access returns 401; checklist/item/worklog
  mutations enforce project access; API key from query string removed;
  attachment rendering sandboxed; S3-compatible storage backend and OIDC
  provider scaffolding; worker loops for imports, notifications, schedules,
  webhooks and web push.
- **Core API:** issue feed `{items,nextCursor}` plus grouped/counts and
  upstream `FeedItem` with top-level reactions; `PATCH /issues/{id}`
  camelCase normalization (`normalizeIssuePatch`, labels, dates, null clears);
  issue links `IssueLink {id,kind,direction,issue}`; checklists
  `{id,content,done,position}` with reorder fixed to `issue_checklist_item`;
  watchers `IssueWatcher[]`; attachments with public `url`; cycles and
  initiatives upstream DTOs (reports/capacity/groups/velocity, workspace
  initiative routes); favorites and folders; roles page/usage/reassign;
  invite view/accept envelopes; `orderedIds` reorder bodies; typed custom
  field writes; team/workspace avatar upload.
- **Avatars/storage:** `validKey()` accepts common image extensions while
  keeping traversal safety; avatar URLs normalize to `/avatars/{id}/raw`;
  upload was verified in the UI (replaces initials after reload). `GET /me`
  still returns `image: null` after upload; the UI resolves through
  `/media/avatars/<user>/raw`.

### Remaining known gaps / P0-P1
- **Rebuild + retest:** several source fixes landed after the 16:02 binary
  (project-scoped docs routes, search `column`, god lists, shares fields,
  invite `RETURNING`, dashboard bare fields, detail GETs). The 2026-12-17 E2E
  reports describe that binary, not final HEAD.
- No open P0 in the Go API from the sweep. P1s still open:
  - Join requests: no `join_request` table/store, so `GET /join-requests` and
    `GET /workspaces/{id}/join-requests` stay unimplemented.
  - Public share page `/share/issue/<token>` 500s in Next despite a 200 from
    the Go API (not fixable in the Go repos); `/p/*` and bogus `/share/*`
    also 500 from Next.
  - Comment writes still return raw `Activity` instead of `FeedItem`
    (`POST /issues/{id}/comments`, `PATCH /comments/{id}`); archive/delete
    ignore the `subtasks=cascade|detach|reassign` disposition;
    `PUT /attachments/{publicId}` renames instead of replacing content; feed
    grouping uses the recorded column name and port-specific activity
    payloads; invite create/renew still return `{invite,link}` instead of the
    upstream result DTOs.
  - Team cycles: `cycle.team_id`/nullable `project_id` is not modelled, so
    `POST /teams/{id}/cycles`, `GET /teams/{id}/cycles/velocity` and
    `PUT /teams/{id}/cycle-mode` are missing (`teamId` is null for project
    cycles).
  - Auth/security leftovers: anonymous `GET /me` returns 200
    `{authenticated:false}` (upstream 401; bundled web depends on 200);
    `/docs` and `/docs/json` are public; unknown `/api/auth/*` paths answer
    200 `{ok:true}`; MCP accepts browser sessions; agent runner tokens are
    accepted from `?token=`; `testInvocation` uses `http.DefaultClient`
    without SSRF checks; project-template publish/update/delete require only
    membership; the last team owner is not protected on removal;
    forgot-password has no rate limit.
  - Best-effort report data: cycle `days`/`movedIssues`/`waiting`/
    `timeInColumns` and initiative burnup forecast are empty/zero without
    entered-at history joins; initiative feed ignores limit/cursor; capacity
    per-person `usual` is null; `Role.system` is always false.
- Background-job log warnings on the old binary (`no such column:
  lease_until` for webhook/schedule claims, `claimed_by` for import jobs) are
  what the runtime migrations are meant to cover; re-check after rebuild.
- **Deploy:** synteq still runs the old custom-SPA image. After retest,
  rebuild/push `neurorune/itsaplan:latest` and follow the deploy
  plan in the 2026-12-17 section (upstream web container + Caddy split).
  Synteq stays SQLite-only.
- Both working trees are uncommitted; commit/push when the user approves.

---

Last updated: 2026-12-18 (new section above; the 2026-12-17 handoff follows). Read this before touching any files.
Repo / working directory: `/home/ubuntu/go-ports/itsaplan-sqlite`

## Current goal

Serve the **unchanged upstream web UI** from upstream self-hosted
`ghcr.io/croffasia/itsaplan-web:1.15.0` (Next.js standalone SSR) against the
Go/SQLite API, and make every user flow work end to end **locally first**.
No custom hand-written SPA views. The live site on synteq is still the old
custom-SPA image until local E2E passes and a new image is built/pushed.

Brand name is **`itsplan`** (lowercase), not “It’s a Plan”. This was clarified
by the user (speech-to-text artifact). Backend/mailer/config branding was
changed to `itsplan`; upstream web’s own hardcoded product name is unchanged.

## Safety / environment rules (strict)

- 2-core / ~3.7 GiB RAM VPS. **Never build Next.js from source** (previous
  attempt used 2.2 GB disk + 43% RAM and was killed). Use the prebuilt upstream
  web image. Never run concurrent heavy Go builds/tests/Docker builds. Serial
  only with `GOMAXPROCS=1 GOFLAGS=-p=1`, explicit `timeout`.
- Do not run recursive `grep -R` over repo roots, `.git`, `node_modules`,
  upstream. Use `timeout rg` on explicit paths.
- Never print/log secrets, SMTP password, encryption keys, `.env` values, or
  credentials. Local SMTP settings live in `/tmp/opencode/itsaplan-local/smtp.env`
  (mode 600, not in repo).
- Disk was cleaned from ~15 GB free → ~20 GB free by removing regenerable caches
  (`.bun/install/cache`, pnpm stores, `shopnex-go/upstream/node_modules`,
  stale `/tmp/opencode` test dirs, apt cache). Do not delete Docker
  images/volumes/repos without explicit direction; local test web image is
  currently present.
- Keep synteq SQLite-only; never install/pull/run Postgres there. Leave Plane,
  ShopNex, Trypost and their Caddy files alone.

## What exists / is running locally

Local test stack (all under `/tmp/opencode/itsaplan-local/`):

- Go binary: `/tmp/opencode/itsaplan-local/itsaplan` (built cleanly from repo)
- Local restart script: `/tmp/opencode/itsaplan-local/restart.sh`
  - Go app: `MODE=all`, `ADDR=127.0.0.1:18082`, `APP_URL=http://localhost:18000`,
    `APP_NAME=itsplan`, fresh-ish SQLite DB at
    `/tmp/opencode/itsaplan-local/data/itsaplan.db`, uploads alongside.
    Logs: `/tmp/opencode/itsaplan-local/app.log`. PID: `app.pid`.
  - Local Caddy: `http://localhost:18000`; `handle_path /api/*` strips one
    `/api` → `127.0.0.1:18082`; everything else → `127.0.0.1:13001`.
    Config `/tmp/opencode/itsaplan-local/Caddyfile`, logs `caddy.log`, PID `caddy.pid`.
- Upstream web container: `docker` container `itsaplan-web-local` (host network,
  memory capped 384m, `PORT=13001`, `HOSTNAME=127.0.0.1`,
  `API_URL=http://localhost:18000/api`,
  `SERVICE_URL_API=http://127.0.0.1:18082`, image
  `ghcr.io/croffasia/itsaplan-web:1.15.0`). Do not rebuild it; reuse it.
- Local SMTP: `smtp.purelymail.com:587` STARTTLS, user `hello@mirainikki.xyz`,
  From `itsplan <hello@mirainikki.xyz>`. Password stored only in mode-600
  `smtp.env`. **Verified end-to-end**: password-reset email delivered, log line
  `email delivered`.
- Test data in local DB: user `hello@mirainikki.xyz` (display Hello, username
  `hello`), workspace slug `hello`, team slug `hello-_te` (initial random-ish
  slug; safe to reset local DB if needed), project key `TST` / name
  `Test Project`, issue `TST-1` "First issue". Cookie jar for that session:
  `/tmp/opencode/itsaplan-local/cookies.txt`.
- Browser automation without Playwright package: headless Chromium shell at
  `/tmp/opencode/pw-browsers/chromium_headless_shell-1254/chrome-headless-shell-linux64/chrome-headless-shell`,
  driven by raw CDP via Node 22 (`/home/ubuntu/.local/share/mise/installs/node/22.24.0/bin/node`).
  Scripts:
  - `/tmp/opencode/cdp-check.mjs` (login/root/project basic check)
  - `/tmp/opencode/cdp-sweep.mjs` (accepts route paths as argv, logs console
    exceptions + HTTP >=400 + rendered text; uses local cookie jar)
  Both launch Chrome with `--no-sandbox --remote-debugging-port=9222
  --user-data-dir=/tmp/opencode/chrome-profileN --disable-dev-shm-usage`.
  Kill Chrome PID after each run. Playwright node module was deleted with the
  other cache; do not pull huge browser packages.
- Upstream reference checkout: `/tmp/opencode/itsaplan-upstream` (v1.15.0,
  commit `b4c9897`). It is in tmpfs/RAM-ish; keep until done if possible.

## Proven working locally (through real upstream Next UI/API routing)

- `GET /login` renders actual upstream Next.js app (not custom SPA).
- Better-auth signup/session works through upstream path
  `/api/api/auth/sign-up/email` (Caddy strips one `/api`; Go strips `/api` to
  mux `/auth/...`). Cookies set: `itsaplan_session` and
  `better-auth.session_token`; HTTPS adds `__Host-` names.
- Password-reset email sends via SMTP STARTTLS and logs `email delivered`.
- Project board page `/hello-_te/TST` rendered real upstream UI with user HE,
  project/team sidebar, issue `TST-1`, columns, no console/HTTP errors after
  the last fixes.
- Real UI route sweep (headless Chromium) had **no errors** for: `/login`,
  project board, members, cycles, docs, notes, dashboards, initiatives,
  agents, settings pages (general/states/labels/issue-types/custom-fields/
  issue-templates/actions/webhooks/configuration), `/account/preferences`,
  `/account/notifications`, `/god`, `/god/users`.
- Last sweep was interrupted by the user after `/settings/general`; remaining
  tested pages (accounts/API keys/teams/god subpages/agents schedules) are not
  fully verified.
- Known current bug in sweep: `/hello-_te/TST/agents/schedules` threw
  `TypeError: Cannot read properties of undefined (reading 'some')` (likely
  `/projects/{key}/agent-schedules` response shape).
- Earlier sweep error on `/hello-_te/TST/docs/-/all` was a 404 route (wrong
  guessed URL) + stale dashboard fallback text; not necessarily a real bug.

## Code changes made this session (uncommitted in repo)

Build succeeds: `GOMAXPROCS=1 GOFLAGS=-p=1 CGO_ENABLED=0 go build ./cmd/itsaplan`.

New files:
- `internal/api/webcompat.go` — upstream DTO helpers (permissions matrix,
  workspace/team/project maps, page wrapper, issue base/detail maps, prefs
  boolean normalization, cycle status).
- `internal/api/webcompat_routes.go` — workspace cycle lists/groups/completed/
  permissions, team cycle-mode, team MCP GET; other team routes already existed
  in `misc.go`/`workspace_extra.go`.
- `internal/store/webcompat_store.go` — analytics stats/breakdown/pulse/
  throughput/activity upstream shapes.
- `internal/api/backend_a_betterauth.go` — better-auth compatible auth routes
  (`registerAuth` in `auth_handlers.go` registers `/auth/*`; reachable via
  `/api/auth/*` and `/api/api/auth/*` with proxy stripping).
- `internal/auth/oidc.go`, `internal/mailer/templates.go`,
  `internal/security/signing.go`, `internal/security/ssrf.go`,
  `internal/storage/s3.go`, `internal/storage/backend_c_s3.go`,
  `internal/store/backend_a_parity.go`, `internal/store/backend_a_store_extra.go`,
  `internal/store/backend_c_store.go`,
  migrations `0010_backend_a_parity.sql`, `0030_backend_c_parity.sql`,
  `0040_runtime_queue.sql`.
- `ITSAPLAN_PARITY_AUDIT.md` — detailed upstream-vs-local audit with P0/P1/P2.

Key modified behavior:
- `internal/api/workspaces.go`: `GET /workspaces` uses upstream-shaped summaries
  (role/canCreateTeam/etc.), workspace detail flat; `GET /teams` shaped team
  summaries with permissions; create/update team flat map; team members paged;
  team projects paged; create project returns flat project DTO.
- `internal/api/projects.go`: `GET /projects` returns array (was wrapper);
  `GET /projects/{ref}` returns upstream `ProjectScaffold`
  (project/columns/issueTypes/labels/labelGroups/assignees/customFields/
  issueTemplates/viewer/permissions/sharingEnabled); update project flat map.
- `internal/api/issues.go`: board returns `{issues: BoardIssue[]}` flat array
  with links/subtaskCount/checklists and no description; issue detail creates
  `IssueWithWatchers`-shaped map; create/update/archive/restore return flat
  Issue-shaped maps; `GET /issues/{id}` flat detail.
- `internal/api/project_extra.go`: `projectAnalytics` now returns upstream
  shapes for stats/breakdown/pulse/throughput/burnup/activity/agent-*/webhook-*
  and workspace cycles routes handled new file.
- `internal/api/misc.go`: account preferences uses `PreferenceMap` with boolean
  normalization (not broken `UserPreference` `row_to_json`); hotkeys returns map
  `{}`; storage settings upstream shape; api-docs `{visible:true}`; invite-search
  `{enabled:bool}`; permission catalog `{resources,actions}`; boards list array
  (never null) with upstream fields; notification list `{items,nextCursor}`;
  unread `{unread}`; account notification preferences upstream nested shape.
- `internal/api/planning.go`: custom fields list maps `[]` not null; views use
  `ViewResponseMap`; cycle options include `status`.
- `internal/api/projects.go`: project members paged `MemberPage` with
  `ownerCount`.
- `internal/api/workspace_extra.go`: team project defaults `{defaultAgentIds}`,
  team project options/ref/mcpEnabled, team project detail viewer shape,
  team project members paged, team MCP PATCH.
- `internal/store/backend_a_parity.go`: fixed SQLite aggregate timestamp scan
  (`max(i.updated_at)` → NullString + `parseDBTime`); helper exists in
  `internal/store/store.go`.
- `internal/storage/backend_c_s3.go`: renamed duplicate internal SigV4 helpers
  (`cAWSEscapePath`, etc.) to compile alongside `s3.go`.
- `internal/store/backend_c_store.go`: fixed map-index address compile error in
  `ImportJobLogSummary`.
- `internal/mailer/mailer.go`: logs delivery success/failure (no secrets);
  branding switched to itsplan.
- Branding `itsplan`: config default APP_NAME, SMTP_FROM default, mailer
  footer/templates, backend auth email text, worker instruction, `.env.example`,
  `docker-compose.yml`, local embedded SPA assets (SPA not used in prod).
- `internal/api/auth_handlers.go` / `backend_a_betterauth.go`: `auth-config`
  upstream fields, `/me`, signup/login/session/logout/etc., forgot-password
  actual mail send, password reset tokens, etc.
- `internal/config/config.go`, `auth/auth.go`, `security/*`, `storage/*`,
  `mailer/*`, `telegram/*` runtime-agent hardening from earlier subagent.

## Known remaining gaps / next work

1. **Continue E2E frontend sweep/FIX** with local stack and headless Chromium:
   - All routes in upstream `apps/web/src/app` (account pages, workspace/team
     settings, cycles, initiatives, docs tree/page, notes board, dashboards
     CRUD, agents/chat/schedules/queue, MCP/API docs, god pages, shares,
     invites, onboarding, create team/project/issue/comment/edit flows).
   - Fix `/agents/schedules` exception first: inspect
     `apps/web/src/lib/api/endpoints/agentSchedules.ts` vs local response(s),
     likely `/projects/{key}/agent-schedules` needs array items or options shape;
     also `GET /projects/{key}/agent-schedules/agents/options`,
     `/teams/{teamId}/agent-runs/...` etc.
   - Verify actual signup/login/logout UI interaction (not just cookie injection),
     create workspace/team/project/issue via UI forms, add comment, move issue,
     docs create/edit, notes, settings saves, invite flow, API key create.
   - Compare every failed/slow UI action against upstream API endpoints in
     `/tmp/opencode/itsaplan-upstream/apps/web/src/lib/api/endpoints/*` and
     provide correct response shapes.
2. **Docs / Notes / Dashboards / Search / Notifications parity** — Backend B
   agent made no code changes before stopping. Global `/documents/*` routes,
   team/workspace docs spaces/home/search/settings, CRDT/step endpoints,
   revisions/assets/shares, note boards visibility/membership/paging,
   dashboard CRUD edge cases, search shapes remain incomplete/legacy.
3. **Agents / integrations / enterprise parity** — Backend C only added store
   helpers + migrations + S3 scaffold; API handlers for MCP JSON-RPC (currently
   3-tool stub, no auth/tools-call), SCIM bearer verification/groups mappings,
   Slack/Discord/platform stubs in `misc.go:1350+`, Git integrations, imports
   live fetching, webhooks SSRF/signing/retries/event shapes are not wired.
4. **Runtime/worker/bot** — Runtime agent added `internal/security/ssrf.go`,
   `signing.go`, `mailer/templates.go`, `storage/s3.go`, `auth/oidc.go`,
   config/env hardening, `0040_runtime_queue.sql`; **worker.go and bot.go
   background jobs were not upgraded** (webhook delivery/retry, notification
   outbox email/telegram/push, import jobs, schedule leases/reminders, bot
   commands/unlink/search). API app still passes concrete `*storage.Local` to
   `api.Server.Storage` (BlobStore interface not adopted). OIDC provider not
   wired to API callback flow.
5. **Tests**: run `gofmt`, `go vet ./...`, `go test ./... -count=1` serially
   with `GOFLAGS=-p=1`; add API contract/E2E tests. No final test suite has been
   run after all edits yet. Build passed once after core changes.
6. **Deploy**: after local E2E passes, rebuild/push
   `neurorune/itsaplan:latest`, update synteq `/home/star/itsaplan`:
   - add `web` service using `ghcr.io/croffasia/itsaplan-web:1.15.0`
     (memory limit ~384m, host port `127.0.0.1:8003:3001`, depends_on app
     healthy, `API_URL: https://itsplan.mirainikki.xyz/api`,
     `SERVICE_URL_API: http://app:8080`, `NODE_ENV=production`, `PORT=3001`,
     `HOSTNAME=0.0.0.0`);
   - update Caddy `itsplan.mirainikki.xyz` to route `handle_path /api/*` →
     `127.0.0.1:8002` and root → `127.0.0.1:8003`;
   - set `APP_NAME=itsplan` and SMTP vars in `/home/star/itsaplan/.env`
     (`SMTP_HOST=smtp.purelymail.com`, `SMTP_PORT=587`, `SMTP_TLS=true`,
     `SMTP_USER=hello@mirainikki.xyz`, `SMTP_PASSWORD=<secret already known by
     user / see local smtp.env; never print>`,
     `SMTP_FROM="itsplan <hello@mirainikki.xyz>"`) mode 600;
   - verify synteq app/web health, HTTPS login/signup, SMTP email, and ensure
     `https://plane.mirainikki.xyz` stays on Plane (port 8001) and
     `itsplan.mirainikki.xyz` on this stack.
   - Earlier accidental staging on synteq was reverted: compose backup restored,
     container `itsaplan-web-1` removed, compose has no `web` service yet;
     official image may remain pulled on synteq.
7. **Local agent artifacts**: `/tmp/opencode/itsaplan-local/smtp.env` contains
   SMTP secret; never print. `/tmp/opencode/itsaplan-local/data/itsaplan.db`
   is disposable local test DB. `/home/ubuntu/go-ports/itsaplan-sqlite`
   uncommitted changes need commit/push when ready.

## Useful commands

```bash
# local restart Go + Caddy
/tmp/opencode/itsaplan-local/restart.sh
# local web health
curl -sS -o /dev/null -w '%{http_code}\n' http://localhost:18000/login
# local API health
curl -sS http://127.0.0.1:18082/healthz
# inspect local app logs
tail -50 /tmp/opencode/itsaplan-local/app.log
# build Go (serial, low memory)
cd /home/ubuntu/go-ports/itsaplan-sqlite && GOMAXPROCS=1 GOFLAGS=-p=1 CGO_ENABLED=0 go build -trimpath -o /tmp/opencode/itsaplan-local/itsaplan ./cmd/itsaplan
# run CDP route sweep (launch chrome first, kill after)
/tmp/opencode/pw-browsers/chromium_headless_shell-1254/chrome-headless-shell-linux64/chrome-headless-shell --no-sandbox --disable-gpu --disable-dev-shm-usage --remote-debugging-port=9222 --user-data-dir=/tmp/opencode/chrome-profileX about:blank &
/home/ubuntu/.local/share/mise/installs/node/22.24.0/bin/node /tmp/opencode/cdp-sweep.mjs '/hello-_te/TST/settings/general' '/account/preferences'
# synteq checks (do not deploy until local E2E passes)
ssh synteq 'cd /home/star/itsaplan && docker compose ps && docker compose logs app --tail=50'
```

## Final confirmation (2026-12-18, 01:38 rebuild)

- API E2E sweep: **157/162 pass**; same 5 known data/schema gaps
  (join-requests x2, `/boards/1`, agent skill/tool detail). No shape or
  missing-route failures.
- God mode pages render on the running rebuild: `/god/users` 2 rows,
  `/god/teams` 1 row, `/god/projects` 1 row, `/god/roles` 1 row; team settings
  members page 1 row. No JS exceptions (CDP smoke, port 9231).
- `app.log` clean: no worker/lease errors.

## Final confirmation (2026-12-18, 04:02 rebuild with migration 0090)

- Final SQLite E2E against the running binary: base API sweep **159/162**
  (only the known data-dependent 404s on empty `board`/`agent_skill`/
  `agent_tool` tables), new-route probes **115/116** (the one SHAPE is the
  old `url` expectation; the final share response is exactly
  `{token, expiresAt}`), final share/notification assertions **68/68**,
  browser smoke **11/11** (CDP 9234; Chrome killed, port freed).
- Share endpoints: issue and view share return `{token, expiresAt}` with no
  `url`; unshare returns 204; `GET /projects/{ref}/shares` carries
  `extended`/`expiresAt` and `includeChildren`/`includeIssues` without token
  leaks; `GET /issues/{id}/share/documents` is
  `[{documentId,title,expiresAt}]`; the public view header is
  `{name,icon,display,extended}`; public issue/view bundles are scaffolded
  and redacted; invalid or past expiry returns 400 and expired public links
  404.
- Migration added: **0090** (`notification_delivery.project_id` nullable via
  table rebuild; the 04:02 restart applied it). A join-request notification
  now delivers with NULL `project_id`; `app.log` since 04:02 has no NOT NULL
  warning, no ERROR and no panic.
- The PostgreSQL sibling's final live E2E run was **226/226**.
- Remaining gaps: the empty-table 404s above, the outdated `url` assertion
  in `api-e2e-new.mjs`, team velocity lists finished cycles only, and
  `GET /join-requests/workspaces` 403 while personal workspaces are on
  (default). No Go source change was needed this round.
