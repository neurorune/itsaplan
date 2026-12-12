package store

import (
	"context"
	"time"
)

// ---------------- app settings ----------------

// Setting reads a JSON app setting (nil when absent).
func (s *Store) Setting(ctx context.Context, key string) ([]byte, error) {
	var b []byte
	err := s.Pool.QueryRow(ctx, `SELECT value FROM app_setting WHERE key=$1`, key).Scan(&b)
	return b, err
}

// SetSetting writes a JSON app setting.
func (s *Store) SetSetting(ctx context.Context, key string, value any) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO app_setting(key,value,updated_at) VALUES($1,$2,now())
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value, updated_at=now()`, key, JSON(value))
	return err
}

// ---------------- project templates ----------------

// ProjectTemplates lists workspace templates.
func (s *Store) ProjectTemplates(ctx context.Context, workspaceID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,name,description,all_teams,publication_url,published_at,created_at
		FROM project_template WHERE workspace_id=$1 ORDER BY created_at DESC`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id int
		var name, desc string
		var allTeams bool
		var pubURL *string
		var publishedAt *time.Time
		var created time.Time
		if err := rows.Scan(&id, &name, &desc, &allTeams, &pubURL, &publishedAt, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "name": name, "description": desc, "allTeams": allTeams,
			"publicationUrl": pubURL, "publishedAt": publishedAt, "createdAt": created})
	}
	return out, rows.Err()
}

// CreateProjectTemplate stores a project snapshot.
func (s *Store) CreateProjectTemplate(ctx context.Context, workspaceID int, name, description string, snapshot any, allTeams bool) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO project_template(workspace_id,name,description,snapshot,all_teams)
		VALUES($1,$2,$3,$4,$5) RETURNING id`, workspaceID, name, description, JSON(snapshot), allTeams).Scan(&id)
	return id, err
}

// ProjectTemplate loads a template with its snapshot.
func (s *Store) ProjectTemplate(ctx context.Context, id int) (map[string]any, error) {
	var name, description string
	var snapshot []byte
	var allTeams bool
	err := s.Pool.QueryRow(ctx, `SELECT name,description,snapshot,all_teams FROM project_template WHERE id=$1`, id).
		Scan(&name, &description, &snapshot, &allTeams)
	if err != nil {
		return nil, err
	}
	var snap any
	DecodeJSON(snapshot, &snap)
	return map[string]any{"id": id, "name": name, "description": description, "snapshot": snap, "allTeams": allTeams}, nil
}

// DeleteProjectTemplate removes a template.
func (s *Store) DeleteProjectTemplate(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM project_template WHERE id=$1`, id)
	return err
}

// ---------------- imports ----------------

// CreateImportJob queues an import.
func (s *Store) CreateImportJob(ctx context.Context, projectID int, actorID, source string, config any) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO import_job(project_id,created_by_user_id,source,config,phase,status)
		VALUES($1,$2,$3,$4,'pending','pending') RETURNING id`, projectID, actorID, source, JSON(config)).Scan(&id)
	return id, err
}

// ImportJobs lists jobs for a project.
func (s *Store) ImportJobs(ctx context.Context, projectID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,source,phase,status,source_project_name,last_error,created_at,updated_at
		FROM import_job WHERE project_id=$1 ORDER BY id DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, attempts int
		var source, phase, status string
		var srcName, lastErr *string
		var created, updated time.Time
		if err := rows.Scan(&id, &source, &phase, &status, &srcName, &lastErr, &created, &updated); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "source": source, "phase": phase, "status": status,
			"sourceProjectName": srcName, "lastError": lastErr, "createdAt": created, "updatedAt": updated, "attempts": attempts})
	}
	return out, rows.Err()
}

// ImportJobByID loads raw config for the worker.
func (s *Store) ImportJobByID(ctx context.Context, id int) (map[string]any, error) {
	var projectID int
	var source, status string
	var config []byte
	err := s.Pool.QueryRow(ctx, `SELECT project_id,source,status,config FROM import_job WHERE id=$1`, id).
		Scan(&projectID, &source, &status, &config)
	if err != nil {
		return nil, err
	}
	var cfg any
	DecodeJSON(config, &cfg)
	return map[string]any{"id": id, "projectId": projectID, "source": source, "status": status, "config": cfg}, nil
}

// SetImportStatus updates job progress.
func (s *Store) SetImportStatus(ctx context.Context, id int, phase, status, errMsg string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE import_job SET phase=$2,status=$3,last_error=NULLIF($4,''),updated_at=now() WHERE id=$1`,
		id, phase, status, errMsg)
	return err
}

// ---------------- git ----------------

