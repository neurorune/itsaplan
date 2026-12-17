-- Backend A parity columns: workspace/team metadata, member roles, rich
-- preferences, issue template fields, custom field values and saved actions.

ALTER TABLE team_member ADD COLUMN role_id integer REFERENCES team_role(id) ON DELETE SET NULL;
ALTER TABLE team ADD COLUMN team_cycles boolean NOT NULL DEFAULT false;
ALTER TABLE team ADD COLUMN image text;
ALTER TABLE team ADD COLUMN previous_slug text;

ALTER TABLE workspace ADD COLUMN previous_slug text;
ALTER TABLE workspace ADD COLUMN image text;
ALTER TABLE workspace ADD COLUMN join_request_responders text NOT NULL DEFAULT 'owner';
ALTER TABLE workspace ADD COLUMN sharing_team_ids text NOT NULL DEFAULT '[]';

ALTER TABLE user_preference ADD COLUMN time_format text NOT NULL DEFAULT '24h';
ALTER TABLE user_preference ADD COLUMN custom_theme text;
ALTER TABLE user_preference ADD COLUMN agent_runs_view text NOT NULL DEFAULT 'full';
ALTER TABLE user_preference ADD COLUMN issue_stats_view text NOT NULL DEFAULT 'compact';
ALTER TABLE user_preference ADD COLUMN issue_activity_view text NOT NULL DEFAULT 'flat';
ALTER TABLE user_preference ADD COLUMN document_comments_sort text NOT NULL DEFAULT 'position';
ALTER TABLE user_preference ADD COLUMN showcase_seen boolean NOT NULL DEFAULT false;
ALTER TABLE user_preference ADD COLUMN unsent_comment_notice_hidden boolean NOT NULL DEFAULT false;
ALTER TABLE user_preference ADD COLUMN hotkeys text NOT NULL DEFAULT '{}';

ALTER TABLE issue_template ADD COLUMN description text NOT NULL DEFAULT '';
ALTER TABLE issue_template ADD COLUMN title_template text NOT NULL DEFAULT '';
ALTER TABLE issue_template ADD COLUMN description_template text NOT NULL DEFAULT '';
ALTER TABLE issue_template ADD COLUMN type_id integer;
ALTER TABLE issue_template ADD COLUMN column_id integer;
ALTER TABLE issue_template ADD COLUMN priority text;
ALTER TABLE issue_template ADD COLUMN assignee_user_id text;
ALTER TABLE issue_template ADD COLUMN label_ids text NOT NULL DEFAULT '[]';

ALTER TABLE issue_field_value ADD COLUMN option_ids text NOT NULL DEFAULT '[]';
ALTER TABLE issue_field_value ADD COLUMN user_ids text NOT NULL DEFAULT '[]';

ALTER TABLE issue_saved_action ADD COLUMN condition text NOT NULL DEFAULT '{}';
ALTER TABLE issue_saved_action ADD COLUMN effect text NOT NULL DEFAULT '{}';
ALTER TABLE issue_saved_action ADD COLUMN extensions text NOT NULL DEFAULT '{}';
ALTER TABLE issue_saved_action ADD COLUMN position double precision NOT NULL DEFAULT 0;
ALTER TABLE issue_saved_action ADD COLUMN updated_at timestamp NOT NULL DEFAULT CURRENT_TIMESTAMP;

ALTER TABLE team_invite ADD COLUMN expires_at timestamp;

CREATE INDEX IF NOT EXISTS project_member_user_idx ON project_member(user_id);
CREATE INDEX IF NOT EXISTS team_member_user_idx ON team_member(user_id);
CREATE INDEX IF NOT EXISTS issue_activity_parent_idx ON issue_activity(reply_to_id);
CREATE INDEX IF NOT EXISTS cycle_team_idx ON cycle(project_id, completed_at);
