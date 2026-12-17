package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/imports"
	"github.com/neurorune/itsaplan/internal/store"
)

const maxImportAttempts = 5

// processImports claims one pending import job and runs it to completion or a
// recorded retry/failure.
func (w *Worker) processImports(ctx context.Context) {
	jobs, err := w.st.ClaimDueImportJobs(ctx, 1, 2*time.Minute, []string{"plane", "linear", "trello"})
	if err != nil {
		w.log.Warn("claim import jobs", "err", err)
		return
	}
	for _, job := range jobs {
		w.processImportJob(ctx, job)
	}
}

func (w *Worker) importJobActive(ctx context.Context, id int) bool {
	status, _, err := w.st.ImportJobStatus(ctx, id)
	if err != nil {
		return false
	}
	return status == "pending" || status == "running"
}

func (w *Worker) processImportJob(ctx context.Context, job store.ImportJobClaim) {
	var cfg map[string]any
	if len(job.Config) > 0 {
		if err := json.Unmarshal(job.Config, &cfg); err != nil {
			_ = w.st.AppendImportLog(ctx, job.ID, "error", "invalid import config: "+err.Error(), 1)
			_ = w.st.FailImportJob(ctx, job.ID, "invalid import config")
			return
		}
	}
	credJSON := job.CredentialCipher
	if strings.TrimSpace(credJSON) != "" && w.cipher != nil {
		plain, err := w.cipher.Decrypt(credJSON)
		if err != nil {
			_ = w.st.AppendImportLog(ctx, job.ID, "error", "cannot decrypt import credential", 1)
			_ = w.st.FailImportJob(ctx, job.ID, "cannot decrypt import credential")
			return
		}
		credJSON = plain
	}
	cred := map[string]any{}
	if strings.TrimSpace(credJSON) != "" {
		if err := json.Unmarshal([]byte(credJSON), &cred); err != nil {
			_ = w.st.AppendImportLog(ctx, job.ID, "error", "invalid import credential payload", 1)
			_ = w.st.FailImportJob(ctx, job.ID, "missing or invalid import credential")
			return
		}
	}
	// Credentials may also arrive inside the config map for deployments that
	// do not store a separate encrypted credential.
	for k, v := range cfg {
		if _, exists := cred[k]; !exists {
			cred[k] = v
		}
	}
	if len(cred) == 0 {
		_ = w.st.AppendImportLog(ctx, job.ID, "error", "import job has no credentials configured", 1)
		_ = w.st.FailImportJob(ctx, job.ID, "missing import credential")
		return
	}
	if !w.importJobActive(ctx, job.ID) {
		_ = w.st.ReleaseImportLease(ctx, job.ID)
		return
	}
	project, err := w.st.ProjectByID(ctx, job.ProjectID)
	if err != nil {
		_ = w.st.FailImportJob(ctx, job.ID, "project not found")
		return
	}
	columns, err := w.st.Columns(ctx, project.ID)
	if err != nil || len(columns) == 0 {
		_ = w.st.FailImportJob(ctx, job.ID, "project has no workflow columns")
		return
	}
	var issues []imports.IssueData
	var sourceName, sourceURL string
	switch job.Source {
	case "plane":
		baseURL := stringField(cred, "baseUrl")
		slug := stringField(cred, "workspaceSlug")
		apiKey := stringField(cred, "apiKey")
		projectID := stringField(cfg, "planeProjectId")
		if projectID == "" {
			projectID = stringField(cred, "planeProjectId")
		}
		if projectID == "" {
			_ = w.st.FailImportJob(ctx, job.ID, "import job has no source project configured")
			return
		}
		sourceName = firstNonEmptyStr(stringField(cfg, "planeProjectKey"), projectID)
		sourceURL = strings.TrimRight(baseURL, "/")
		issues, err = imports.PlaneFetchIssues(ctx, baseURL, slug, apiKey, projectID)
	case "linear":
		apiKey := stringField(cred, "apiKey")
		teamID := firstNonEmptyStr(stringField(cfg, "teamId"), stringField(cred, "teamId"))
		projectFilter := firstNonEmptyStr(stringField(cfg, "projectFilter"), "none")
		projectID := stringField(cfg, "projectId")
		sourceName = firstNonEmptyStr(stringField(cfg, "teamKey"), teamID)
		issues, err = imports.LinearFetchIssues(ctx, apiKey, teamID, projectFilter, projectID)
	case "trello":
		apiKey := stringField(cred, "apiKey")
		token := firstNonEmptyStr(stringField(cred, "token"), stringField(cred, "apiToken"))
		boardID := firstNonEmptyStr(stringField(cfg, "boardId"), stringField(cred, "boardId"))
		sourceName = boardID
		issues, err = imports.TrelloFetchIssues(ctx, apiKey, token, boardID)
	default:
		_ = w.st.FailImportJob(ctx, job.ID, "unsupported import source "+job.Source)
		return
	}
	if err != nil {
		_ = w.st.AppendImportLog(ctx, job.ID, "error", err.Error(), 1)
		if !w.importJobActive(ctx, job.ID) {
			_ = w.st.ReleaseImportLease(ctx, job.ID)
			return
		}
		if isPermanentImportError(err) || job.Attempts >= maxImportAttempts {
			_ = w.st.FailImportJob(ctx, job.ID, err.Error())
		} else {
			_ = w.st.RetryImportJobLater(ctx, job.ID, time.Duration(job.Attempts)*30*time.Second, err.Error())
		}
		return
	}
	if sourceName != "" || sourceURL != "" {
		_ = w.st.SaveImportJobSourceProject(ctx, job.ID, sourceName, sourceURL)
	}
	actorID := ""
	if job.CreatedByUserID != nil {
		actorID = *job.CreatedByUserID
	}
	created := 0
	skipped := 0
	for _, item := range issues {
		if !w.importJobActive(ctx, job.ID) {
			_ = w.st.AppendImportLog(ctx, job.ID, "warn", "Import paused or canceled", 1)
			_ = w.st.ReleaseImportLease(ctx, job.ID)
			return
		}
		if strings.TrimSpace(item.Title) == "" {
			skipped++
			continue
		}
		if existing, err := w.st.ImportRecordLocalID(ctx, job.ID, "issue", item.SourceID); err == nil && existing != nil {
			skipped++
			continue
		}
		columnID := chooseImportColumn(columns, item.State)
		issue := &store.Issue{
			ProjectID:   project.ID,
			Title:       item.Title,
			Description: item.Description,
			Priority:    normalizePriority(item.Priority, columns, item.State),
			DueDate:     item.DueDate,
		}
		if err := w.st.CreateIssue(ctx, issue, columnID, actorID); err != nil {
			_ = w.st.AppendImportLog(ctx, job.ID, "warn", "Could not import "+item.Title+": "+err.Error(), 1)
			skipped++
			continue
		}
		_ = w.st.ImportRecordUpsert(ctx, job.ID, "issue", item.SourceID, &issue.ID, "issue")
		created++
	}
	_ = w.st.AppendImportLog(ctx, job.ID, "info", fmt.Sprintf("Imported %d issues (%d skipped)", created, skipped), 1)
	_ = w.st.SaveImportJobCursor(ctx, job.ID, map[string]any{"issues": len(issues)}, "done", true)
	_ = w.st.CompleteImportJob(ctx, job.ID)
}