// GitLinks lists development links for an issue.
func (s *Store) GitLinks(ctx context.Context, issueID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,provider,repo,number,url,state,title,created_at FROM git_issue_link
		WHERE issue_id=$1 ORDER BY id DESC`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id, number int
		var provider, repo, url, state, title string
		var created time.Time
		if err := rows.Scan(&id, &provider, &repo, &number, &url, &state, &title, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "provider": provider, "repo": repo, "number": number, "url": url,
			"state": state, "title": title, "createdAt": created})
	}
	return out, rows.Err()
}

// AddGitLink links a pull request or branch.
func (s *Store) AddGitLink(ctx context.Context, issueID int, provider, repo string, number int, url, state, title string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO git_issue_link(issue_id,provider,repo,number,url,state,title)
		VALUES($1,$2,$3,$4,$5,$6,$7)`, issueID, provider, repo, number, url, state, title)
	return err
}

// ---------------- user preferences ----------------

// UserPreference reads the preference row as a map.
func (s *Store) UserPreference(ctx context.Context, userID string) (map[string]any, error) {
	var out map[string]any
	rows, err := s.Pool.Query(ctx, `SELECT row_to_json(p) FROM user_preference p WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return map[string]any{"timezone": "UTC", "locale": "en", "theme": "system"}, rows.Err()
	}
	var raw []byte
	if err := rows.Scan(&raw); err != nil {
		return nil, err
	}
	DecodeJSON(raw, &out)
	return out, rows.Err()
}

// UpdateUserPreferences updates a whitelisted subset.
func (s *Store) UpdateUserPreferences(ctx context.Context, userID string, patch map[string]any) error {
	allowed := map[string]bool{"timezone": true, "locale": true, "theme": true, "issue_open_mode": true,
		"start_page": true, "show_chat_by_default": true, "issue_stats_open": true, "auto_watch": true,
		"palette": true, "onboarding_seen": true}
	for k, v := range patch {
		if !allowed[k] {
			continue
		}
		if _, err := s.Pool.Exec(ctx, `UPDATE user_preference SET `+k+`=$2, updated_at=now() WHERE user_id=$1`, userID, v); err != nil {
			return err
		}
	}
	return nil
}

// SetLastProject remembers where the user was.
func (s *Store) SetLastProject(ctx context.Context, userID string, projectID, workspaceID int) {
	s.Pool.Exec(ctx, `UPDATE user_preference SET last_project_id=$2,last_workspace_id=$3,updated_at=now() WHERE user_id=$1`,
		userID, projectID, workspaceID)
}

// ---------------- boards ----------------

// WorkspaceBoards lists workspace-level boards.
func (s *Store) WorkspaceBoards(ctx context.Context, workspaceID int, userID string) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,name,icon,is_private,created_at FROM board
		WHERE workspace_id=$1 AND (is_private=false OR owner_user_id=$2) ORDER BY position,id`, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id int
		var name string
		var icon *string
		var priv bool
		var created time.Time
		if err := rows.Scan(&id, &name, &icon, &priv, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "name": name, "icon": icon, "isPrivate": priv, "createdAt": created})
	}
	return out, rows.Err()
}

// CreateBoard inserts a workspace board.
func (s *Store) CreateBoard(ctx context.Context, workspaceID int, name string, projectIDs []int, ownerID string) (int, error) {
	var id int
	err := s.Tx(ctx, func(tx pgxTx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO board(workspace_id,name,owner_user_id,is_private) VALUES($1,$2,$3,false)
			RETURNING id`, workspaceID, name, ownerID).Scan(&id); err != nil {
			return err
		}
		for _, p := range projectIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO board_project(board_id,project_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, id, p); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

// ---------------- misc ----------------

// TeamNotificationSettings returns stored provider settings.
func (s *Store) TeamNotificationSettings(ctx context.Context, teamID int) (map[string]any, error) {
	var b []byte
	err := s.Pool.QueryRow(ctx, `SELECT value FROM app_setting WHERE key=$1`, "team-notify:"+itoa(teamID)).Scan(&b)
	if err != nil {
		return map[string]any{}, nil
	}
	var out map[string]any
	DecodeJSON(b, &out)
	return out, nil
}

// ProjectSetting reads a keyed setting.
func (s *Store) ProjectSetting(ctx context.Context, projectID int, key string) (map[string]any, error) {
	var b []byte
	err := s.Pool.QueryRow(ctx, `SELECT value FROM project_setting WHERE project_id=$1 AND key=$2`, projectID, key).Scan(&b)
	if err != nil {
		return map[string]any{}, nil
	}
	var out map[string]any
	DecodeJSON(b, &out)
	return out, nil
}

// SetProjectSetting writes a keyed setting.
func (s *Store) SetProjectSetting(ctx context.Context, projectID int, key string, value any) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO project_setting(project_id,key,value,updated_at) VALUES($1,$2,$3,now())
		ON CONFLICT (project_id,key) DO UPDATE SET value=EXCLUDED.value,updated_at=now()`, projectID, key, JSON(value))
	return err
}

// ---------------- model prices / skills / tools ----------------

func (s *Store) ModelPrices(ctx context.Context) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,model,input_per_mtok,output_per_mtok,updated_at FROM model_price ORDER BY model`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id int
		var model string
		var in, outP float64
		var updated time.Time
		if err := rows.Scan(&id, &model, &in, &outP, &updated); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "model": model, "inputPerMtok": in, "outputPerMtok": outP, "updatedAt": updated})
	}
	return out, rows.Err()
}

func (s *Store) SetModelPrice(ctx context.Context, model string, in, out float64) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO model_price(model,input_per_mtok,output_per_mtok,updated_at)
		VALUES($1,$2,$3,now()) ON CONFLICT (model) DO UPDATE SET input_per_mtok=$2,output_per_mtok=$3,updated_at=now()`,
		model, in, out)
	return err
}

