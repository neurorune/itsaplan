package api

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/neurorune/itsaplan/internal/store"
)

// Issue import drafts back the /imports/{importId} routes. A draft points at an
// uploaded CSV/JSON attachment; confirming it creates issues in the project.

func issueImportDTO(d *store.IssueImportRow) map[string]any {
	out := map[string]any{
		"id": d.ID, "projectId": d.ProjectID, "filename": d.Filename,
		"contentType": d.ContentType, "sizeBytes": d.SizeBytes, "status": d.Status,
		"mapping": d.Mapping, "createdAt": d.CreatedAt, "updatedAt": d.UpdatedAt,
	}
	if d.ErrorText != nil {
		out["error"] = *d.ErrorText
	}
	return out
}

func (s *Server) issueImportFor(r *http.Request) (*store.IssueImportRow, error) {
	id := strings.TrimSpace(r.PathValue("importId"))
	if id == "" {
		return nil, badRequest("Invalid import id")
	}
	draft, err := s.Store.IssueImportByPublicID(r.Context(), id)
	if err != nil {
		return nil, notFound("Import not found")
	}
	if _, _, _, err := s.projectByID(r, draft.ProjectID); err != nil {
		return nil, notFound("Import not found")
	}
	return draft, nil
}

func normalizeImportHeader(h string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(h) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func autoImportFields(header []string) map[string]any {
	fields := map[string]any{}
	set := func(field, column string) {
		if _, ok := fields[field]; !ok {
			fields[field] = column
		}
	}
	for _, h := range header {
		switch normalizeImportHeader(h) {
		case "id", "identifier", "key", "issuekey":
			set("id", h)
		case "title", "name", "summary", "subject":
			set("title", h)
		case "description", "body", "details", "notes":
			set("description", h)
		case "priority":
			set("priority", h)
		case "state", "status", "column", "stage":
			set("state", h)
		case "assignee", "owner", "assignedto", "assigneeemail":
			set("assignee", h)
		case "labels", "tags":
			set("labels", h)
		}
	}
	return fields
}

func importFieldMap(mapping map[string]any, header []string) map[string]string {
	out := map[string]string{}
	if raw, ok := mapping["fields"].(map[string]any); ok {
		for k, v := range raw {
			if str, ok := v.(string); ok && str != "" {
				out[k] = str
			}
		}
	}
	auto := autoImportFields(header)
	for k, v := range auto {
		if _, ok := out[k]; !ok {
			out[k] = v.(string)
		}
	}
	return out
}

func importCell(row []string, header []string, column string) string {
	if column == "" {
		return ""
	}
	for i, h := range header {
		if h == column && i < len(row) {
			return strings.TrimSpace(row[i])
		}
	}
	return ""
}

// createIssueImport accepts either a multipart upload (field "file") or JSON
// {"attachmentId": n, "mapping": {...}} and stores a mapped draft.
func (s *Server) createIssueImport(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	attachmentID := 0
	mapping := map[string]any{}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		if err := r.ParseMultipartForm(maxAttachment); err != nil {
			return badRequest("Upload a CSV or JSON file up to 25 MB")
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			return badRequest("Choose a file")
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, maxAttachment))
		if err != nil {
			return badRequest("Could not read the uploaded file")
		}
		ct := header.Header.Get("Content-Type")
		if ct == "" {
			ct = guessContentType(header.Filename)
		}
		headerRow := []string{}
		if looksLikeCSV(header.Filename, ct, data) {
			reader := csv.NewReader(bytes.NewReader(data))
			reader.FieldsPerRecord = -1
			reader.LazyQuotes = true
			if row, err := reader.Read(); err == nil {
				headerRow = row
			}
		}
		key, size, err := s.Storage.Save(bytes.NewReader(data), header.Filename)
		if err != nil {
			return err
		}
		a, err := s.Store.CreateChatAttachment(r.Context(), p.ID, u.ID, key, header.Filename, ct, size)
		if err != nil {
			return err
		}
		attachmentID = a.ID
		mapping = map[string]any{"columns": headerRow, "fields": autoImportFields(headerRow)}
		if raw := strings.TrimSpace(r.FormValue("mapping")); raw != "" {
			var override map[string]any
			if err := json.Unmarshal([]byte(raw), &override); err == nil {
				for k, v := range override {
					mapping[k] = v
				}
			}
		}
	} else {
		var in struct {
			AttachmentID int            `json:"attachmentId"`
			Mapping      map[string]any `json:"mapping"`
		}
		if err := decodeJSON(r, &in); err != nil {
			return err
		}
		if in.AttachmentID <= 0 {
			return badRequest("attachmentId is required")
		}
		a, _, err := s.Store.ChatAttachmentByID(r.Context(), in.AttachmentID)
		if err != nil || a.ProjectID != p.ID {
			return badRequest("Unknown attachment")
		}
		attachmentID = in.AttachmentID
		if in.Mapping != nil {
			mapping = in.Mapping
		}
	}
	draft, err := s.Store.CreateIssueImport(r.Context(), p.ID, attachmentID, mapping)
	if err != nil {
		return err
	}
	return s.created(w, issueImportDTO(draft))
}