func isPermanentImportError(err error) bool {
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "blocked url") || strings.Contains(msg, "required") || strings.Contains(msg, "not configured") {
		return true
	}
	for _, code := range []string{"http 400", "http 401", "http 403", "http 404", "http 422"} {
		if strings.Contains(msg, code) {
			return true
		}
	}
	return false
}

func chooseImportColumn(columns []store.ProjectColumn, state string) int {
	lower := strings.ToLower(strings.TrimSpace(state))
	if lower != "" {
		for _, c := range columns {
			if strings.ToLower(c.Name) == lower || strings.ToLower(c.StateType) == lower {
				return c.ID
			}
		}
		switch {
		case strings.Contains(lower, "done") || strings.Contains(lower, "complete") || strings.Contains(lower, "closed"):
			for _, c := range columns {
				if c.StateType == "completed" {
					return c.ID
				}
			}
		case strings.Contains(lower, "progress") || strings.Contains(lower, "doing") || strings.Contains(lower, "review"):
			for _, c := range columns {
				if c.StateType == "started" {
					return c.ID
				}
			}
		}
	}
	for _, c := range columns {
		if c.StateType == "unstarted" || c.StateType == "backlog" {
			return c.ID
		}
	}
	return columns[0].ID
}

func normalizePriority(priority string, columns []store.ProjectColumn, state string) *string {
	p := strings.ToLower(strings.TrimSpace(priority))
	switch p {
	case "urgent", "high", "medium", "low":
		return &p
	}
	_ = columns
	_ = state
	return nil
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
