-- Initial schema for the Go port of It's a Plan.
-- Names follow the upstream Drizzle schema so data and concepts port 1:1.

CREATE TABLE IF NOT EXISTS app_setting (
    key        text PRIMARY KEY,
    value      jsonb NOT NULL DEFAULT '{}'::jsonb,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS "user" (
    id             text PRIMARY KEY,
    name           text NOT NULL,
    email          text NOT NULL,
    email_verified boolean NOT NULL DEFAULT false,
    image          text,
    username       text,
    display_username text,
    role           text NOT NULL DEFAULT 'member',
    active         boolean NOT NULL DEFAULT true,
    is_agent       boolean NOT NULL DEFAULT false,
    password_hash  text,
    last_seen_at   timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS user_email_uq ON "user" (lower(email));
CREATE UNIQUE INDEX IF NOT EXISTS user_username_uq ON "user" (lower(username)) WHERE username IS NOT NULL;

CREATE TABLE IF NOT EXISTS session (
    id         text PRIMARY KEY,
    token_hash text NOT NULL UNIQUE,
    user_id    text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    ip_address text NOT NULL DEFAULT '',
    user_agent text NOT NULL DEFAULT '',
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS session_user_idx ON session(user_id);

CREATE TABLE IF NOT EXISTS apikey (
    id           text PRIMARY KEY,
    user_id      text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    name         text NOT NULL DEFAULT '',
    prefix       text NOT NULL DEFAULT '',
    key_hash     text NOT NULL UNIQUE,
    last_used_at timestamptz,
    expires_at   timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS verification (
    id         text PRIMARY KEY,
    type       text NOT NULL,
    identifier text NOT NULL,
    value      text NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS verification_ident_idx ON verification(type, identifier);

CREATE TABLE IF NOT EXISTS workspace (
    id                   serial PRIMARY KEY,
    name                 text NOT NULL,
    slug                 text NOT NULL UNIQUE,
    color                text NOT NULL DEFAULT '#7c5cff',
    team_creation        text NOT NULL DEFAULT 'everyone',
    max_concurrent_runs  integer NOT NULL DEFAULT 4,
    sharing_enabled      boolean NOT NULL DEFAULT true,
    sharing_teams_only   boolean NOT NULL DEFAULT false,
    inherited            boolean NOT NULL DEFAULT false,
    created_at           timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS workspace_manager (
    workspace_id integer NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    user_id      text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    role         text NOT NULL DEFAULT 'owner',
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, user_id)
);

CREATE TABLE IF NOT EXISTS team (
    id                serial PRIMARY KEY,
    workspace_id      integer NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    name              text NOT NULL,
    slug              text NOT NULL,
    mcp_enabled       boolean NOT NULL DEFAULT true,
    sharing_selected  boolean NOT NULL DEFAULT false,
    default_agent_ids jsonb NOT NULL DEFAULT '[]'::jsonb,
    created_at        timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS team_ws_slug_uq ON team(workspace_id, slug);

CREATE TABLE IF NOT EXISTS team_member (
    team_id    integer NOT NULL REFERENCES team(id) ON DELETE CASCADE,
    user_id    text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    role       text NOT NULL DEFAULT 'member',
    source     text NOT NULL DEFAULT 'direct',
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (team_id, user_id)
);

CREATE TABLE IF NOT EXISTS team_role (
    id          serial PRIMARY KEY,
    team_id     integer REFERENCES team(id) ON DELETE CASCADE,
    name        text NOT NULL,
    is_default  boolean NOT NULL DEFAULT false,
    permissions jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS project (
    id                       serial PRIMARY KEY,
    team_id                  integer NOT NULL REFERENCES team(id) ON DELETE CASCADE,
    key                      text NOT NULL,
    name                     text NOT NULL,
    description              text NOT NULL DEFAULT '',
    next_sequence            integer NOT NULL DEFAULT 1,
    mcp_enabled              boolean NOT NULL DEFAULT true,
    initiatives_enabled      boolean NOT NULL DEFAULT true,
    dashboards_enabled       boolean NOT NULL DEFAULT true,
    documents_enabled        boolean NOT NULL DEFAULT true,
    notes_enabled            boolean NOT NULL DEFAULT true,
    cycles_enabled           boolean NOT NULL DEFAULT true,
    subtasks_enabled         boolean NOT NULL DEFAULT true,
    checklists_enabled       boolean NOT NULL DEFAULT true,
    issue_stats_enabled      boolean NOT NULL DEFAULT true,
    points_estimate_enabled  boolean NOT NULL DEFAULT true,
    time_estimate_enabled    boolean NOT NULL DEFAULT true,
    time_logging_enabled     boolean NOT NULL DEFAULT false,
    require_closed_checklists boolean NOT NULL DEFAULT false,
    archived_at              timestamptz,
    created_at               timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS project_team_key_uq ON project(team_id, upper(key));

CREATE TABLE IF NOT EXISTS project_member (
    project_id   integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    user_id      text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    role         text NOT NULL DEFAULT 'member',
    role_id      integer,
    description  text NOT NULL DEFAULT '',
    source       text NOT NULL DEFAULT 'direct',
    is_favorite  boolean NOT NULL DEFAULT false,
    is_hidden    boolean NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, user_id)
);

CREATE TABLE IF NOT EXISTS project_setting (
    project_id integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    key        text NOT NULL,
    value      jsonb NOT NULL DEFAULT '{}'::jsonb,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, key)
);

CREATE TABLE IF NOT EXISTS project_column (
    id                 serial PRIMARY KEY,
    project_id         integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    name               text NOT NULL,
    state_type         text NOT NULL DEFAULT 'unstarted',
    color              text NOT NULL DEFAULT '#9aa0aa',
    position           integer NOT NULL DEFAULT 0,
    wip_limit          integer,
    wip_mode           text NOT NULL DEFAULT 'warn',
    auto_assign_user_id text,
    created_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS project_column_project_idx ON project_column(project_id, position);

CREATE TABLE IF NOT EXISTS issue_type (
    id         serial PRIMARY KEY,
    project_id integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    name       text NOT NULL,
    icon       text NOT NULL DEFAULT 'circle',
    color      text NOT NULL DEFAULT '#9aa0aa',
    is_default boolean NOT NULL DEFAULT false,
    position   integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS label_group (
    id         serial PRIMARY KEY,
    project_id integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    name       text NOT NULL,
    color      text NOT NULL DEFAULT '#9aa0aa',
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS label (
    id         serial PRIMARY KEY,
    project_id integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    group_id   integer REFERENCES label_group(id) ON DELETE SET NULL,
    name       text NOT NULL,
    color      text NOT NULL DEFAULT '#9aa0aa',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS label_project_idx ON label(project_id);

CREATE TABLE IF NOT EXISTS cycle (
    id           serial PRIMARY KEY,
    project_id   integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    name         text NOT NULL,
    goal         text NOT NULL DEFAULT '',
    start_date   date NOT NULL,
    end_date     date NOT NULL,
    completed_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS cycle_project_idx ON cycle(project_id, start_date);

CREATE TABLE IF NOT EXISTS initiative (
    id            serial PRIMARY KEY,
    project_id    integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    title         text NOT NULL,
    description   text NOT NULL DEFAULT '',
    status        text NOT NULL DEFAULT 'planned',
    owner_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
    priority      text,
    start_date    date,
    target_date   date,
    position      double precision NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS initiative_label (
    initiative_id integer NOT NULL REFERENCES initiative(id) ON DELETE CASCADE,
    label_id      integer NOT NULL REFERENCES label(id) ON DELETE CASCADE,
    PRIMARY KEY (initiative_id, label_id)
);

CREATE TABLE IF NOT EXISTS board (
    id            serial PRIMARY KEY,
    workspace_id  integer NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    name          text NOT NULL,
    icon          text,
    filters       jsonb NOT NULL DEFAULT '{}'::jsonb,
    display       jsonb NOT NULL DEFAULT '{}'::jsonb,
    position      double precision NOT NULL DEFAULT 0,
    is_private    boolean NOT NULL DEFAULT false,
    owner_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS board_project (
    board_id   integer NOT NULL REFERENCES board(id) ON DELETE CASCADE,
    project_id integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    PRIMARY KEY (board_id, project_id)
);

CREATE TABLE IF NOT EXISTS issue (
    id                serial PRIMARY KEY,
    project_id        integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    sequence_number   integer NOT NULL,
    type_id           integer REFERENCES issue_type(id) ON DELETE SET NULL,
    initiative_id     integer REFERENCES initiative(id) ON DELETE SET NULL,
    cycle_id          integer REFERENCES cycle(id) ON DELETE SET NULL,
    column_id         integer NOT NULL REFERENCES project_column(id),
    parent_id         integer REFERENCES issue(id) ON DELETE CASCADE,
    assignee_user_id  text REFERENCES "user"(id) ON DELETE SET NULL,
    delegate_user_id  text REFERENCES "user"(id) ON DELETE SET NULL,
    created_by_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
    title             text NOT NULL,
    description       text NOT NULL DEFAULT '',
    priority          text,
    estimate_points   numeric,
    estimate_minutes  integer,
    start_date        date,
    due_date          date,
    position          double precision NOT NULL DEFAULT 0,
    archived_at       timestamptz,
    share_token       uuid,
    share_extended    boolean NOT NULL DEFAULT false,
    share_expires_at  timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS issue_project_seq_uq ON issue(project_id, sequence_number);
CREATE INDEX IF NOT EXISTS issue_column_idx ON issue(column_id, position);
CREATE INDEX IF NOT EXISTS issue_assignee_idx ON issue(assignee_user_id);
CREATE INDEX IF NOT EXISTS issue_parent_idx ON issue(parent_id);
CREATE UNIQUE INDEX IF NOT EXISTS issue_share_token_uq ON issue(share_token) WHERE share_token IS NOT NULL;

CREATE TABLE IF NOT EXISTS issue_status (
    id          serial PRIMARY KEY,
    issue_id    integer NOT NULL REFERENCES issue(id) ON DELETE CASCADE,
    column_id   integer,
    column_name text,
    state_type  text,
    entered_at  timestamptz NOT NULL DEFAULT now(),
    left_at     timestamptz
);
CREATE INDEX IF NOT EXISTS issue_status_issue_idx ON issue_status(issue_id, entered_at);

CREATE TABLE IF NOT EXISTS issue_label (
    issue_id integer NOT NULL REFERENCES issue(id) ON DELETE CASCADE,
    label_id integer NOT NULL REFERENCES label(id) ON DELETE CASCADE,
    PRIMARY KEY (issue_id, label_id)
);

CREATE TABLE IF NOT EXISTS issue_cycle (
    id        serial PRIMARY KEY,
    issue_id  integer NOT NULL REFERENCES issue(id) ON DELETE CASCADE,
    cycle_id  integer NOT NULL REFERENCES cycle(id) ON DELETE CASCADE,
    entered_at timestamptz NOT NULL DEFAULT now(),
    left_at   timestamptz
);

CREATE TABLE IF NOT EXISTS issue_activity (
    id             serial PRIMARY KEY,
    issue_id       integer REFERENCES issue(id) ON DELETE CASCADE,
    initiative_id  integer REFERENCES initiative(id) ON DELETE CASCADE,
    kind           text NOT NULL DEFAULT 'comment',
    reply_to_id    integer REFERENCES issue_activity(id) ON DELETE CASCADE,
    actor_user_id  text REFERENCES "user"(id) ON DELETE SET NULL,
    actor_name     text,
    actor_source   text NOT NULL DEFAULT 'user',
    body           text,
    action         text,
    payload        jsonb NOT NULL DEFAULT '{}'::jsonb,
    edited_at      timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS issue_activity_issue_idx ON issue_activity(issue_id, created_at);

CREATE TABLE IF NOT EXISTS issue_activity_reaction (
    activity_id integer NOT NULL REFERENCES issue_activity(id) ON DELETE CASCADE,
    user_id     text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    emoji       text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (activity_id, user_id, emoji)
);

CREATE TABLE IF NOT EXISTS issue_link (
    id              serial PRIMARY KEY,
    source_issue_id integer NOT NULL REFERENCES issue(id) ON DELETE CASCADE,
    target_issue_id integer NOT NULL REFERENCES issue(id) ON DELETE CASCADE,
    kind            text NOT NULL DEFAULT 'relates',
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (source_issue_id, target_issue_id, kind)
);

CREATE TABLE IF NOT EXISTS issue_checklist (
    id         serial PRIMARY KEY,
    issue_id   integer NOT NULL REFERENCES issue(id) ON DELETE CASCADE,
    title      text NOT NULL,
    position   double precision NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS issue_checklist_item (
    id           serial PRIMARY KEY,
    checklist_id integer NOT NULL REFERENCES issue_checklist(id) ON DELETE CASCADE,
    title        text NOT NULL,
    done         boolean NOT NULL DEFAULT false,
    position     double precision NOT NULL DEFAULT 0,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS issue_attachment (
    id           serial PRIMARY KEY,
    public_id    uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    issue_id     integer NOT NULL REFERENCES issue(id) ON DELETE CASCADE,
    storage_key  text NOT NULL,
    filename     text NOT NULL,
    content_type text NOT NULL DEFAULT 'application/octet-stream',
    size_bytes   bigint NOT NULL DEFAULT 0,
    source_url   text,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS issue_watcher (
    issue_id   integer NOT NULL REFERENCES issue(id) ON DELETE CASCADE,
    user_id    text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    subscribed boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (issue_id, user_id)
);

CREATE TABLE IF NOT EXISTS issue_favorite (
    issue_id integer NOT NULL REFERENCES issue(id) ON DELETE CASCADE,
    user_id  text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    position integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (issue_id, user_id)
);

CREATE TABLE IF NOT EXISTS issue_worklog (
    id          serial PRIMARY KEY,
    issue_id    integer NOT NULL REFERENCES issue(id) ON DELETE CASCADE,
    user_id     text REFERENCES "user"(id) ON DELETE SET NULL,
    minutes     integer NOT NULL DEFAULT 0,
    note        text NOT NULL DEFAULT '',
    started_at  timestamptz NOT NULL DEFAULT now(),
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS custom_field (
    id            serial PRIMARY KEY,
    project_id    integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    issue_type_id integer REFERENCES issue_type(id) ON DELETE CASCADE,
    name          text NOT NULL,
    field_type    text NOT NULL DEFAULT 'text',
    member_scope  text,
    show_in_body  boolean NOT NULL DEFAULT false,
    position      integer NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS custom_field_option (
    id       serial PRIMARY KEY,
    field_id integer NOT NULL REFERENCES custom_field(id) ON DELETE CASCADE,
    value    text NOT NULL,
    color    text NOT NULL DEFAULT '#9aa0aa',
    position integer NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS issue_field_value (
    id                 serial PRIMARY KEY,
    issue_id           integer NOT NULL REFERENCES issue(id) ON DELETE CASCADE,
    field_id           integer NOT NULL REFERENCES custom_field(id) ON DELETE CASCADE,
    value_text         text,
    value_number       numeric,
    value_bool         boolean,
    value_date         date,
    value_datetime     timestamptz,
    value_datetime_end timestamptz,
    value_user_id      text,
    UNIQUE (issue_id, field_id)
);

CREATE TABLE IF NOT EXISTS project_document (
    id                     serial PRIMARY KEY,
    project_id             integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    parent_id              integer REFERENCES project_document(id) ON DELETE CASCADE,
    title                  text NOT NULL DEFAULT 'Untitled',
    content                text NOT NULL DEFAULT '',
    icon                   text,
    metadata               jsonb NOT NULL DEFAULT '{}'::jsonb,
    full_width             boolean NOT NULL DEFAULT false,
    is_private             boolean NOT NULL DEFAULT false,
    is_locked              boolean NOT NULL DEFAULT false,
    is_pinned              boolean NOT NULL DEFAULT false,
    pin_position           double precision,
    archived_at            timestamptz,
    archived_by_ancestor_id integer,
    position               double precision NOT NULL DEFAULT 0,
    version                integer NOT NULL DEFAULT 1,
    owner_user_id          text REFERENCES "user"(id) ON DELETE SET NULL,
    created_by_user_id     text REFERENCES "user"(id) ON DELETE SET NULL,
    updated_by_user_id     text REFERENCES "user"(id) ON DELETE SET NULL,
    share_token            uuid,
    share_expires_at       timestamptz,
    share_include_children boolean NOT NULL DEFAULT false,
    share_include_issues   boolean NOT NULL DEFAULT false,
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS project_document_project_idx ON project_document(project_id, position);

CREATE TABLE IF NOT EXISTS project_document_revision (
    id           serial PRIMARY KEY,
    document_id  integer NOT NULL REFERENCES project_document(id) ON DELETE CASCADE,
    version      integer NOT NULL,
    title        text NOT NULL,
    content      text NOT NULL,
    icon         text,
    metadata     jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_by_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (document_id, version)
);

CREATE TABLE IF NOT EXISTS document_comment (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id         integer NOT NULL REFERENCES project_document(id) ON DELETE CASCADE,
    parent_id           uuid REFERENCES document_comment(id) ON DELETE CASCADE,
    author_id           text REFERENCES "user"(id) ON DELETE SET NULL,
    body                text NOT NULL,
    quote               text NOT NULL DEFAULT '',
    selection_from      integer,
    selection_to        integer,
    orphaned            boolean NOT NULL DEFAULT false,
    resolved_at         timestamptz,
    resolved_by_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS project_document_issue (
    document_id integer NOT NULL REFERENCES project_document(id) ON DELETE CASCADE,
    issue_id    integer NOT NULL REFERENCES issue(id) ON DELETE CASCADE,
    PRIMARY KEY (document_id, issue_id)
);

CREATE TABLE IF NOT EXISTS note_board (
    id                serial PRIMARY KEY,
    project_id        integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    owner_user_id     text REFERENCES "user"(id) ON DELETE SET NULL,
    created_by_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
    name              text NOT NULL DEFAULT 'Notes',
    canvas            jsonb NOT NULL DEFAULT '{"notes":[],"connections":[]}'::jsonb,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS project_view (
    id             serial PRIMARY KEY,
    project_id     integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    name           text NOT NULL,
    icon           text,
    filters        jsonb NOT NULL DEFAULT '{}'::jsonb,
    display        jsonb NOT NULL DEFAULT '{}'::jsonb,
    position       double precision NOT NULL DEFAULT 0,
    share_token    uuid,
    share_extended boolean NOT NULL DEFAULT false,
    share_expires_at timestamptz,
    is_private     boolean NOT NULL DEFAULT false,
    owner_user_id  text REFERENCES "user"(id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS project_view_preference (
    view_id   integer NOT NULL REFERENCES project_view(id) ON DELETE CASCADE,
    user_id   text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    position  integer,
    is_hidden boolean NOT NULL DEFAULT false,
    PRIMARY KEY (view_id, user_id)
);

CREATE TABLE IF NOT EXISTS project_dashboard (
    id         serial PRIMARY KEY,
    project_id integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    name       text NOT NULL,
    icon       text,
    layout     jsonb NOT NULL DEFAULT '[]'::jsonb,
    position   double precision NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS project_template (
    id             serial PRIMARY KEY,
    workspace_id   integer NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    name           text NOT NULL,
    description    text NOT NULL DEFAULT '',
    snapshot       jsonb NOT NULL DEFAULT '{}'::jsonb,
    all_teams      boolean NOT NULL DEFAULT false,
    publication_id text,
    publication_url text,
    published_at   timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS notification (
    id                  serial PRIMARY KEY,
    user_id             text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    project_id          integer REFERENCES project(id) ON DELETE CASCADE,
    issue_id            integer REFERENCES issue(id) ON DELETE CASCADE,
    source_activity_id  integer REFERENCES issue_activity(id) ON DELETE CASCADE,
    document_id         integer REFERENCES project_document(id) ON DELETE CASCADE,
    document_comment_id uuid,
    type                text NOT NULL,
    actor_user_id       text REFERENCES "user"(id) ON DELETE SET NULL,
    actor_name          text,
    reaction_emoji      text,
    read_at             timestamptz,
    snoozed_until       timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS notification_user_idx ON notification(user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS user_notification_preference (
    id             serial PRIMARY KEY,
    user_id        text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    project_id     integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    email_events   jsonb NOT NULL DEFAULT '[]'::jsonb,
    telegram_events jsonb NOT NULL DEFAULT '[]'::jsonb,
    slack_events   jsonb NOT NULL DEFAULT '[]'::jsonb,
    discord_events jsonb NOT NULL DEFAULT '[]'::jsonb,
    push_events    jsonb NOT NULL DEFAULT '[]'::jsonb,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, project_id)
);

CREATE TABLE IF NOT EXISTS user_preference (
    user_id      text PRIMARY KEY REFERENCES "user"(id) ON DELETE CASCADE,
    timezone     text NOT NULL DEFAULT 'UTC',
    locale       text NOT NULL DEFAULT 'en',
    theme        text NOT NULL DEFAULT 'system',
    issue_open_mode text NOT NULL DEFAULT 'modal',
    start_page   text NOT NULL DEFAULT 'home',
    show_chat_by_default boolean NOT NULL DEFAULT true,
    issue_stats_open boolean NOT NULL DEFAULT true,
    auto_watch   boolean NOT NULL DEFAULT true,
    palette      text NOT NULL DEFAULT 'violet',
    onboarding_seen boolean NOT NULL DEFAULT false,
    last_project_id integer,
    last_workspace_id integer,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS webhook (
    id                   serial PRIMARY KEY,
    project_id           integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    url                  text NOT NULL,
    secret               text NOT NULL,
    events               jsonb NOT NULL DEFAULT '[]'::jsonb,
    is_active            boolean NOT NULL DEFAULT true,
    consecutive_failures integer NOT NULL DEFAULT 0,
    created_at           timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS webhook_delivery (
    id              serial PRIMARY KEY,
    webhook_id      integer NOT NULL REFERENCES webhook(id) ON DELETE CASCADE,
    event_id        uuid NOT NULL DEFAULT gen_random_uuid(),
    event_type      text NOT NULL,
    payload         jsonb NOT NULL DEFAULT '{}'::jsonb,
    status          text NOT NULL DEFAULT 'pending',
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_error      text,
    response_status integer,
    response_body   text,
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS webhook_delivery_pending_idx ON webhook_delivery(status, next_attempt_at);

CREATE TABLE IF NOT EXISTS ai_agent (
    id                    serial PRIMARY KEY,
    team_id               integer NOT NULL REFERENCES team(id) ON DELETE CASCADE,
    user_id               text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    username              text NOT NULL,
    kind                  text NOT NULL DEFAULT 'internal',
    model                 text,
    instructions          text NOT NULL DEFAULT '',
    tools                 jsonb NOT NULL DEFAULT '[]'::jsonb,
    temperature           double precision,
    reasoning_effort      text,
    max_steps             integer DEFAULT 20,
    run_timeout_sec       integer DEFAULT 900,
    trigger_on_mention    boolean NOT NULL DEFAULT true,
    trigger_on_assign     boolean NOT NULL DEFAULT true,
    chat_enabled          boolean NOT NULL DEFAULT true,
    delegation_delay_sec  integer NOT NULL DEFAULT 30,
    memory_enabled        boolean NOT NULL DEFAULT false,
    memory_last_messages  integer NOT NULL DEFAULT 20,
    owner_user_id         text REFERENCES "user"(id) ON DELETE SET NULL,
    runner_scope          text NOT NULL DEFAULT 'workspace',
    runner_token          text,
    last_seen_at          timestamptz,
    invocation_url        text,
    invocation_secret     text,
    created_at            timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS agent_run (
    id                     serial PRIMARY KEY,
    agent_id               integer NOT NULL REFERENCES ai_agent(id) ON DELETE CASCADE,
    project_id             integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    issue_id               integer REFERENCES issue(id) ON DELETE CASCADE,
    schedule_id            integer,
    trigger                text NOT NULL DEFAULT 'manual',
    scheduled_for          timestamptz,
    source_activity_id     integer REFERENCES issue_activity(id) ON DELETE SET NULL,
    requested_by_user_id   text REFERENCES "user"(id) ON DELETE SET NULL,
    started_by_user_id     text REFERENCES "user"(id) ON DELETE SET NULL,
    parent_run_id          integer,
    root_run_id            integer,
    document_id            integer REFERENCES project_document(id) ON DELETE CASCADE,
    prompt                 text NOT NULL DEFAULT '',
    thread_id              text NOT NULL DEFAULT '',
    continues_thread       boolean NOT NULL DEFAULT false,
    session_id             text,
    status                 text NOT NULL DEFAULT 'queued',
    attempts               integer NOT NULL DEFAULT 0,
    next_attempt_at        timestamptz NOT NULL DEFAULT now(),
    claimed_by             text,
    claimed_at             timestamptz,
    lease_expires_at       timestamptz,
    last_error             text,
    output                 text,
    input_tokens           integer,
    output_tokens          integer,
    started_at             timestamptz,
    execution_started_at   timestamptz,
    finished_at            timestamptz,
    created_at             timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS agent_run_queue_idx ON agent_run(status, next_attempt_at);

CREATE TABLE IF NOT EXISTS agent_run_trace (
    run_id      integer NOT NULL REFERENCES agent_run(id) ON DELETE CASCADE,
    attempt     integer NOT NULL DEFAULT 1,
    session_id  text,
    events      jsonb NOT NULL DEFAULT '[]'::jsonb,
    next_offset integer NOT NULL DEFAULT 0,
    truncated   boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (run_id, attempt)
);

CREATE TABLE IF NOT EXISTS agent_schedule (
    id           serial PRIMARY KEY,
    agent_id     integer NOT NULL REFERENCES ai_agent(id) ON DELETE CASCADE,
    project_id   integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    name         text NOT NULL,
    prompt       text NOT NULL DEFAULT '',
    type         text NOT NULL DEFAULT 'cron',
    cron         text,
    timezone     text NOT NULL DEFAULT 'UTC',
    status       text NOT NULL DEFAULT 'active',
    next_run_at  timestamptz,
    column_id    integer REFERENCES project_column(id) ON DELETE SET NULL,
    delay_sec    integer NOT NULL DEFAULT 0,
    options      jsonb NOT NULL DEFAULT '{}'::jsonb,
    last_run_at  timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS agent_schedule_next_idx ON agent_schedule(status, next_run_at);

CREATE TABLE IF NOT EXISTS agent_skill (
    id          serial PRIMARY KEY,
    team_id     integer NOT NULL REFERENCES team(id) ON DELETE CASCADE,
    name        text NOT NULL,
    description text NOT NULL DEFAULT '',
    source      text NOT NULL DEFAULT 'inline',
    source_url  text,
    files       jsonb NOT NULL DEFAULT '[]'::jsonb,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS agent_tool (
    id            serial PRIMARY KEY,
    team_id       integer NOT NULL REFERENCES team(id) ON DELETE CASCADE,
    tool_key      text NOT NULL,
    credential_id integer,
    config        jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS agent_chat_thread (
    id            text PRIMARY KEY,
    agent_id      integer NOT NULL REFERENCES ai_agent(id) ON DELETE CASCADE,
    user_id       text NOT NULL REFERENCES "user"(id) ON DELETE CASCADE,
    title         text,
    cli_session_id text,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS agent_chat_message (
    id            serial PRIMARY KEY,
    thread_id     text NOT NULL REFERENCES agent_chat_thread(id) ON DELETE CASCADE,
    agent_id      integer NOT NULL REFERENCES ai_agent(id) ON DELETE CASCADE,
    role          text NOT NULL,
    content       text NOT NULL DEFAULT '',
    status        text NOT NULL DEFAULT 'sent',
    attempts      integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_error    text,
    started_at    timestamptz,
    finished_at   timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS agent_chat_message_thread_idx ON agent_chat_message(thread_id, id);

CREATE TABLE IF NOT EXISTS integration_credential (
    id           serial PRIMARY KEY,
    workspace_id integer NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    provider     text NOT NULL,
    name         text NOT NULL DEFAULT '',
    secret_ciphertext text NOT NULL DEFAULT '',
    config       jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS model_price (
    id            serial PRIMARY KEY,
    model         text NOT NULL,
    input_per_mtok  numeric NOT NULL DEFAULT 0,
    output_per_mtok numeric NOT NULL DEFAULT 0,
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (model)
);

CREATE TABLE IF NOT EXISTS import_job (
    id            serial PRIMARY KEY,
    project_id    integer NOT NULL REFERENCES project(id) ON DELETE CASCADE,
    created_by_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
    source        text NOT NULL,
    source_project_name text,
    source_project_url  text,
    phase         text NOT NULL DEFAULT 'pending',
    status        text NOT NULL DEFAULT 'pending',
    config        jsonb NOT NULL DEFAULT '{}'::jsonb,
    cursor        jsonb NOT NULL DEFAULT '{}'::jsonb,
    attempts      integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_error    text,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS git_provider_connection (
    id           serial PRIMARY KEY,
    workspace_id integer NOT NULL REFERENCES workspace(id) ON DELETE CASCADE,
    provider     text NOT NULL,
    base_url     text,
    token        text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS git_issue_link (
    id         serial PRIMARY KEY,
    issue_id   integer NOT NULL REFERENCES issue(id) ON DELETE CASCADE,
    provider   text NOT NULL DEFAULT 'github',
    repo       text NOT NULL,
    number     integer,
    url        text NOT NULL DEFAULT '',
    state      text NOT NULL DEFAULT 'open',
    title      text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS user_telegram_account (
    user_id       text PRIMARY KEY REFERENCES "user"(id) ON DELETE CASCADE,
    chat_id       bigint NOT NULL,
    username      text,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS user_git_account (
    user_id      text PRIMARY KEY REFERENCES "user"(id) ON DELETE CASCADE,
    provider     text NOT NULL,
    username     text NOT NULL,
    access_token text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now()
);