func looksLikeCSV(filename, contentType string, data []byte) bool {
	lower := strings.ToLower(filename)
	if strings.HasSuffix(lower, ".json") || strings.Contains(contentType, "json") {
		return false
	}
	if strings.Contains(contentType, "csv") || strings.HasSuffix(lower, ".csv") || strings.HasSuffix(lower, ".tsv") {
		return true
	}
	return len(data) > 0 && bytes.ContainsRune(data, ',')
}

func (s *Server) getIssueImport(w http.ResponseWriter, r *http.Request) error {
	draft, err := s.issueImportFor(r)
	if err != nil {
		return err
	}
	return s.ok(w, issueImportDTO(draft))
}

func (s *Server) cancelIssueImport(w http.ResponseWriter, r *http.Request) error {
	draft, err := s.issueImportFor(r)
	if err != nil {
		return err
	}
	if draft.Status == "confirmed" {
		return badRequest("This import was already confirmed")
	}
	if err := s.Store.SetIssueImportStatus(r.Context(), draft.ID, "cancelled", nil); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// confirmIssueImport parses the stored attachment and creates the issues. The
// draft is claimed atomically so a double submit cannot import twice.
func (s *Server) confirmIssueImport(w http.ResponseWriter, r *http.Request) error {
	draft, err := s.issueImportFor(r)
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	claimed, err := s.Store.ClaimIssueImport(r.Context(), draft.ID)
	if err != nil {
		return err
	}
	if !claimed {
		return badRequest("This import was already confirmed or cancelled")
	}
	fail := func(err error) error {
		msg := err.Error()
		_ = s.Store.SetIssueImportStatus(r.Context(), draft.ID, "failed", &msg)
		return err
	}
	f, _, err := s.Storage.Open(draft.StorageKey)
	if err != nil {
		return fail(errors.New("The uploaded file is no longer available"))
	}
	defer f.Close()

	cols, _ := s.Store.Columns(r.Context(), draft.ProjectID)
	defaultColumn := 0
	if len(cols) > 0 {
		defaultColumn = cols[0].ID
	}
	if defaultColumn == 0 {
		return fail(errors.New("The project has no workflow column"))
	}
	columnByName := map[string]int{}
	for _, c := range cols {
		columnByName[strings.ToLower(strings.TrimSpace(c.Name))] = c.ID
	}

	reader := csv.NewReader(f)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	header, err := reader.Read()
	if err != nil {
		return fail(errors.New("The uploaded file is not valid CSV"))
	}
	fields := importFieldMap(draft.Mapping, header)
	if fields["title"] == "" {
		return fail(errors.New("Map a column to the issue title"))
	}

	created, skipped, failed := 0, 0, 0
	var firstErr string
	for {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			failed++
			if firstErr == "" {
				firstErr = err.Error()
			}
			break
		}
		title := importCell(row, header, fields["title"])
		if title == "" {
			skipped++
			continue
		}
		columnID := defaultColumn
		if state := importCell(row, header, fields["state"]); state != "" {
			if id, ok := columnByName[strings.ToLower(state)]; ok {
				columnID = id
			}
		}
		x := &store.Issue{
			ProjectID: draft.ProjectID, Title: title, ColumnID: columnID,
			Description:     importCell(row, header, fields["description"]),
			CreatedByUserID: &u.ID,
		}
		if priority := importCell(row, header, fields["priority"]); priority != "" {
			p := strings.ToLower(priority)
			x.Priority = &p
		}
		if assignee := importCell(row, header, fields["assignee"]); assignee != "" {
			if target, err := s.Store.UserByEmail(r.Context(), assignee); err == nil {
				x.AssigneeUserID = &target.ID
			} else if target, err := s.Store.UserByUsername(r.Context(), assignee); err == nil {
				x.AssigneeUserID = &target.ID
			}
		}
		if err := s.Store.CreateIssue(r.Context(), x, columnID, u.ID); err != nil {
			failed++
			if firstErr == "" {
				firstErr = err.Error()
			}
			continue
		}
		created++
	}
	status := "completed"
	var errText *string
	if failed > 0 {
		status = "completed_with_errors"
		msg := firstErr
		if msg == "" {
			msg = "Some rows could not be imported"
		}
		errText = &msg
	}
	if err := s.Store.SetIssueImportStatus(r.Context(), draft.ID, status, errText); err != nil {
		return err
	}
	out := map[string]any{"id": draft.ID, "status": status, "created": created, "skipped": skipped, "failed": failed}
	if errText != nil {
		out["error"] = *errText
	}
	return s.ok(w, out)
}
