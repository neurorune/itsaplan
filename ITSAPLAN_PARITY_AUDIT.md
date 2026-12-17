# It's a Plan — Go/SQLite parity audit

Snapshot: 2026-12-17 ~13:10 UTC.
Local tree was being edited concurrently during this audit (config/auth/runtime/backend parity files appeared or changed between reads). Treat line numbers as approximate and re-check `git status` before acting.

Repos:
- Local port: `/home/ubuntu/go-ports/itsaplan-sqlite`
- Upstream: `/tmp/opencode/itsaplan-upstream` @ `b4c9897`, version `1.15.0`

Sources inspected: upstream `apps/api`, `apps/worker`, `apps/bot`, `apps/web`, `packages/db`, `packages/auth`, `packages/runner`; local `internal/config`, `internal/migrations`, `internal/store`, `internal/api`, `internal/worker`, `internal/bot`, `internal/runner`, `internal/web`.

---

## 1. Environment / configuration

### Upstream variables (from `.env.example` + `process.env` scan)
`DATABASE_URL`, `POSTGRES_*`, `API_URL`, `APP_URL`, `GIT_WEBHOOK_BASE_URL`, `PRIVACY_URL`, `TERMS_URL`, `API_PORT`, `WEB_PORT`, `BETTER_AUTH_SECRET`, `PASSKEY_RP_ID`, `PASSKEY_RP_NAME`, `COOKIE_DOMAIN`, `CLIENT_IP_HEADER`, `TRUSTED_PROXIES`, `BACKUP_DIR`, `BACKUP_RETENTION_DAYS`, `SKIP_PRE_MIGRATION_BACKUP`, `BUILD_MIGRATIONS_DIR`, `S3_ENDPOINT`, `S3_BUCKET`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`, `S3_REGION`, `S3_FORCE_PATH_STYLE`, `S3_EXTERNAL_ENDPOINT`, `APP_ENCRYPTION_KEY`, `SSRF_ALLOWED_HOSTS`, `S3_*`, `EMAIL_FROM`, `NOTIFICATIONS_EMAIL_FROM`, `WEB_PUSH_VAPID_PUBLIC_KEY`, `WEB_PUSH_VAPID_PRIVATE_KEY`, `WEB_PUSH_SUBJECT`, `TELEMETRY_DISABLED`, `DO_NOT_TRACK`, `TELEMETRY_DEBUG`, `CUSTOM_TOOLS_TOKEN/PATH/MEMORY/CPUS/DIR`, `VERSION`, `BUILD_NAME`, `NODE_ENV`, plus runner client vars `ITSAPLAN_*`.

Important architecture difference: upstream stores most provider credentials/settings **in the DB** (`god:*` settings and encrypted `app_secret`/`integration_credential`) and exposes them in god mode; local originally loaded mail/OIDC/Telegram/AI from env. Local `internal/config/config.go` was recently extended and now parses many upstream vars (S3, SSRF allowlist, cookie/trusted proxy, telemetry flags, worker tuning, `WEB_PUSH_*`, `EMAIL_FROM`); however **parsed values are largely unused** outside config:
- `rg` for `S3Endpoint|S3Bucket|SSRFAllowedHosts|TrustedProxies|ClientIPHeader|CookieDomain|...` outside config returned none at the time of audit (storage still `storage.NewLocal`; worker still hardcoded intervals; trusted proxies/client-IP header not wired).
- Local auth/settings still env-first (`ALLOW_SIGNUP`, `OIDC_*`, `SMTP_*`, `TELEGRAM_BOT_TOKEN`, `OPENAI_API_KEY`) while upstream reads god-mode DB settings.
- Still missing env parsing/usage: `BETTER_AUTH_SECRET` (no better-auth binary), `GIT_WEBHOOK_BASE_URL` (local uses `APP_URL`), `PRIVACY_URL`, `TERMS_URL` (upstream web reads them), `PASSKEY_RP_ID/NAME`, `BUILD_MIGRATIONS_DIR`, `BACKUP_DIR/RETENTION/SKIP_PRE_MIGRATION_BACKUP`, `TELEMETRY_DEBUG`, `CUSTOM_TOOLS_*`, `API_PORT`/`WEB_PORT` (local uses `PORT`/`ADDR`/`WEB_ADDR`), upstream `S3_SESSION_TOKEN` not reference.
- Local-only env names: `DB_PATH`, `DATABASE_MAX_CONN`, `STORAGE_DIR`, `MAX_UPLOAD_MB`, `SESSION_TTL_HOURS`, `APP_NAME`, `APP_VERSION`, `LOG_LEVEL`, `GITHUB_TOKEN`, `OPENAI_*`, `AGENT_MODEL`, `WORKER_POLL_MS`, `WORKER_CONCURRENCY` (inherent SQLite/single-binary design).

---

## 2. Database schema / models

Upstream: 250 Drizzle migrations (`packages/db/drizzle/0000…0250`) and **129 tables** in `packages/db/src/schema/{app,auth,scim}.ts`.
Local: **81 app tables** in `internal/migrations/{0001_init,0002_extra,0003_misc,0004_platform,0010_backend_a_parity,0030_backend_c_parity,0040_runtime_queue}.sql` (0010+ are in-flight additions; latest check also had `0030_backend_c_parity.sql`, `0040_runtime_queue.sql`).

### Missing tables (57 in initial comparison; re-check against latest migrations)
- Auth/better-auth: `account`, `passkey`, `jwks`, `oauth_client`, `oauth_client_resource`, `oauth_consent`, `oauth_access_token`, `oauth_refresh_token`, `oauth_client_assertion`, `oauth_resource`.
- Secrets/settings: `app_secret`.
- SCIM: `scim_user`, `scim_group`, `scim_group_member`, `scim_group_mapping` (local SCIM maps teams/users directly).
- Documents: `document_space`, `document_space_editor`, `document_step` (local `document_collab_step`), `project_document_member`, `project_document_initiative` (local `document_initiative`), `revision`.
- Favorites: `favorite`, `favorite_folder` (local only per-entity favorite tables: issue/board/initiative/view).
- Issues/dev/import: `issue_key_alias`, `issue_import`, `issue_template_label`, `issue_field_option`, `issue_field_member`, `issue_development_link`, `issue_development_check` (local stores dev links as JSON in `project_setting`).
- Notifications: `notification_delivery`, `push_subscription`, `user_notification_default`, `team_notification_setting`.
- Integrations/messaging: `user_slack_account`, `workspace_slack_setting`, `slack_link_request`, `workspace_discord_setting`, `discord_link_request`, `template_publisher`.
- Workspace/team: `workspace_join_request` (plus join-request responders fields), `board_team`, `project_template_team`, `team_git_connections` (upstream managed repositories tables).
- Git: `git_managed_repository`, `git_comment_link`, `git_repository_label`.
- Agents: `agent_chat_event`, `agent_chat_usage`, `agent_skill_link`, `agent_tool_link`, `agent_field_trigger`, `model_price` differs (upstream workspace/provider/model rates vs local model-only).
- Imports: `import_record`, `import_job_log`.
- Note boards: `note_board_member`.

### High-impact schema/model mismatches on existing tables
- `initiative`: local still `project_id NOT NULL`; upstream is `workspace_id NOT NULL`, nullable `team_id` (global initiatives/team-led initiatives). See upstream 0232/0233/0234 and `packages/db/src/schema/app.ts` `initiative`.
- `cycle`: local `project_id NOT NULL`; upstream allows `project_id` **or** `team_id`, plus `rolled_over_at`. Team cycles/cycle-mode cannot be represented locally.
- `project_document`: local lacks `workspace_id`, `team_id`, nullable `project_id`, `content_json`, `cover`, `cover_position` (and document spaces). Local `metadata` JSONA instead of upstream typed columns.
- `project` key uniqueness is case-insensitive local vs upstream plain unique; local key case normalization may collide differently.
- `user`: local has custom `password_hash`/`role`/`is_agent` on `user`; upstream better-auth uses `account` table + `user.role` (`user`/`god`), `ready_at`.
- `apikey`: local minimal hash-only row; upstream better-auth apiKey fields (`key`, `start`, `referenceId`, rate-limit/expiry, encrypted agent keys in `ai_agent`).
- `user_preference`: local 0010 adds several columns, but still missing `seen_version`; defaults differ (`show_chat_by_default=true`, `palette=violet` vs upstream `false`/`default`).
- `model_price`: local global `(model)` pricing; upstream workspace-scoped `(workspace_id, provider, model, input, output, cache_read, cache_write)`.
- `team_member`/`project_member` roles: local has role strings and 0010 adds role_id; upstream fixed team roles `owner|manager|member|agent` and `source in ('invite','scim')`.
- `ai_agent`: local stores `runner_token`, `invocation_secret` plaintext-ish; upstream stores encrypted api key/invocation secret fields, `model_credential_id`, `reasoning_effort` (0010 doesn't add all).

---

## 3. API route inventory (upstream REST vs local Go)

Automated comparison: upstream route extraction from `apps/api/src/modules/**/index.ts` + `app.ts` (+ SCIM prefix `/scim/v2`) gives ~693 method+path pairs; local `mux.HandleFunc` registration ~682 routes currently. Many local routes are parity aliases; notable gaps below are high confidence (excluding paths matched via local rewrite/aliases noted).

### High-confidence missing routes by area

**Global Documents routes (`apps/api/src/modules/documents/index.ts`)** — local only registers project-scoped `/projects/{projectRef}/documents/...` equivalents; upstream web calls global `/documents/:documentId` everywhere:
- `GET/PATCH/DELETE /documents/:documentId`
- `GET /documents/:documentId/{access-candidates,assets,comments,export,initiatives,issues,mention-candidates,revisions,steps}`
- `GET /documents/:documentId/revisions/:revisionId`
- `GET /documents/:documentId/assets/:publicId/{raw,view}`
- `GET /documents/for-initiative/:initiativeId`
- `POST /documents/:documentId/{access,archive,assets,assets/from-chat,assets/import,comments,duplicate,initiatives,issues,lock,move,ownership,restore,session,steps,unlock}`
- `POST /documents/:documentId/revisions/:revisionId/restore`
- `PATCH /documents/:documentId/comments/:commentId`, `PATCH /documents/:documentId/{pin,preferences}`
- `DELETE /documents/:documentId/{assets/:publicId,initiatives/:initiativeId,issues/:issueId}`
- Team/workspace docs: `GET/POST /teams/:teamId/documents`, `GET/PATCH /teams/:teamId/documents/settings`, `GET/POST /workspaces/:workspaceId/documents`, `GET /workspaces/:workspaceId/documents/{home,search}`, `GET/PATCH /workspaces/:workspaceId/documents/settings`
- `GET /projects/:projectKey/documents/linkable`
- Local has project-scoped `for-issue`/`for-initiative` via middleware rewrite from `/documents/for-*`, so those are functionally present; `/documents/for-initiative/:id` global is missing.

**Favorites** — local has per-entity favorites but not upstream workspace favorites/folders:
- `GET/DELETE /workspaces/:workspaceId/favorites`
- `PUT /workspaces/:workspaceId/favorites/layout`
- `POST /workspaces/:workspaceId/favorites/folders`
- `PATCH/DELETE /favorites/folders/:folderId`

**Join requests** — no routes or tables:
- `POST /join-requests`
- `GET /join-requests/workspaces`
- `GET /join-requests/:joinRequestId`
- `POST /join-requests/:joinRequestId/{accept,decline,reopen}`

**Cycles / team cycles**:
- `GET /cycles/:cycleId/capacity`
- `GET /projects/:projectKey/cycles/groups`
- `GET /teams/:teamId/cycles/velocity`
- `GET/PUT /teams/:teamId/cycle-mode`
- `POST /teams/:teamId/cycles`
- `GET /workspaces/:workspaceId/cycles`, `/cycles/completed`, `/cycles/groups`, `/cycles/permissions`, `/cycles/velocity`

**Initiatives (global/workspace)**:
- `GET/POST /workspaces/:workspaceId/initiatives`
- `GET /workspaces/:workspaceId/initiatives/{awaiting,groups,labels/options,linkable,owners/options,permissions}`
- `GET /projects/:projectKey/initiatives/groups`

**Agent schedules**:
- `GET /agent-schedules/types/options`
- `GET /projects/:projectKey/agent-schedules/agents/options`
- `GET /workspaces/:workspaceId/agent-schedules`
- `GET /workspaces/:workspaceId/agent-schedules/{agents,projects}/options`

**Workspace agents / avatars**:
- `GET /workspaces/:workspaceId/ai-agents`
- `GET /workspaces/:workspaceId/ai-agents/providers/options`
- `POST/DELETE /teams/:teamId/avatar`
- `POST/DELETE /workspaces/:workspaceId/avatar`
- `POST/DELETE /teams/:teamId/ai-agents/:agentId/avatar`

**Webhooks / imports / slugs / god**:
- `GET /webhooks/:webhookId/secret`
- `GET /import-jobs/:id/log` (local has `POST /import-jobs/{id}/{action}`, not read log; job pause/resume/cancel route shape differs from upstream `/pause`, `/resume`, `/cancel`)
- `GET /slugs/:slug`
- `GET /god/join-targets`
- `/god/*-settings` GET/PUT are registered dynamically in local loop and match most keys; values are merely stored JSON and not wired to runtime behavior.
- Incoming `/webhooks/git/:id` and `/webhooks/github/:id` are rewritten to local `/incoming-webhooks/git|github/{id}`; route present but handler is a stub.

### Routes present locally but stubbed / fake / simplified (evidence)
- `internal/api/misc.go:1350-1410` explicit "platform integration stubs":
  - `slackAccounts` → `[]`; `slackComplete/slackLink/slackUnlink` → `{ok:true}` (no Slack OAuth/API/table).
  - `platformAccount` → Discord always `connected:false`; Telegram reads local account.
  - `platformComplete` Discord → `{ok:true}`; `platformUnlink` Discord no-op.
- `internal/api/misc.go:1148-1153` `connectedApps` → `[]`; `removeConnectedApp` → `{ok:true}`.
- `internal/api/misc.go:1207-1210` `gitAccountRepositories` → `[]`; `checkGitAccount` returns `{ok:true}` without contacting provider.
- `internal/api/misc.go:1332-1334` `linkPreviews` → `[]` (no metadata fetch/cache).
- `internal/api/misc.go:1346-1348` `syncRev` returns `{rev: now, serverTime}` ignoring `scopes`; upstream returns `{revs:{scope: marker}}` from DB triggers/revisions.
- `internal/api/misc.go:1412-1460` push uses `user_preference.pushSubscriptions` JSON; no `push_subscription` table, no VAPID web-push delivery loop.
- `internal/api/misc.go:1465-1495` root `/` shape differs; `/docs` is static HTML skeleton; `openapi` `/docs/json` is a tiny hardcoded 5-path document, not generated from routes.
- `internal/api/misc.go:1548-1585` MCP:
  - `GET /mcp` emits SSE endpoint text (upstream returns 405);
  - `POST /mcp` exposes only `initialize`, `tools/list` with **3 hardcoded tools** (`list_issues`, `create_issue`, `search`) and **no `tools/call`** (returns method-not-found), no auth/bearer/OAuth/key check, no structured results, no catalog mode (`?tools=catalog`).
  - Upstream MCP has ~259 `mcpTool`/`mcpImageTool` annotations and generated tools from routes (`apps/api/src/mcp/catalog.ts`, `generate.ts`, `mount.ts`).
- `internal/api/misc.go:1847-1848` `godUpdates` returns static `{version, updateAvailable:false, releases:[]}`; never checks releases/updates.
- `internal/api/misc.go:1850-1875` `godScim`/`godScimGroups`/`godScimProjects` reuse team/user handlers, not SCIM tables; tokens stored in `app_setting` and never verified by SCIM routes.
- `internal/api/misc.go:1902-2095` SCIM:
  - no bearer-token validation at all (no lookup/compare of `scim:token`); any request can list/create users/groups;
  - `Schemas` returns `totalResults:0`, `Resources:[]`; ResourceTypes hardcoded 2;
  - no filter/pagination/PATCH path semantics; groups are teams; no `scim_*` tables/group mappings; no `application/scim+json` error body.
- `internal/api/project_extra.go:877-895` `exportImportJob` exports import jobs list, not upstream project JSON export snapshot; `importPreview` returns `{source, projects:[], counts:{}}`; `importTestConnection` always `{ok:false, message:"Import connectors need an API token..."}`.
- `internal/api/issue_extra.go:74-97` issue development returns `commits: []`; `issueDevBranches` returns `[]`; dev links stored as JSON in project settings, not git tables; no real PR/branch/commit sync.
- `internal/api/agents.go:1260-1272` `chatEvents` → `[]`; `chatStream` → `{events:[],status:"done"}` (no SSE/AG-UI streaming); `cancelChat` → `{ok:true}` no-op; `runInitiators` → `[]` (`agents.go:1620`).
- `internal/api/workspace_extra.go:439-445` `teamGitRepositories` → `[]`.
- `internal/api/parity.go:441-453` `discoverGithubSkills` → `{repo, skills:[]}` (no GitHub fetch).
- `internal/api/documents.go:1035-1038` `noteBoardCreators` → `[]`.
- `internal/api/misc.go:370-377` `webhookEventTypes` hardcoded 8 strings; upstream returns grouped event objects with examples and extension events.
- `internal/api/misc.go:475-495` `githubWebhook` only checks webhook row exists and returns `{ok:true,received:true}`; does not verify signature or process PR/push/issue events.
- `internal/api/misc.go:408-415` `webhookDeliveries` returns raw list; upstream returns paged `{items,nextCursor}`.
- `internal/api/misc.go:558-564` `createWebhook` etc minimal; no SSRF URL validation against private ranges (upstream validates and supports `SSRF_ALLOWED_HOSTS`).
- `internal/api/misc.go:1290-1325` inviteSearch/permissionCatalog simplified: permission catalog only 6 coarse keys vs upstream full 28-resource/action matrix (`apps/web/src/lib/api/endpoints/roles.ts`).
- `internal/api/issue_extra.go` and `project_extra.go` project analytics `agent-run-stats` returns `{queued:0}` and webhook-stats `{deliveries:0,failures:0}`; `pulse/activity/breakdown` reuse shallow stats; no analytics parity.

Additional missing/partial capabilities from `rg`:
- `require_closed_checklists` exists in schema/model/settings but no enforcement on moves (no checklist-gate check in issue move/update). Upstream enforces `code: checklist_open`.
- `multi_member` custom field: local 0010 adds JSON `user_ids` on `issue_field_value`, store helper recognizes `multi_member`, but API/schema lacks issue_field_member/option relation tables and field option cardinality; verify full create/update semantics.
- No extension system (actions extensions, web pages, settings sections, sidebar sections, issue sections, activity sources, webhook event extensions, tool sources) matching upstream `apps/web/src/ce/*` and extension tests.
- No team cycles/global initiatives/permissions modeling.

---

## 4. Payload / status shape mismatches (obvious)

- `GET /projects`: upstream returns `Project[]` array where each item has `id, teamId, teamName, teamImage, teamRef, workspaceSlug, key, ref ("<teamRef>.<KEY>"), ..., teamCycles, availableFeatures, role, via, lastActivityAt, isFavorite, isHidden, permissions?`. Local `projects.go:49-65` returns object `{projects, teams, workspace}` with plain `store.Project` rows (no `ref`, `teamRef`, `role`, `via`, `lastActivityAt`, feature availability, etc). Local rich helpers (`backend_a_parity.go:493 ProjectsForUserFull`) exist but are not wired into `listProjects`.
- `GET /projects/:projectKey`: upstream `ProjectScaffold` (project + columns + issueTypes + labels + labelGroups + assignees + customFields + issueTemplates + viewer + permissions + sharingEnabled). Local `projects.go:67-84` returns `{project, team, workspace, columns, issueTypes, labels, labelGroups, members, views, cycles, initiatives, canManage}` — extra/missing fields, no `customFields`, `issueTemplates`, `assignees`, `viewer`, `permissions`; project object lacks `ref`/`teamRef`/`teamCycles`/`availableFeatures`.
- `GET /issues/:id`: upstream returns `IssueWithFields` (flat Issue + fields, links, parent, subtasks, ancestors, watchers, checklists) with `identifier`, nested `initiative`/`cycle`, `loggedMinutes`, `statusSince`, `fieldValues`, `labelIds`, `source`; local `issues.go:1433` returns wrapper `{issue,project,feed,subtasks,checklists,fields,attachments,links,timeline,columns,watchers,favorite,watching}` and local `IssueWithMeta` uses `key`/`projectKey`, no `identifier`/`source`/`statusSince`/`loggedMinutes`/`fieldValues`.
- `GET /issues` / board: upstream board returns `{issues: BoardIssue[]}` with link refs, subtaskCount/checklists, excluded descriptions; local `boardIssues` response differs (verify current handler; local returns list/object shape not `{issues}` with relations).
- `GET /notifications`: upstream paged `{items, nextCursor}` with rich fields `actorImage`, `issueSeq`, `issueStateType`, `document*`, `project*`, `fromState/toState`, `reactionEmoji`, `joinRequestId`, filters `types/from/includeRead/includeSnoozed`, scope query; local returns `{notifications, unread}` (`misc.go:326-337`) with local `store.Notification` fields and ignores most filters/scope/cursor. `GET /notifications/unread` upstream `{unread}` (local `{count}`).
- `GET /settings/version`: upstream `{version}`; local `{version,name,go}` (`misc.go`).
- `GET /settings/invite-search`: upstream `{enabled:boolean}`; local returns list of matching users from `q` (`misc.go:1301`) — completely wrong contract.
- `GET /settings/api-docs`: upstream `{visible:boolean}`; local `{enabled:true,url:"/docs"}`.
- `GET /settings/storage`: upstream `{maxAttachmentMb,maxAvatarMb,attachmentMimeTypes,projectQuotaMb}`; local `{backend:"local",maxUploadBytes,canManage,root}`.
- `GET /settings/whats-new`: upstream `{version,pending,releases[],backup,migration}`; local `[]`; `POST /settings/whats-new/seen` upstream `{version}` vs local `{ok:true}`.
- `GET /sync/rev?scopes=...`: upstream `{revs:{scope:"marker"}}`; local `{rev,serverTime}` ignores scopes.
- `GET /embed-sites`: upstream `{origins:string[]}` (web proxy expects `.origins`); local returns stored value or raw `[]` array (`misc.go:1336-1344`). Upstream web proxy will fail spreading undefined for `/share` and `/p`.
- `GET /webhooks/:id/deliveries`: upstream paged `{items,nextCursor}`; local raw list with no cursor/before param.
- `GET /team/:id` / teams: upstream `Team`/`TeamDetail` rich fields (`workspaceSlug`, `ref`, `role`, `via`, `source`, `projectCount`, `memberCount`, `ownerCount`, counts, `permissions`, `leads`); local returns plain `store.Team` rows in many handlers (though new store helpers add rich maps).
- `GET /workspaces`: upstream `WorkspaceSummary[]` with `role`, `previousSlug`, `image`, `canCreateTeam`, `locked`; local returns `store.Workspace` rows (no role/locked/previousSlug fields).
- `GET /workspaces/:id`: upstream `Workspace` with deletion/page counts/sharing teams/join-request responders; local returns `{workspace,teams,projects,canManage}`.
- `GET /auth-config`: local was just updated (`auth_handlers.go:100+`) to include upstream fields (`registration`, `magicLink`, `requireEmailVerification`, `emailEnabled`, `emailPassword`, `google`, `oidc`, `oidcLabel`, `hasUsers`) plus legacy local fields; still reports `passkeys:false` and no real OIDC flow.
- Error shape: both mostly `{error}`; upstream also returns stable `code` (e.g. `CSRF_ORIGIN_REJECTED`, `checklist_open`, auth codes). Local errors (`api.go` statusErr) only `{error}` — web branches on `code` for auth/conflict/checklist cases.
- Local extra auth API: `GET /me` returns `{authenticated,user,workspace,...}` while upstream better-auth session endpoint is `/api/auth/get-session` (see next section).

---

## 5. Background jobs, bot, agent runtime, MCP/SCIM/webhooks/Git/imports

### Background jobs / worker
Upstream:
- API background loops (`apps/api/src/background.ts`): `agent-runs` poll, `agent-invocations` dispatch to external URLs, `auto-archive` sweep, `share-expiry` sweep, `agent-traces` prune, `cycle-rollover` (1 min). Intervals from god-mode `job-settings`.
- Worker (`apps/worker/src`): webhook delivery with claim/lease/backoff/auto-disable/cleanup, notification delivery outbox (`notification_delivery`) across email/Telegram/webpush/Slack/Discord, import worker (`import-worker.ts`, adapters linear/plane/trello, records/logs/retry/attachments), agent worker schedules (`enqueueDueSchedules`, cron/status schedules), telemetry opt-out.
- Telegram bot (`apps/bot/src/bot.ts`): only `/start <code>` deep link link-account handling + help; bot token stored in DB and supervised hot-reload.
Local (`internal/worker/worker.go`):
- loops: webhooks every 3s, session cleanup hourly, stale runs 1m, schedules 20s (`column` schedules skipped!), telegram notifications 10s, agent runs via OpenAI chat completions only when `OPENAI_API_KEY` set.
- **Missing**: import worker/adapters, notification delivery outbox/multi-channel, auto-archive, share-expiry cleanup, cycle rollover, trace pruning, external agent invocation dispatch, webhook cleanup/auto-disable threshold/leases, god-mode job settings wiring, push delivery, Slack/Discord notifications, telemetry (flags parsed but no sender), scheduled status/column triggers.
- Local webhooks: HMAC signature uses `X-Itsaplan-Signature` `t=...,v1=...`; upstream signature/delivery headers/shape differ (verify `apps/worker/src/delivery.ts`); local no SSRF allowlist wiring though SSRF guard exists; local does not auto-disable after consecutive failures.
- Local agent runtime is single-shot chat completions; upstream has full agent runtime (tool use, run queue scopes/limits, streaming events/AG-UI, external runner queue claim/events/result/heartbeat, invocation signing URL, chat threads/messages/events/favorites/usage, skills/tools runtime, model pricing/analytics, trigger-on-mention/assign/field triggers, max concurrent workspace runs). Local has routes/stubs for runner queue/chat but no tool loop/streaming; `chatStream` and `chatEvents` are stubs.
- Local bot adds `/issues`, `/issue`, `/help` beyond upstream (additive), but token only from env, no DB hot-reload supervisor; notifications only when account linked/chat id.

### MCP / OAuth / SCIM
- MCP local is a 3-tool stub without auth or `tools/call` (P0). Upstream supports personal API keys + OAuth 2.1 (dynamic client registration/consent/refresh, `.well-known` metadata), streamable HTTP, catalog/execute/discover tools, route-derived ~259 tools, structured results, compact reads, attachments/images, extensions.
- Local `.well-known` endpoints return static documents with local auth endpoints (`authorization_endpoint: /login`, `token_endpoint: /auth/token` doesn't exist), no real OAuth provider/consent; upstream metadata points at better-auth OAuth plugin endpoints and MCP discovery works.
- SCIM local has routes but no bearer token verification and no SCIM schema/group mapping tables; see stubs.

### Git / imports / webhooks
- Git local: local `git_accounts` (1 per user, provider/user/token), project git settings, connections/repositories minimal; no provider client calls, no repo listing/reachable repos, no inbound signature verification/event processing, no PR/branch/commit sync, no issue key magic words, no comment/attachment bidirectional sync, no managed webhooks. `GET /account/git-accounts/{id}/repositories` returns `[]`.
- Imports local: jobs table only; preview/test-connection stubs; no adapters/worker/records/logs; import-export export is list of jobs not project snapshot.
- Webhooks local: CRUD + delivery table + basic worker retry; inbound Git webhooks stub; no signature check; no event payload parity/extension events.

---

## 6. Web UI assessment

Upstream `apps/web`: Next.js app ~138 `page.tsx` routes covering:
- Workspace/team/project shells (`[workspaceSlug]`, `[teamRef]`, `[projectKey]`) with boards/list/timeline/calendar, views, filters, bulk select/drag, saved views, project/team/workspace settings, issue detail, cycles/reports/progress/velocity, initiatives/global initiatives/reports, docs (project/team/workspace spaces, collaborative editor, revisions, comments, assets, sharing), notes boards, dashboards/widgets, agents/chat/queue/schedules/skills/tools/integrations, members/roles/invites/join requests, favorites, notifications/inbox, API keys, account pages (profile/security/passkeys/accounts/notifications/preferences/invitations/teams), god mode, public share pages, login/register/forgot/reset/invite, media/protected-media proxies, OAuth consent, Slack/Discord connect.
- Huge component/feature layer, i18n messages, tiptap editor, PDF/DOCX/PPTX/XLSX viewers, SSE chat, dnd, keyboard shortcuts.

Local `internal/web/assets`: vanilla JS SPA (~2.4k lines total, ~50KB JS):
- Routes in `core.js:168-192`: `/`, `/login`, `/setup`, `/invite/:token`, `/share/:kind/:token`, `/inbox`, `/my-issues`, `/search`, `/agents`, `/settings`, `/team/:id/settings`, `/workspace/:id/settings`, `/issue/:id`, `/p/:key/:tab` (list/board/timeline/calendar/doc/cycle/initiative/notes/issue/overview/docs/cycles/initiatives/notes/dashboards/agents/settings).
- Pages: home, inbox, my issues (assigned/created/favorites), search, agents page, account settings tabs (profile/appearance/notifications/api/workspace), team settings, workspace settings, project views (list/board/timeline/calendar/overview/cycles/initiatives/docs/notes/dashboards/agents/project settings), doc read/edit, note board, share renderer, issue sheet.
- Missing upstream pages/flows: proper `/login/[name]`/register/forgot-password/reset-password screens (local only setup/login + no password reset UI), docs spaces/home/search/archive/comments/revisions/assets, cycles reports/progress and team cycles, global initiatives, dashboards widgets/reorder/reports, projects settings sections (git/import-export/actions/templates/custom fields/issue types/states/labels/webhooks/MCP), team pages (members/roles/ai agents/skills/tools/integrations/analytics/project templates), workspace pages (managers/settings/SCIM/templates/Slack/Discord/model prices/queue), god mode UI, account security/passkeys/connected accounts/git accounts/notifications channels/push, runner queue UI, agent chat streaming/thread UI, command palette scope results, bulk actions/timeline/calendar interactions, board drag-drop maybe simplified, public share bundles/doc share, MCP OAuth consent, invite accept multi-step, Slack/Discord connect.

**Recommendation already mandated by user:** serve the unchanged upstream `apps/web` Next.js standalone web container against the Go API rather than the custom SPA. That requires implementing the web contract below (especially better-auth endpoints/cookies and upstream DTO shapes).

---

## 7. Upstream features added near HEAD (1.15.0 / 1.14.0) not in local

From `CHANGELOG.md`:
- 1.15.0: initiative progress report; cycle progress/velocity reports + dashboard widgets; MCP bulk issue tools / `move_subtasks` / compact issue reads; build-name/logo override; build can disable god sections/blocks; build can enable workspace SCIM per workspace / lock workspaces / cap API key limit; web work section placement/subpages + preview banners + mention person cards.
- 1.14.0: multi-member custom field; action extension blocks; agent Email/Microsoft 365/X tools; comment attachments (images/videos/files); agent run conversation continuation/resumed sessions; pinned doc ordering; extension activity authors/work pages/issue sections/live refresh/runs without issue; integration catalog lock/recommend groups; workspace lock/personal workspaces/SCIM toggles; issue creator capture + view filter; Accounts & team Git repos listing; checklist gate; Discord notifications/tools; issue source display; S3 external endpoint; bidirectional repository issue comment/file/author sync; view any-of filters; board filters persistence; faster ranked typo search; webhook event cards; logged time on board; bulk select/drag; agent chat stop/streaming typography.
- HEAD `b4c9897`: disconnect Git account/repository when host does not answer.
Local has some shallow endpoints (cycle/initiative report basic stats; actions condition/effect/extensions columns via 0010; `created_by_user_id` column; 0010 preference fields; project `require_closed_checklists` column) but lacks behavior/model depth: no checklist gate, no multi-member relation/most extension system, no full reports/analytics/widgets, no Git sync, no Discord/email tools, no comment attachments handling, no team cycles/global initiatives, no MCP parity, no workspace lock/API-key limit, no build overrides, no real search ranking.

---

## 8. Upstream web API contract (what `apps/web` actually calls)

This section inventories the client contract the unchanged Next.js web app expects. Client wrapper: `apps/web/src/lib/api/core/client.ts`.
- `API_URL` runtime from `utils/runtimeEnv.ts` (server env `API_URL`, `PRIVACY_URL`, `TERMS_URL`; injected to browser via `__ITSAPLAN_ENV__`). Requests go to `${API_URL}${path}`, `credentials: 'include'`, JSON `Content-Type`, `cache:'no-store'`; 204 returns undefined. Multipart uses `uploadFile(path, method, file)` with field `file`.
- Error body: `{error:string, code?:string}`; `ApiError` exposes status/message/code/body. 401 triggers POST `${API_URL}/api/auth/sign-out` then redirect `/login?expired=1`.

### 8.1 Auth flow (P0)

Upstream web:
- Better Auth client (`src/lib/auth-client.ts`) base URL `${API_URL}/api/auth`; plugins: passkey, apiKey, magicLink, oauthProvider, username, additional `role` user field; `useSession`/`getSession` use `/api/auth/get-session`.
- Web proxy (`src/proxy.ts`) gates every non-public route by presence of better-auth session cookie:
  - default cookie name `better-auth.session_token` (cookies: `session_token`, `session_data`, `account_data`, `dont_remember`);
  - HTTPS host-prefixed mode uses `__Host-better-auth.session_token` (and `__Secure-` variants cleared); proxy calls `getSessionCookie(request)` and `getSessionCookie(request,{cookiePrefix:'__Host-better-auth'})`.
  - Local currently sets only `itsaplan_session` (`internal/auth/auth.go`), so upstream web proxy will treat every login as unauthenticated and redirect to `/login`. **P0: emit/accept better-auth cookie names (`better-auth.session_token` / `__Secure-better-auth.*` / `__Host-better-auth.*` as configured) or provide a compatible cookie bridge; local auth middleware must also read it.**
- `GET /auth-config` public (no session) expected shape (`PublicAuthConfig`, `endpoints/settings.ts`): `{registration:'open'|'invite'|'closed', magicLink:boolean, requireEmailVerification:boolean, emailEnabled:boolean, emailPassword:boolean, google:boolean, oidc:boolean, oidcLabel:string, hasUsers:boolean}`. Local now returns these plus extra fields; `magicLink` should reflect actual configured capability, `oidc` must be backed by a real OIDC flow (currently not implemented).
- Better-auth endpoints used by forms/account pages:
  - `POST /api/auth/sign-in/email` `{email,password}` → session cookie; error codes incl. `EMAIL_NOT_VERIFIED`, `ACCOUNT_DEACTIVATED`.
  - `POST /api/auth/sign-in/username` `{username,password}`.
  - `POST /api/auth/sign-up/email` `{email,password,name,callbackURL}`; `autoSignIn` unless verification required; registration gate (`open|invite|closed`) + allowed email domains + auto-join/invite policies.
  - `POST /api/auth/sign-out`; `GET /api/auth/get-session` → `{session, user}` or null (web checks `session.user.id`, `session.user.role`, `email`, `name`, `image`, `username`, `displayUsername`, `active`, `lastSeenAt`).
  - `POST /api/auth/request-password-reset` `{email, redirectTo}` → email link to `/reset-password?email=...&token=...`; `POST /api/auth/reset-password` `{token,newPassword}` then client signs in with email/new password.
  - `POST /api/auth/send-verification-email` `{email, callbackURL}`; `GET /api/auth/verify-email?token=...&callbackURL=...`.
  - `POST /api/auth/sign-in/magic-link` `{email, callbackURL, errorCallbackURL}`; `GET /api/auth/magic-link/verify?token=...&callbackURL=...`; respects magicLink setting.
  - `POST /api/auth/sign-in/social` `{provider:'google'|'oidc', callbackURL, errorCallbackURL}` → redirects to provider; callbacks `GET /api/auth/callback/{provider}` / `/api/auth/oauth2/callback/{provider}`; account linking flow (`/oauth2/callback/{provider}`, `link-social`).
  - Passkeys (WebAuthn): `POST /api/auth/passkey/generate-register-options`, `verify-registration`, `POST /api/auth/passkey/list-user-passkeys`, `generate-authenticate-options`, `verify-authentication`, `delete-passkey`, `update-passkey`. Local routes exist but return unsupported/stub (`baPasskeyUnsupported`), and `auth-config` reports no passkey UI flag.
  - API keys: `POST /api/auth/api-key/create` `{name, expiresIn?}` (returns key shown once; upstream prefix `itp_`), `GET/POST /api/auth/api-key/list` (returns `{apiKeys:[{id,name,start,createdAt,expiresAt,enabled,...}]}` likely better-auth shape), `POST /api/auth/api-key/delete` `{keyId}`, `POST /api/auth/api-key/update`. Local `GET /me/api-keys` is a different path/shape; new aliases register `/auth/api-key/*` (reachable under `/api/auth/*` via `/api` prefix strip) but need shape verification.
  - Account/security: `POST /api/auth/update-user` `{name,image,username}`, `POST /api/auth/change-password` `{currentPassword,newPassword,revokeOtherSessions?}`, `GET /auth/list-accounts` & `account-info`, `POST /auth/link-social`, `POST /auth/unlink-account`.
  - MCP OAuth: `POST /api/auth/oauth2/consent` `{accept}`; `GET /api/auth/oauth2/public-client?client_id=...`; OAuth discovery `/.well-known/oauth-authorization-server*`, `/.well-known/openid-configuration*`, `/.well-known/oauth-protected-resource*`; dynamic client registration/token endpoints handled by better-auth plugin (web consent page calls these). Local `.well-known` routes are static stubs and OAuth consent endpoint isn't implemented.
  - CSRF/origin: upstream checks `Origin` against trusted origins for cookie mutations (`CSRF_ORIGIN_REJECTED`), CORS allows `GET,POST,PUT,PATCH,DELETE,OPTIONS` with credentials and `x-api-key`/`Authorization`.
  - Cookies: `SameSite=Lax`; `Secure` in production/HTTPS; `COOKIE_DOMAIN`/`__Host-` logic above; local `Set-Cookie` uses `itsaplan_session` and lacks `__Host`/`__Secure`/better-auth names.

Current local comparison (as of snapshot):
- Local `registerAuth` was being expanded with better-auth aliases (`POST /auth/sign-in/email`, `/sign-in/username`, `/sign-up/email`, `/sign-out`, `GET|POST /auth/get-session`, `/update-user`, `/change-password`, `/request-password-reset`, `/send-verification-email`, `/verify-email`, `/sign-in/magic-link`, `/magic-link/verify`, `/sign-in/social`, callbacks, `/list-accounts`, `/unlink-account`, `/account-info`, passkey endpoints, api-key endpoints). Because local root strips `/api`, these are reachable at `/api/auth/...` too.
- At snapshot, `auth_handlers.go` references `s.ba*` functions but definitions were not found in the tree (`rg` only matched registrations) — likely concurrent work in flight; verify compilation and implementation. Even when present, local `auth.go` still reads/writes only `itsaplan_session` (P0 cookie mismatch), and passkey handlers are explicit unsupported stubs; OIDC social flow is likely minimal.
- Local has no `account`/`passkey`/OAuth tables in DB (see §2), so provider linking, passkeys, magic link persistence, and sessions' better-auth metadata cannot fully work without new tables or JSON substitutes.
- `POST /auth/sign-in/email` local login works with `{email,password}` and returns `{user}` (better-auth client only checks `error` and relies on cookie; cookie incompatibility is the blocker). `sign-up/email` local register auto-creates session and joins first team; needs check invite-only/verification/email-policy semantics.

### 8.2 Media / protected media server fetches
- Web `/media/[...path]` route proxies only: `GET /avatars/:id/raw`, `/attachments/:publicId/raw`, `/chat-attachments/:publicId/raw`, `/initiative-attachments/:publicId/raw`, `/share/document/:token/assets/:publicId/raw` (public IDs validated as UUID). Local has these exact paths (project-less raw routes) — good; ensure public IDs match UUID regex and response headers (`Content-Type`, `Content-Disposition`, `Cache-Control`, `ETag`, `X-Content-Type-Options`, `CSP`).
- Web `/protected-media/documents/:documentId/assets/:publicId/raw` (and `/protected-media/projects/:projectKey/documents/...` alias) forwards cookies to API `GET /documents/:documentId/assets/:publicId/raw` — **missing locally** (local only has project-scoped `/projects/{projectRef}/documents/{id}/assets/{publicId}/raw`). Also `/protected-media/workspaces/:workspaceId/files/:publicId/raw` (edition extra) not local.
- Web `/share/view/[token]/calendar.ics` proxies API `GET /share/view/:token/calendar.ics` — local has route.
- Web `utils/embedSites.ts` fetches `${origin}/embed-sites` and expects `{origins:string[]}`; local returns array/raw setting (shape mismatch, P1).
- Web `utils/protectedMedia.ts` requires API to honor the session cookie name; if better-auth cookie bridging is done, protected-media forwarding works only if API reads that cookie too.

### 8.3 Full endpoint inventory by client module (`apps/web/src/lib/api/endpoints/*.ts`)

All paths are called on `API_URL` with credentials; `{param}` denotes template interpolation. Local route check is against `internal/api/*.go` registrations (including `/api` strip prefix). `~` notes local equivalent exists under a different prefix/alias/stub.

| Module | Method + path (web client) | Local status / note |
|---|---|---|
| actions | GET `/projects/{}/actions`; GET `/projects/{}/actions/quick`; POST `/projects/{}/actions`; PATCH `/actions/{}`; DELETE `/actions/{}`; PUT `/projects/{}/actions/reorder` | Local paths present (aliases `/actions/:id`); rich condition/effect/extensions partially added via 0010/store helper; verify response shape (`orderedIds` vs `ids`, action shape). |
| activity | GET `/issues/{}/feed…`; GET `/issues/{}/feed/grouped…`; GET `/issues/{}/feed/counts`; GET `/issues/{}/timeline`; GET `/issues/{}/timeline/items?from&to`; POST `/issues/{}/comments`; PATCH/DELETE `/comments/{}`; POST `/comments/{}/reactions`; DELETE `/comments/{}/reactions/{}` | Routes present; payload shapes differ (feed paging cursor/comments; timeline segments; reaction payloads); verify. |
| agentAnalytics | GET `/teams/{}/agent-analytics?…`; GET `/workspaces/{}/agent-analytics?days=` | Routes present; likely shallow stats (local agent analytics minimal). |
| agentChat | POST `/projects/{}/ai-agents/{}/run/stream` (SSE), GET `/ai-agents/{}/run/stream` (home scope), POST `/projects/{}/ai-agents/{}/chat`, GET `/projects/{}/ai-agents/{}/chat/{}/stream`, POST `/projects/{}/ai-agents/{}/chat/{}/cancel`, POST `/ai-agents/{}/chat`, GET `/ai-agents/{}/chat/{}/stream`, POST `/ai-agents/{}/chat/{}/cancel`, POST `/projects/{}/chat-attachments`, GET `/projects/{}/ai-agents/threads?page&q`, GET `/ai-agents/threads?favorites=true`, PUT/DELETE `/…/threads/{}/favorite`, GET `/…/threads/{}/messages?page`, PATCH/DELETE `/…/threads/{}` plus `/ai-agents/...` | Local has project/global route aliases (agents.go) but `chatStream`/`chatEvents`/`cancelChat` stubs, no SSE/AG-UI, no real message/event persistence; `chat-attachments` returns wrong shape (GET handler maps to getChatAttachment) and upload expects JSON/base64 vs upstream multipart? (check); **P0 for agent chat parity**. |
| agentSchedules | GET `/agent-schedules/types/options`; GET `/projects/{}/agent-schedules?…`; GET `/projects/{}/agent-schedules/agents/options`; GET `/workspaces/{}/agent-schedules[?ids=]`; GET `/workspaces/{}/agent-schedules/agents/options`; GET `/workspaces/{}/agent-schedules/projects/options`; POST/PATCH/DELETE `/projects/{}/agent-schedules[/{}]`; POST `/projects/{}/agent-schedules/{}/run`; GET `/projects/{}/agent-schedules/{}/runs`; POST `/projects/{}/agent-schedules/{}/runs[/{runId}]/cancel` | Project CRUD/runs present; workspace/type/agent-options routes missing; schedule status/column types incomplete; worker ignores `column` schedules. |
| agentSkills | GET `/teams/{}/agent-skills[?…]`; GET `/teams/{}/agent-skills/options`; GET `/teams/{}/agent-skills/{}`; GET `/…/markdown`; GET `/…/references/content?path=`; POST `/teams/{}/agent-skills`; POST `/…/github/discover`; PATCH/DELETE `/teams/{}/agent-skills/{}`; POST `/…/references` (multipart); PATCH `/…/references/content`; DELETE `/…/references?path=`; GET/PUT `/teams/{}/ai-agents/{}/skills` | Most routes exist; `github/discover` returns empty skills stub; skill markdown/reference handling likely simplified; check payloads. |
| agentTools | GET `/teams/{}/agent-tools[?…]`; GET `/teams/{}/agent-tools/options`; POST `/teams/{}/agent-tools`; DELETE `/teams/{}/agent-tools/{}`; GET/PUT `/teams/{}/ai-agents/{}/tool-configs` | Routes present; tool catalog/config likely stubbed/simplified. |
| agents | GET `/teams/{}/ai-agents[?projectId=]`; GET `/workspaces/{}/ai-agents[?…]`; GET `/workspaces/{}/ai-agents/providers/options`; GET `/ai-agents`; GET `/ai-agents/access`; GET `/projects/{}/ai-agents/options`; GET `/teams/{}/ai-agents/tools`; POST `/teams/{}/ai-agents`; PATCH/DELETE `/teams/{}/ai-agents/{}`; POST/DELETE `/teams/{}/ai-agents/{}/avatar`; POST `/…/regenerate-key`; GET/POST `/…/invocation-secret`; POST `/…/invocation-test`; GET `/teams/{}/ai-agents/{}/runs?limit=25`; GET `/agent-runs/{}/trace` | Project/team routes exist; workspace list/providers missing; avatars missing; invocation routes exist (check signing/runner response); response shapes likely diverge (`apiKey`, `projects`, `fieldTriggers`, `canReadSteps`). |
| analytics | GET `/projects/{}/analytics/{breakdown,pulse,throughput,burnup,activity,agent-runs,agent-run-stats,webhook-stats,agent-workload}?…` | Local generic `/analytics/{section}` serves subset; `agent-run-stats`/`webhook-stats` hardcoded zeros; pulse params/breakdown shape differ; **P1/P2**. |
| attachments | GET `/issues/{}/attachments`; POST `/issues/{}/attachments`; PUT `/attachments/{}` (replace multipart); DELETE `/attachments/{}`; GET/POST `/initiatives/{}/attachments`; DELETE `/initiative-attachments/{}`; raw media paths above | Issue list/upload/delete present; **replace attachment PUT `/attachments/{publicId}` is missing locally** (local only rename PUT); initiative attachment routes present; local Attachment DTO fields/url differ (`id` UUID vs int, `publicId`, `url` expected). |
| avatars | POST/DELETE `/me/avatar` | Present; local returns `{ok...}` likely needs `{image}` shape and image URL. |
| boards | GET/POST `/boards`; PATCH/DELETE `/boards/{}`; GET `/boards/{}/favorite` (actually PUT/DELETE based on favorite); | Present; local board shape lacks `teamIds`, `projectIds` semantics (`board_project` exists, `board_team` missing) and favorite shape may differ. |
| checklists | POST `/issues/{}/checklists`; PATCH/DELETE `/checklists/{}`; PUT `/issues/{}/checklists/reorder`; POST `/checklists/{}/items`; PATCH/DELETE `/checklists/items/{}`; PUT `/checklists/{}/items/reorder` | Present; response shapes/ordering may differ; no checklist gate enforcement. |
| columns | POST `/projects/{}/columns`; PATCH `/projects/{}/columns/{}`; PUT `/projects/{}/columns/reorder`; GET `/projects/{}/columns/{}/issue-count`; DELETE `/projects/{}/columns/{}` | Present (local also POST reorder alias); check WIP counts/unique position constraints. |
| connectedApps | GET `/account/connected-apps`; DELETE `/account/connected-apps/{}` | Local stub returns `[]`/ok; no OAuth tables. |
| customFields | POST `/projects/{}/custom-fields`; PATCH/DELETE `/projects/{}/custom-fields/{}` (GET comes with scaffold) | Routes present; multi_member/options/member scope semantic parity incomplete; payload shapes differ. |
| cycles | GET `/projects/{}/cycles` (incl `?status=planned`); GET `/projects/{}/cycles/options`; GET `/projects/{}/cycles/completed`; GET `/cycles/{}`; GET `/workspaces/{}/cycles[?…]`; GET `/workspaces/{}/cycles/completed`; GET `/projects/{}/cycles/groups?…`; GET `/workspaces/{}/cycles/groups?…`; GET `/workspaces/{}/cycles/permissions`; POST `/teams/{}/cycles`; GET/PUT `/teams/{}/cycle-mode`; POST `/projects/{}/cycles`; PATCH/DELETE `/cycles/{}`; POST `/cycles/{}/transfer|finish|start-next`; GET `/cycles/{}/report`; GET `/cycles/{}/capacity`; GET `/projects/{}/cycles/velocity`; GET `/teams/{}/cycles/velocity`; GET `/workspaces/{}/cycles/velocity?…` | Project CRUD/options/completed/velocity/report/finish/transfer present; **team/workspace cycle routes and capacity/groups/cycle-mode missing**; report shape (ScopeReport) likely incomplete; local cycles project-only schema. |
| dashboards | GET/POST `/projects/{}/dashboards`; PATCH/DELETE `/dashboards/{}`; PUT `/projects/{}/dashboards/reorder` | Present; widget layout shape may differ; widgets data endpoints limited. |
| discord | GET `/discord/account`; POST `/discord/account/link`; DELETE `/discord/account`; POST `/discord/account/complete` | Local stubs: always disconnected/no-op. |
| documents | GET/POST `${spacePath}` where spaces: `/projects/{}/documents`, `/teams/{}/documents`, `/workspaces/{}/documents`; GET `/projects/{}/documents/linkable?q=`; GET/PATCH/DELETE `/documents/{}[?version=]`; GET/POST/DELETE `/documents/{}/issues[/{issueId}]`; GET `/projects/{}/documents/for-issue/{}`; GET `/documents/for-initiative/{}`; GET `/projects/{}/documents/for-initiative/{}`; POST/DELETE `/documents/{}/initiatives[/{id}]`; POST `/documents/{}/access|ownership|lock|unlock|archive|move|location|restore|duplicate`; GET `/documents/{}/access-candidates`; PATCH `/documents/{}/preferences|pin`; GET `/documents/{}/revisions[/{}]`; POST `/documents/{}/revisions/{}/restore`; GET/POST/DELETE `/documents/{}/assets[/{}]`; POST `/documents/{}/session`; GET/POST `/documents/{}/steps?epoch&version`; GET/POST/PATCH `/documents/{}/comments[/{}]`; GET `/projects/{}/documents/for-you`; GET `/workspaces/{}/documents/home`; GET `/workspaces/{}/documents/search`; GET/PATCH `/projects|teams|workspaces/{}/documents/settings` | **Global `/documents/*` routes missing locally** (only project-scoped); team/workspace docs spaces/home/search/settings missing; `/projects/{}/documents/linkable` missing; `withDocumentAssetUrl` expects `url=/documents/{id}/assets/{uuid}/raw` and local project-scoped asset URL differs; step/session/revision/comment/collab payloads simplified (local step log not full CRDT/revision engine); document share payload shapes differ. **P0 for Docs screens; P1/P0 for core project doc lists.** |
| favorites | GET/DELETE `/workspaces/{}/favorites`; PUT `/workspaces/{}/favorites/layout`; POST `/workspaces/{}/favorites/folders`; PATCH/DELETE `/favorites/folders/{}` | **All missing locally** (no favorite/folder tables). |
| git | GET/PATCH `/projects/{}/settings/git`; POST `/…/secret`; GET `/projects/{}/settings/git/connections`; GET/POST `/teams/{}/settings/git/connections`; DELETE `/teams/{}/settings/git/connections/{}`; GET `/teams/{}/settings/git/connections/{}/synced-repositories`; GET `/teams/{}/settings/git/connections/{}/repositories`; GET `/projects/{}/settings/git/connections/{}/repositories`; POST/DELETE `/projects/{}/settings/git/connections/{}/repositories[/{}]`; PATCH `/projects/{}/settings/git/repositories/{}`; GET `/projects/{}/settings/git/repositories/{}/mapping`; POST `/projects/{}/settings/git/repositories/{}/issues/import`; GET `/issues/{}/development/repositories`; GET `/issues/{}/development/repositories/{}/pull-requests|branches`; POST `/issues/{}/development`; DELETE `/issues/{}/development/{}`; POST `/issues/{}/development/pull-requests` | Routes mostly registered (some team git via workspace_extra/project_extra); handlers are local-table/settings stubs, no provider API, no repo listing/PR/branch fetch/signature/sync; `PATCH repository` vs mapping route mismatch; `GET /issues/{}/development/repositories` local route exists; many response shapes missing. |
| gitAccounts | GET `/account/git-accounts`; POST `/account/git-accounts/check`; POST `/account/git-accounts`; GET `/account/git-accounts/{}/synced-repositories`; GET `/account/git-accounts/{}/repositories?page&search`; DELETE `/account/git-accounts/{}` | Local has GET/POST/DELETE and repos/synced aliases, but `check` no-op, repos return `[]`, input shape is `{provider,baseUrl,token}` vs local expects `{provider,username,token,code}` (mismatch), local single account per user. |
| god | GET/PUT `/god/auth-settings`; GET `/god/join-targets`; GET/PUT `/god/email-settings`; POST `/god/email-settings/test`; GET/PUT `/god/email-templates`; POST `/god/email-templates/preview|test`; GET/PUT `/god/slack-settings|discord-settings|telegram-settings|hotkey-settings|project-defaults|agent-settings|sharing-settings|api-docs-settings|api-key-settings|embed-sites|storage-settings|job-settings|google-settings|oidc-settings`; GET `/god/users[?page…]`; GET `/god/users/{}`; POST `/god/users/{}/deactivate|reactivate|verify-email`; DELETE `/god/users/{}`; GET `/god/projects[?…]`; GET `/god/projects/{}`; GET `/god/teams[?…]`; GET `/god/teams/{}`; GET `/god/teams/{}/projects|members[?…]`; GET/POST/PATCH/DELETE `/god/roles[/{}]` | Local dynamic GET/PUT for most `*-settings` (except `GET /god/join-targets` missing); all settings are opaque JSON in `app_setting`, not wired to auth/mail/storage/jobs. God user list/detail shapes differ (pagination/providers/activeLock/projectCount shapes; `godUsers` returns `[]store.User` with no paging); delete user returns 400; `godUpdates` static; `god/email-settings/test` simplistic; roles not full matrix/system roles. |
| importExport | POST `/projects/{}/import-jobs/test-connection`; POST `/projects/{}/import-jobs/{plane-preview,linear-preview,linear-test-connection,trello-preview,trello-test-connection}`; POST/GET `/projects/{}/import-jobs`; GET `/import-jobs/{}/log`; POST `/import-jobs/{}/pause|resume|cancel`; GET `/projects/{}/import-jobs/export` | Local has generic `/import-jobs/{kind}/preview|test-connection` + rewrite for `-preview/-test-connection` names, but all previews stubs; `/import-jobs/{id}/log` missing; local `/import-jobs/{id}/{action}` handles pause/resume/cancel but job actions are no-ops/no worker; export is jobs list not project snapshot; no adapters. |
| imports | GET `/imports/{}`; POST `/imports/{}/confirm|cancel` | Local routes exist (`/imports/{importId}`, confirm→resume, cancel); likely returns job row only; no file-upload import parse pipeline? Check `createImport` route (missing GET? local has `/imports/{id}` only, web create import endpoint not in endpoint file? search features imports). |
| initiatives | GET `${scopePath}` (project or `/workspaces/{}/initiatives`) + `/groups?…`; GET `/workspaces/{}/initiatives/permissions`; GET `/workspaces/{}/initiatives/awaiting?dueTo=`; GET `/workspaces/{}/initiatives/owners/options`; GET `/projects/{}/initiatives/options?…`; GET `/workspaces/{}/initiatives/linkable?…`; GET `/workspaces/{}/initiatives/labels/options?…`; GET `/initiatives/search?…`; GET `/initiatives/{}`; GET `/initiatives/{}/report`; PUT/DELETE `/initiatives/{}/favorite`; POST project/workspace initiatives; PATCH/DELETE `/initiatives/{}`; GET `/initiatives/{}/feed?…` | Project list/create/resolve present; **workspace/global initiative list, groups, permissions, awaiting, owners/options, linkable, labels/options missing**; local initiative model project-bound (no workspace/team/health/progress/favorite shape); report basic; feed basic. |
| integrations | GET `/teams/{}/integrations/catalog`; GET `/teams/{}/integrations/models/{}`; GET `/teams/{}/integrations[?…]`; GET `/teams/{}/integrations/options`; POST `/teams/{}/integrations`; POST `/teams/{}/integrations/check`; POST `/teams/{}/integrations/{}/check`; PATCH/DELETE `/teams/{}/integrations/{}` | Routes present in local agents.go; catalog/models/provider checks likely stubbed/simplified vs full provider catalog. |
| invites | GET/POST `/projects/{}/invites`; POST `/projects/{}/invites/{}/email|renew`; DELETE `/projects/{}/invites/{}`; GET `/teams/{}/invites`; GET `/teams/{}/invites/candidates?…`; POST `/teams/{}/invites`; POST `/teams/{}/invites/{}/email|renew`; DELETE `/teams/{}/invites/{}`; GET `/invites/{}`; POST `/invites/{}/accept|reject` | Routes mostly present; local team invites use `team_invite` + `/my/invites` + `/auth/invite/{token}` while upstream web uses `/invites/{token}` public GET/accept; local has `/invites/{token}` GET/POST/accept/reject aliases in misc (`GET /invites/{token}`, `POST /invites/{token}/accept|reject`), but create project invite uses token/email fields/shape may differ; invite expiry/email policy/join targets missing. |
| issueTemplates | POST `/projects/{}/issue-templates`; PATCH/DELETE `/projects/{}/issue-templates/{}` | Routes present; 0010 adds rich columns; response shapes/payload likely partially aligned via backend A helper; verify list (web gets templates from project scaffold). |
| issueTypes | POST `/projects/{}/issue-types`; PATCH/DELETE `/projects/{}/issue-types/{}` | Present. |
| issues | POST `/projects/{}/issues`; GET `/issues/{}`; GET `/projects/{}/issues/{}`; GET `/issues/{}/cycles`; POST `/issues/{}/actions/{}`; PATCH `/issues/{}`; POST `/issues/{}/move`; DELETE `/issues/{}{subtaskQuery}`; PATCH `/projects/{}/issues/bulk`; POST `/projects/{}/issues/bulk/{complete,labels,archive,delete}`; POST `/issues/{}/archive|restore`; GET `/projects/{}/issues/search?…`; GET `/projects/{}/issues?ids=…`; GET `/projects/{}/issues/subtree?ids=…`; GET `/issues/search?…`; GET `/issues?…`; GET `/me/home/counts?…`; POST/DELETE `/issues/{}/links[/{}]`; PUT/DELETE `/issues/{}/favorite`; POST/DELETE `/issues/{}/watch`; PUT/DELETE `/issues/{}/watchers/{}`; PUT `/issues/{}/fields/{}`; GET `/issues/{}/agent-runs[?…]`; GET `/issues/{}/agent-runs/{}/trace` | Most routes registered; **home counts is GET in upstream web (`GET /me/home/counts`) and POST? parser shows GET? check source line 526: likely GET; local GET /me/home/counts exists**; payloads differ substantially (`identifier` vs `key`, nested initiative/cycle, `fields` flat, `fieldValues`, `loggedMinutes`, `statusSince`, `source`); local bulk response shape (`{updated}` vs upstream `BulkUpdatedResponse`), move/subtasks modes, checklist gate, watchers return list vs exact shape; `GET /issues/{}/favorite` local only PUT/DELETE; search hit shape differs. |
| joinRequests | GET `/join-requests/workspaces[?…]`; POST `/join-requests`; GET `/join-requests/{}`; POST `/join-requests/{}/accept|decline|reopen` | **All missing locally** (no routes/tables). |
| labels | POST/PATCH/DELETE `/projects/{}/labels[/{}]`; POST/PATCH/DELETE `/projects/{}/label-groups[/{}]` | Present; list comes via scaffold; shapes likely okay. |
| link-previews | GET `/link-previews?url=` | Local returns `[]` stub; expects metadata object. |
| members | GET `/projects/{}/members{page,kind,search}`; GET `/projects/{}/members/candidates`; POST `/projects/{}/members`; DELETE/PATCH `/projects/{}/members/{}`; PATCH `/projects/{}/members/{}/description` | Routes present; upstream expects `MemberPage {items,total,page,pageSize,ownerCount}` and `MemberRow` fields (`roleId,roleName,description,isAgent,source,timezone`); local returns list/object mismatch; `listMemberCandidates` local expects GET? local registers GET `/projects/{}/member-candidates` and `/members/candidates` yes; check payload. |
| mentions | GET `/projects/{}/mention-candidates?place=`; GET `/documents/{}/mention-candidates?place=` | Project route present; **global `/documents/{documentId}/mention-candidates` missing**; local returns member list without `kind`. |
| modelPrices | GET `/workspaces/{}/model-prices/used`; PUT `/workspaces/{}/model-prices`; DELETE `/workspaces/{}/model-prices/{}` | Routes present in agents.go; local model_price global schema, not workspace/provider rates; catalog/used semantics simplified. |
| noteBoards | GET `/projects/{}/note-boards`; GET `/projects/{}/note-boards/{}`; GET `/projects/{}/note-boards/access-candidates`; POST/PATCH/DELETE `/projects/{}/note-boards[/{}]`; GET `/projects/note-boards/creators/options?ids=`; GET `/projects/note-boards/projects/options?ids=` | Routes present; `creators/options` returns `[]` stub; private board members/note_board_member missing; response shapes/permissions differ. |
| notificationPreferences | GET/PATCH `/account/notification-preferences` | Present; local stores a generic JSON blob / per-project prefs, not upstream user_notification_preference/defaults/event types/channels shape. |
| notificationSettings | GET/PUT `/teams/{}/notification-settings` | Present; local team notification settings table absent, shape likely simplified. |
| notifications | GET `/notifications{?cursor,limit,filters,scope}`; GET `/notifications/unread?scope`; POST `/notifications/{}/read` `{read}`; POST `/notifications/{}/snooze` `{until}`; POST `/notifications/read-all` `{scope,...filters}`; DELETE `/notifications/{id}`; DELETE `/notifications?scope&...` | Routes present but response/query/body shapes mismatch (`items/nextCursor`, filters/scopes, `{count}` vs `{unread}`, `{read}` body shape; local snooze uses `until/minutes`; delete all ignores query filters). |
| project-templates | GET `/teams/{}/project-templates[/{}]`; GET/POST `/workspaces/{}/project-templates`; POST `/workspaces/{}/project-templates/preview`; GET `/workspaces/{}/project-templates/{}/export`; POST `/workspaces/{}/project-templates/import[/preview]`; PATCH/DELETE `/workspaces/{}/project-templates/{}`; GET/POST/PUT/DELETE `/workspaces/{}/template-publisher[/code|/author]`; POST/DELETE `/workspaces/{}/project-templates/{}/publication` | Local has many routes (workspace_extra/parity); `GET /workspaces/{}/template-publisher` etc present; project_template_team/template_publisher tables missing; publish/export/import likely simplified; web expects snapshot shapes; check missing `/workspaces/{}/project-templates/{}/publication`? local registers POST/DELETE publication yes; `DELETE template-publisher` yes. |
| projects | GET `/projects`; PATCH `/projects/{}/preferences`; PATCH `/projects/{}`; GET `/projects/{}`; GET `/projects/{}/issues/board`; GET `/projects/work-items?ids=|refs=` | Routes present; **payload mismatch**: `GET /projects` must be `Project[]` not `{projects,...}`; `GET /projects/{}` must be `ProjectScaffold`; `GET /projects/work-items` must return `ProjectDetail[]` with setup+issues+plannedCycles, local `projectWorkItems` likely returns project list/options only (verify). |
| push | GET `/push/config`; GET/POST/DELETE `/push/subscriptions` | Routes present; local stores in user_preference JSON, response shapes differ (`PushDevice {id,endpoint,createdAt}` vs local returns stored JSON; delete expects `{endpoint}` body, local clears all regardless body); no web-push delivery. |
| roles | GET `/permission-catalog`; GET `/teams/{}/roles{page,search}`; GET `/teams/{}/roles/options`; POST `/teams/{}/roles`; PATCH/DELETE `/teams/{}/roles/{}{?targetRoleId=}`; GET `/teams/{}/roles/{}/usage` | Routes present; `/permission-catalog` local returns 6 flat `{key,label}` entries instead of `{resources:[...],actions:[...]}` full matrix (P1 blocks role editor); role usage/shape likely simplified; delete target role reassignment not implemented. |
| runnerQueue | GET `{api}/agent-runs/queue?...` where api `/projects/{ref}|/teams/{id}|/workspaces/{id}`; GET `/…/agent-runs/in-flight`; GET `/agent-runs/{}/internal-trace[?attempt=]`; POST `/agent-runs/{}/cancel`; GET `/…/agent-runs/initiators/options`; GET `/…/agent-runs/projects/options` | Local has `/projects/{}/agent-runs/queue|in-flight|initiators/options` and `/teams/...`/`/workspaces/...` queue aliases; `workspaces/.../initiators/options`/`projects/options` missing maybe; local queue response not `RunnerQueuePage` rich fields and `runInitiators` returns `[]`; cancel stub. |
| settings | PATCH `/projects/{}/settings`; GET/PATCH `/projects/{}/settings/auto-archive`; GET/PATCH `/projects/{}/settings/subtasks`; PATCH `/projects/{}/settings/estimates`; PATCH `/projects/{}/settings/checklists`; GET `/settings/storage`; GET `/settings/hotkeys`; GET `/settings/invite-search`; GET `/settings/api-docs`; GET `/auth-config` | Routes present via `/settings/{section}` param; **response shapes wrong** for storage/hotkeys/invite-search/api-docs (see §4); auto-archive/subtask automation not enforced; settings patch doesn't match upstream `features` shape. |
| share | POST/DELETE `/issues/{}/share`; POST/DELETE `/views/{}/share`; POST/DELETE `/documents/{}/share`; GET `/issues/{}/share/documents`; GET `/projects/{}/shares`; DELETE `/projects/{}/shares`; GET `/share/issue/{token}`; GET `/share/view/{token}`; GET `/share/view/{token}/issues/{id}`; GET `/share/document/{token}[?documentId]`; GET `/share/document/{token}/issues/{id}` (web share endpoints also `GET /share/document/{token}/documents/{id}`) | Routes present; **payload shapes mismatch**: web expects full `SharedIssueBundle {project,issue,feed}`, `SharedViewBundle {project,view,issues}`, `SharedDocumentBundle {space,document,pages,issues}`, `SharedDocumentIssue`; local returns `{issue,labels,comments}`, `{...}`, etc. Share options/expiry/includeChildren/includeIssues not supported fully; token format local random token vs upstream UUID (web media validator expects UUID token for document share asset URL; local token may fail UUID regex). |
| slack | GET `/slack/accounts`; POST `/slack/accounts/{}/link`; DELETE `/slack/accounts/{}`; POST `/slack/accounts/complete` | Local stubs (see misc.go). |
| slugs | GET `/slugs/{slug}` | **Missing locally**. |
| sync | GET `/sync/rev?scopes=...` (max 20) → `{revs:{scope:rev}}` | Local route present but wrong shape/ignores scopes/always changes timestamp; web live refresh can't work. |
| teams | GET `/teams`; GET `/teams/{}`; GET `/teams/{}/members{page…}`; GET `/teams/{}/projects{page…}`; GET `/teams/{}/projects/options`; GET `/teams/{}/projects/{}`; GET `/teams/{}/members/{}/…`? (PATCH/DELETE member, leave, avatar, mcp, project-defaults, POST/PATCH/DELETE project, archive/restore/copy) | Routes present mostly; `GET /teams/{}/{members,projects}` paging/shape mismatch; team detail/permissions/leads shape missing; project options route present; team avatar missing; team MCP patch likely minimal; team project routes exist via project_extra? verify local `/teams/{}/projects/{}/copy` present; `GET /teams/{}/projects/{}/members` maybe upstream web uses `GET /teams/:teamId/projects/:projectId/members`? local has it; shapes diverge. |
| telegram | GET `/telegram/account`; POST `/telegram/account/link`; DELETE `/telegram/account` | Local route present; `platformComplete` returns local `{provider,code,expiresAt,instructions}` instead of upstream link flow shape (`{url}`/link code? inspect `telegram.ts`); linked account table exists. |
| updates | GET `/settings/version`; GET `/settings/whats-new`; POST `/settings/whats-new/seen`; GET `/god/updates`; GET `/god/updates/releases`; POST `/god/updates/check` | Routes present; shapes wrong/stubbed (see §4). |
| userPreferences | GET/PATCH `/account/preferences` | Present; local returns flat preference map vs upstream full preference DTO (timeFormat, theme, palette, customTheme, hotkeys, startPage, issueOpenMode, agentRunsView, etc; 0010 added columns but handler needs shape mapping). |
| views | GET/POST `/projects/{}/views`; PATCH/DELETE `/views/{}`; POST `/views/{}/publish`; PUT/DELETE `/views/{}/favorite`; PUT/DELETE `/views/{}/hidden`; PUT/DELETE `/projects/{}/views/tab-row`; PUT `/projects/{}/views/reorder` | Routes present (tab-row/reorder/parity aliases); view shape/filters semantics differ; `GET /views/{}/favorite` etc method parser conditional; check publish response (`{token,expiresAt}` vs local `{token,url}`). |
| webhooks | GET `/projects/{}/webhooks/event-types`; GET/POST `/projects/{}/webhooks`; PATCH/DELETE `/webhooks/{}`; GET `/webhooks/{}/secret`; POST `/webhooks/{}/secret`; GET `/webhooks/{}/deliveries?limit&before` | Routes present except **GET `/webhooks/{}/secret` missing**; `event-types` shape wrong (array of strings vs array of `{event,group,example}`); create returns `{webhook,secret}` vs expected `WebhookWithSecret` fields flattened; read secret missing; deliveries shape wrong/paging; payload shapes. |
| worklogs | GET/POST `/issues/{}/worklogs`; PATCH/DELETE `/worklogs/{}` | Routes present; verify payload (`minutes`, `note`, `startedAt`), worklog timer/board; local worker not adding loggedMinutes to issue payload. |
| workspaces | GET/POST? `/workspaces`; GET/PATCH/DELETE `/workspaces/{}`; POST/DELETE `/workspaces/{}/avatar`; GET `/workspaces/{}/managers`; GET `/workspaces/{}/managers/candidates?search`; POST `/workspaces/{}/managers`; DELETE `/workspaces/{}/managers/{}`; GET/PATCH `/workspaces/{}/scim`; POST `/workspaces/{}/scim/token`; GET `/workspaces/{}/scim/groups`; PUT `/workspaces/{}/scim/groups/{}/mappings`; GET `/workspaces/{}/scim/projects`; GET/PATCH `/workspaces/{}/slack-settings`; GET/PATCH `/workspaces/{}/discord-settings` | Routes present for most (workspace_extra + parity); workspace list/detail shapes wrong; avatars missing; SCIM settings/groups/projects shape stubs (godScim reuse); Slack/Discord settings stored JSON not wired; workspace lock/max concurrent cap/join request responders not enforced. |
| (direct fetch / services) | `POST /api/auth/sign-out`, better-auth endpoints above, `GET /auth-config`, `GET /embed-sites`, `GET /documents/{id}/assets/{publicId}/raw` via protected-media, `GET /accounts/...`? | See auth/media sections; `/embed-sites` shape mismatch; protected-media document asset route missing. |

Additional feature-level direct calls:
- `features/mcp/components/McpConsentForm.tsx`: `POST /api/auth/oauth2/consent` `{accept:boolean}` via authClient; `oauthClients.service.ts`: `GET /api/auth/oauth2/public-client?client_id=`.
- `features/teams/components/ai-agents/AgentInvocationHelpSheet.tsx`: runner/external agent protocol calls API with `x-api-key` at `/agent-runs/claim`, `/agent-runs/{id}/heartbeat`, `/agent-runs/{id}/events`, `/agent-runs/{id}/result`, `/agent-chats/*`, etc. (local has these route paths but handler behavior/stream/payloads must match upstream runner contract; see `packages/runner` docs).
- `features/issue/hooks/useCommentUploads.ts` / `useNewIssueAttachments.ts` use attachment upload endpoints and comments with embedded markdown references; local issue/comment payload conversion must support `url` fields and comment attachments.

### 8.4 P0 endpoints needed for upstream web login/signup + core project/issue screens
1. **Auth cookie compatibility** (`better-auth.session_token` / `__Host-better-auth.*` / `__Secure-better-auth.*`) + `GET /api/auth/get-session` response shape (`{session,user}`; web expects user `id,name,email,image,role,username,displayUsername,active`, session id/expiresAt) + `POST /api/auth/sign-in/email`, `/sign-in/username`, `/sign-up/email`, `/sign-out` + proper error status/code. (Local has routes being added, cookie layer still `itsaplan_session`; current ba* definitions need verification.)
2. **Public `/auth-config`** exact `PublicAuthConfig` shape and real registration policy (`open/invite/closed`) + `hasUsers`; `magicLink/emailPassword/google/oidc` flags truthful.
3. **`GET /projects`** array of `Project` with `ref`/`teamRef`/`workspaceSlug`/`role`/`via`/features; **`GET /projects/:ref`** `ProjectScaffold` shape; **`GET /projects/work-items`** `ProjectDetail[]` (setup + board issues + plannedCycles) — local handlers still old shapes.
4. **`GET /projects/:ref/issues/board`** `{issues: BoardIssue[]}` with Issue shape (`identifier` key, expanded `initiative`/`cycle`, `columns/issueTypes/labels/customFields/issueTemplates/assignees/viewer/permissions/sharingEnabled`), plus `GET /issues/:id` `IssueWithFields` shape, issue writes returning flat Issue; local current shapes differ (P0 for core board/issue screens).
5. **Better-auth password reset/verification/magic-link/social/passkey endpoints used by login/register screens**: at least `request-password-reset`, `reset-password`, `send-verification-email`, `verify-email`, `sign-in/magic-link`, `magic-link/verify`; passkey methods currently unsupported (`baPasskeyUnsupported`); `sign-in/social` must implement OIDC/Google redirect/callback or at minimum fail cleanly when disabled (auth-config flags hide buttons).
6. **Members/roles** for project screens: `/permission-catalog` full matrix shape; `/teams/:id/roles` paged `Role[]`; project member page shape; `/teams/:id/projects/options`; `/teams/:id` rich TeamDetail; `/workspaces` and `/workspaces/:id` rich shapes; `/me`/`account/preferences` shape.
7. **Media**: cookie auth on `/attachments/:uuid/raw`, `/avatars/:id/raw`, `/initiative-attachments/:uuid/raw`, `/share/document/:token/assets/:uuid/raw`; missing `/documents/:id/assets/:publicId/raw` for protected media; UUID-compatible tokens/publicIds.
8. **Notifications/unread/inbox** minimal shapes (`{items,nextCursor}`, `{unread}`) and `GET /sync/rev?scopes=` `{revs}` for live refresh polling (web likely calls sync on every page; wrong response may cause refetch loops/errors).
9. **Global document routes** if project docs screen is in core navigation: `/documents/:id` etc. (project-scoped docs can partially work only if web uses global paths — it does for page/details/comments/assets, so P0 for docs; if docs hidden/failing is acceptable, still project scaffold expects `/projects/:key/documents` list).
10. **Static web serving**: replace custom Go SPA with upstream Next.js standalone container; configure `API_URL`, `SERVICE_URL_API`, `PRIVACY_URL`, `TERMS_URL`, trusted origins/CORS, cookie domain/Host prefix behavior. Local `internal/web` should not intercept routes if upstream web is fronted separately (or proxy/304 redirect).

---

## 9. Prioritized fix list

### P0 — blocks upstream web parity / security
1. **Auth cookie + better-auth contract**: emit/read `better-auth.session_token` (+ `__Host-`/`__Secure-`/domain rules), implement/verify `/api/auth/get-session`, sign-in/out/up, username login, password reset/verification/magic-link, CSRF origin behavior, `auth-config` exact fields, proper error `{error,code}`. Files: `internal/auth/auth.go`, `internal/api/auth_handlers.go`, `internal/config/config.go`, `internal/api/api.go` middleware/CORS. Verify `ba*` handlers referenced in `registerAuth` are implemented (missing definitions at snapshot).
2. **Serve upstream `apps/web` unchanged** (Next.js standalone web container) against Go API; remove/replace custom SPA routing gate. Update compose/README/env (`API_URL`, `SERVICE_URL_API`, `PRIVACY_URL`, `TERMS_URL`, `WEB_PORT`).
3. **Core DTOs**: align `GET /projects` (array, `ref/teamRef/workspaceSlug/role/via/features`), `GET /projects/{ref}` (`ProjectScaffold` incl. customFields/issueTemplates/assignees/viewer/permissions), `GET /projects/work-items` (`ProjectDetail[]`), `GET /projects/{ref}/issues/board` + `GET/PATCH/POST /issues` (`IssueResponse` with `identifier`, nested initiative/cycle, `labelIds`, `fieldValues`, `loggedMinutes`, `statusSince`, `source`), project/team/workspace/member shapes. Wire existing `backend_a_parity` store helpers into handlers (`internal/api/projects.go`, `issues.go`, `workspaces.go`, `workspace_extra.go`).
4. **MCP endpoint**: replace 3-tool stub with authenticated streamable HTTP MCP supporting tools/list + tools/call + discover/catalog/execute, generated route tools/catalog matching upstream; implement OAuth metadata/consent or at least valid bearer auth and 405 GET/DELETE. (`internal/api/misc.go:1548-1585`; upstream `apps/api/src/mcp/*`).
5. **SCIM auth/security**: verify SCIM bearer token, SCIM error/content-type shapes, SCIM schemas/groups mappings; currently open unauthenticated user/team creation/deletion. (`internal/api/misc.go:1850-2095`; add SCIM tables/migrations).
6. **Global documents routes + protected media** (`/documents/:documentId/...`, `/documents/:documentId/assets/:publicId/raw`, team/workspace doc spaces) and share/asset URL shapes; local only project-scoped paths. (`internal/api/documents.go`, `misc.go`, `api.go` rewrite).
7. **Notification/inbox + sync contract** at least shapes used by web (`/notifications` paged, `/notifications/unread` `{unread}`, `/sync/rev` `{revs}` scoped) to avoid broken shell/inbox/live refresh. (`internal/api/misc.go`, `internal/store`).
8. **Missing tables/routes for core model**: join_requests, favorite/folder, team/workspace cycles & global initiatives, multi_member/custom field members, document spaces, notification_delivery/push_subscription, notification defaults/team settings. At minimum add migrations and schema support; routes per §3/§8.

### P1 — important feature parity
1. **Config/runtime wiring**: use parsed S3/SSRF/trusted proxy/cookie domain/web push/worker tuning; wire god settings (`auth-settings`, `email-settings`, `storage-settings`, `job-settings`, `oidc-settings`, `google-settings`, `slack/discord/telegram-settings`) to runtime; add env `GIT_WEBHOOK_BASE_URL`, `PRIVACY_URL`, `TERMS_URL`, backup/migration env; mail provider parity (Resend/SMTP OAuth/email templates).
2. **Background jobs**: implement auto-archive, share expiry sweep, cycle rollover, trace pruning, import worker/adapters + logs/records, notification delivery outbox (email/Telegram/push/Slack/Discord), webhook cleanup/auto-disable/lease/SSRF allowlist, schedule status/column triggers, agent invocation dispatch, external runner queue/scopes/in-flight limits; honor job-settings intervals.
3. **Stub handlers**: Slack/Discord/Telegram linking, connected apps, git accounts/repos/providers/webhooks, link-previews, webhook secret read/event-types/deliveries shapes, imports preview/test/export, GitHub skill discovery, noteBoardCreators, runner initiators, god updates, permission catalog, workspace/team avatars, `/slugs/:slug`, `/god/join-targets`, `/import-jobs/:id/log`, `POST /import-jobs/:id/{pause,resume,cancel}` shape, `PUT /attachments/:id` replace, `GET /webhooks/:id/secret`.
4. **MCP/OAuth**: real OAuth 2.1 provider/token/consent/refresh and discovery docs; passkeys/WebAuthn with passkey table; magic link/email verification real flows; account linking/unlinking/connected apps; API key list/create/delete better-auth shapes/expiry (`itp_` prefix), workspace API key cap.
5. **Agent runtime/chat**: SSE run/chat streaming, AG-UI events, chat thread/message/event persistence and usage/favorites, tools/skills runtime, invocation signing, runner queue contract, model pricing/analytics, schedule status types; remove `chatEvents/chatStream/cancelChat` stubs.
6. **Reports/analytics**: full cycle report/capacity/velocity (project+team+workspace), initiative report/health/progress, dashboards/widgets data, analytics sections (pulse/breakdown/burnup/agent runs/webhook stats) and real search ranking/typos.
7. **Docs parity**: global document paths, team/workspace spaces & settings/home/search, comments resolution, revisions trigger/equivalent, document members/access, steps/collab session semantics, share bundles/expiry/includeChildren/includeIssues, asset URL shape.
8. **Members/roles/team/workspace**: rich Team/TeamDetail/TeamMember/Workspace DTOs + paging/filters, roles matrix/usage/system roles/targetRoleId, member description/role changes, join requests auto-join/invite gates/email domains/expiry, SCIM membership sources, workspace locks/max concurrent cap/sharing teams/responders.
9. **Checklist gate, multi-member fields, actions condition/effect/extensions**, issue sources/issue key alias, subtask delete/archive modes and responses, worklog/loggedMinutes, views any-of filters/private/publish shape, favorites layout/folders.
10. **Web/Slack/Discord integrations + Git sync**: real provider APIs, issue sync, comments/attachments magic words, webhook signature verification/events, Slack/Discord bot notifications, Telegram bot hot reload/DB token, web push delivery.

### P2 — nice to have / polish
- Update check/release feed/whats-new, telemetry sender/opt-out, build branding/logo/section config, extensions/edition hooks, i18n and email translations, S3 external endpoint/full S3 tests, backup/migration reporting, import retry/telemetry/job logs UI, event-grouped webhook UI metadata, advanced doc viewers, keyboard shortcut overrides, custom themes, onboarding/showcase preferences, `GET /` health exact shape `{name,status:'ok'}`, remove legacy custom SPA once upstream web is served.

---

## Appendix: verification notes
- Local route count and source timestamps shifted during audit; `internal/api/auth_handlers.go` at 13:07 registered `ba*` handler names not yet found as definitions in `internal/api` when checked at 13:08 — likely another agent mid-edit; verify build before assuming.
- Local migration list grew to include `0030_backend_c_parity.sql`, `0040_runtime_queue.sql`; table comparison in §2 is based on initial `0001–0004` + `0010` and should be refreshed after current work lands.
- No source files were modified by this audit; only this markdown report was created.