func (s *Store) Skills(ctx context.Context, teamID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,name,description,source,source_url,files FROM agent_skill WHERE team_id=$1 ORDER BY name`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id int
		var name, desc, source string
		var sourceURL *string
		var files []byte
		if err := rows.Scan(&id, &name, &desc, &source, &sourceURL, &files); err != nil {
			return nil, err
		}
		var f any
		DecodeJSON(files, &f)
		out = append(out, map[string]any{"id": id, "name": name, "description": desc, "source": source, "sourceUrl": sourceURL, "files": f})
	}
	return out, rows.Err()
}

func (s *Store) CreateSkill(ctx context.Context, teamID int, name, description, source, sourceURL string, files any) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO agent_skill(team_id,name,description,source,source_url,files)
		VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, teamID, name, description, source, sourceURL, JSON(files)).Scan(&id)
	return id, err
}

func (s *Store) DeleteSkill(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM agent_skill WHERE id=$1`, id)
	return err
}

func (s *Store) Tools(ctx context.Context, teamID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,tool_key,config FROM agent_tool WHERE team_id=$1 ORDER BY tool_key`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var id int
		var key string
		var cfg []byte
		if err := rows.Scan(&id, &key, &cfg); err != nil {
			return nil, err
		}
		var c any
		DecodeJSON(cfg, &c)
		out = append(out, map[string]any{"id": id, "toolKey": key, "config": c})
	}
	return out, rows.Err()
}

func (s *Store) CreateTool(ctx context.Context, teamID int, key string, config any) (int, error) {
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO agent_tool(team_id,tool_key,config) VALUES($1,$2,$3) RETURNING id`, teamID, key, JSON(config)).Scan(&id)
	return id, err
}

func (s *Store) DeleteTool(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM agent_tool WHERE id=$1`, id)
	return err
}

// ---------------- global search ----------------

// SearchResult is a unified search hit.
type SearchResult struct {
	Type      string    `json:"type"`
	ID        int       `json:"id"`
	Title     string    `json:"title"`
	Subtitle  string    `json:"subtitle"`
	ProjectID int       `json:"projectId,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Search finds issues, documents, and projects by text.
func (s *Store) Search(ctx context.Context, workspaceID int, projectIDs []int, q string, limit int) ([]SearchResult, error) {
	if limit <= 0 {
		limit = 20
	}
	out := []SearchResult{}
	if len(projectIDs) > 0 {
		rows, err := s.Pool.Query(ctx, `SELECT 'issue',i.id,i.title,p.key||'-'||i.sequence_number||' · '||c.name,i.project_id,i.updated_at
			FROM issue i JOIN project p ON p.id=i.project_id JOIN project_column c ON c.id=i.column_id
			WHERE i.project_id=ANY($1) AND i.archived_at IS NULL AND (i.title ILIKE '%'||$2||'%' OR i.description ILIKE '%'||$2||'%')
			ORDER BY i.updated_at DESC LIMIT $3`, projectIDs, q, limit)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var r SearchResult
			if err := rows.Scan(&r.Type, &r.ID, &r.Title, &r.Subtitle, &r.ProjectID, &r.UpdatedAt); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, r)
		}
		rows.Close()
		rows, err = s.Pool.Query(ctx, `SELECT 'document',d.id,d.title,p.name,d.project_id,d.updated_at
			FROM project_document d JOIN project p ON p.id=d.project_id
			WHERE d.project_id=ANY($1) AND d.archived_at IS NULL AND (d.title ILIKE '%'||$2||'%' OR d.content ILIKE '%'||$2||'%')
			ORDER BY d.updated_at DESC LIMIT $3`, projectIDs, q, limit)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var r SearchResult
			if err := rows.Scan(&r.Type, &r.ID, &r.Title, &r.Subtitle, &r.ProjectID, &r.UpdatedAt); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, r)
		}
		rows.Close()
	}
	prows, err := s.Pool.Query(ctx, `SELECT 'project',p.id,p.name,t.name,p.id,p.created_at FROM project p
		JOIN team t ON t.id=p.team_id WHERE t.workspace_id=$1 AND p.archived_at IS NULL
		AND (p.name ILIKE '%'||$2||'%' OR p.key ILIKE '%'||$2||'%') LIMIT $3`, workspaceID, q, limit)
	if err != nil {
		return nil, err
	}
	defer prows.Close()
	for prows.Next() {
		var r SearchResult
		if err := prows.Scan(&r.Type, &r.ID, &r.Title, &r.Subtitle, &r.ProjectID, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, prows.Err()
}
