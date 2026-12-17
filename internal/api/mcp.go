package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

// ---------------------------------- MCP ------------------------------------

func (s *Server) registerMCP(mux *http.ServeMux) {
	mux.HandleFunc("GET /mcp", s.h(s.mcpV2Get))
	mux.HandleFunc("POST /mcp", s.h(s.mcpV2Post))
	mux.HandleFunc("DELETE /mcp", s.h(s.mcpV2Delete))
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", s.h(s.mcpOAuthMetadata))
	mux.HandleFunc("GET /.well-known/oauth-authorization-server/{rest...}", s.h(s.mcpOAuthMetadata))
	mux.HandleFunc("GET /.well-known/openid-configuration", s.h(s.mcpOIDCMetadata))
	mux.HandleFunc("GET /.well-known/openid-configuration/{rest...}", s.h(s.mcpOIDCMetadata))
	mux.HandleFunc("GET /.well-known/oauth-protected-resource", s.h(s.mcpProtectedResource))
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/{rest...}", s.h(s.mcpProtectedResource))
}

func (s *Server) mcpPublicBase() string {
	base := strings.TrimRight(s.Cfg.APIURL, "/")
	if base == "" {
		base = strings.TrimRight(s.Cfg.AppURL, "/")
	}
	return base
}

func writeMCPJSON(w http.ResponseWriter, status int, v any) {
	writeJSON(w, status, v)
}

func (s *Server) mcpJSONError(w http.ResponseWriter, status, code int, message string) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"jsonrpc": "2.0",
		"error":   map[string]any{"code": code, "message": message},
		"id":      nil,
	})
	return nil
}

func (s *Server) mcpUnauthorized(w http.ResponseWriter) error {
	w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+s.mcpPublicBase()+`/.well-known/oauth-protected-resource/mcp"`)
	return s.mcpJSONError(w, http.StatusUnauthorized, -32000, "Unauthorized")
}

func (s *Server) mcpV2Get(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Allow", "POST")
	return s.mcpJSONError(w, http.StatusMethodNotAllowed, -32000, "Method not allowed.")
}

func (s *Server) mcpV2Delete(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Allow", "POST")
	return s.mcpJSONError(w, http.StatusMethodNotAllowed, -32000, "Method not allowed.")
}

func extractMCPKey(r *http.Request) string {
	if h := strings.TrimSpace(r.Header.Get("Authorization")); len(h) > 7 && strings.EqualFold(h[:6], "Bearer") && h[6] == ' ' {
		return strings.TrimSpace(h[7:])
	}
	return strings.TrimSpace(r.Header.Get("X-API-Key"))
}

func (s *Server) mcpAuthenticate(r *http.Request) (*store.User, bool) {
	// MCP is a machine endpoint: like upstream, only an API key or an OAuth
	// bearer token is accepted. A browser session cookie must not stand in for
	// one, even though the rest of the API accepts it.
	key := extractMCPKey(r)
	if key == "" {
		return nil, false
	}
	if u, err := s.Store.UserByAPIKeyHash(r.Context(), security.HashToken(key)); err == nil && u != nil && u.Active {
		return u, true
	}
	// MCP clients authenticate with an API key (or a bearer token issued by
	// the auth server as one). There is no separate OAuth token store: an
	// unknown key is simply unauthorized.
	return nil, false
}

type mcpRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

func (s *Server) mcpV2Post(w http.ResponseWriter, r *http.Request) error {
	u, ok := s.mcpAuthenticate(r)
	if !ok {
		return s.mcpUnauthorized(w)
	}
	toolsParam := r.URL.Query().Get("tools")
	catalog := false
	if _, present := r.URL.Query()["tools"]; present {
		if toolsParam != "catalog" {
			return s.mcpJSONError(w, http.StatusBadRequest, -32602, `Unknown value of "tools". Supported: catalog.`)
		}
		catalog = true
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		return s.mcpJSONError(w, http.StatusBadRequest, -32700, "Parse error")
	}
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return s.mcpJSONError(w, http.StatusBadRequest, -32700, "Parse error")
	}
	if strings.HasPrefix(trimmed, "[") {
		var batch []json.RawMessage
		if err := json.Unmarshal(body, &batch); err != nil {
			return s.mcpJSONError(w, http.StatusBadRequest, -32700, "Parse error")
		}
		if len(batch) == 0 {
			return s.mcpJSONError(w, http.StatusBadRequest, -32600, "Invalid Request")
		}
		responses := []any{}
		for _, raw := range batch {
			if resp := s.mcpHandleRaw(r, u, raw, catalog); resp != nil {
				responses = append(responses, resp)
			}
		}
		if len(responses) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return nil
		}
		writeMCPJSON(w, http.StatusOK, responses)
		return nil
	}
	resp := s.mcpHandleRaw(r, u, body, catalog)
	if resp == nil {
		w.WriteHeader(http.StatusAccepted)
		return nil
	}
	writeMCPJSON(w, http.StatusOK, resp)
	return nil
}

func (s *Server) mcpHandleRaw(r *http.Request, u *store.User, raw json.RawMessage, catalog bool) map[string]any {
	var req mcpRPCRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return map[string]any{"jsonrpc": "2.0", "id": nil,
			"error": map[string]any{"code": -32700, "message": "Parse error"}}
	}
	isNotification := len(req.ID) == 0
	id := any(nil)
	if !isNotification {
		id = req.ID
	}
	fail := func(code int, message string) map[string]any {
		if isNotification {
			return nil
		}
		return map[string]any{"jsonrpc": "2.0", "id": id,
			"error": map[string]any{"code": code, "message": message}}
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		if isNotification {
			return nil
		}
		return fail(-32600, "Invalid Request")
	}
	if strings.HasPrefix(req.Method, "notifications/") {
		return nil
	}
	reply := func(result any) map[string]any {
		if isNotification {
			return nil
		}
		return map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
	}
	switch req.Method {
	case "initialize":
		version := "2025-06-18"
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(req.Params) > 0 {
			_ = json.Unmarshal(req.Params, &params)
		}
		switch params.ProtocolVersion {
		case "2024-11-05", "2025-03-26", "2025-06-18":
			version = params.ProtocolVersion
		}
		return reply(map[string]any{
			"protocolVersion": version,
			"capabilities": map[string]any{
				"tools":     map[string]any{"listChanged": false},
				"resources": map[string]any{},
				"prompts":   map[string]any{},
			},
			"serverInfo": map[string]any{"name": "itsaplan", "title": "Itsaplan", "version": s.Cfg.Version},
			"instructions": "Itsaplan MCP server. Tools act as the authenticated account and respect " +
				"project membership and MCP project settings. Use list_projects to discover project keys.",
		})
	case "ping":
		return reply(map[string]any{})
	case "tools/list":
		return reply(map[string]any{"tools": s.mcpTools(catalog)})
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.Name) == "" {
			return fail(-32602, "Invalid params: tool name is required")
		}
		if !s.mcpToolKnown(params.Name, catalog) {
			return fail(-32602, "Unknown tool: "+params.Name)
		}
		result := s.callMCPTool(r, u, params.Name, params.Arguments)
		return reply(result)
	case "resources/list":
		return reply(map[string]any{"resources": []any{}})
	case "resources/templates/list":
		return reply(map[string]any{"resourceTemplates": []any{}})
	case "prompts/list":
		return reply(map[string]any{"prompts": []any{}})
	case "logging/setLevel":
		return reply(map[string]any{})
	default:
		return fail(-32601, "Method not found")
	}
}

func mcpTool(name, description string, properties map[string]any, required []string, readOnly bool) map[string]any {
	schema := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		schema["required"] = required
	}
	return map[string]any{
		"name": name, "description": description, "inputSchema": schema,
		"annotations": map[string]any{
			"readOnlyHint": readOnly, "destructiveHint": false,
			"idempotentHint": readOnly, "openWorldHint": false,
		},
	}
}

func (s *Server) mcpTools(catalog bool) []map[string]any {
	tools := []map[string]any{
		mcpTool("list_projects", "List projects the caller can access and whose MCP setting is enabled.",
			map[string]any{"workspaceId": map[string]any{"type": "number"}, "teamId": map[string]any{"type": "number"}}, nil, true),
		mcpTool("get_project", "Get one project by key.",
			map[string]any{"projectKey": map[string]any{"type": "string"}}, []string{"projectKey"}, true),
		mcpTool("list_issues", "List issues in a project.",
			map[string]any{
				"projectKey": map[string]any{"type": "string"}, "search": map[string]any{"type": "string"},
				"limit": map[string]any{"type": "number"}, "offset": map[string]any{"type": "number"},
				"columnId": map[string]any{"type": "number"}, "assigneeUserId": map[string]any{"type": "string"},
			}, []string{"projectKey"}, true),
		mcpTool("get_issue", "Get an issue by id or identifier (e.g. WEB-142).",
			map[string]any{
				"issueId": map[string]any{"type": "string"}, "identifier": map[string]any{"type": "string"},
				"projectKey": map[string]any{"type": "string"}, "sequenceNumber": map[string]any{"type": "number"},
			}, nil, true),
		mcpTool("create_issue", "Create an issue in a project.",
			map[string]any{
				"projectKey": map[string]any{"type": "string"}, "title": map[string]any{"type": "string"},
				"description": map[string]any{"type": "string"}, "priority": map[string]any{"type": "string"},
				"columnId": map[string]any{"type": "number"}, "assigneeUserId": map[string]any{"type": "string"},
				"labelIds": map[string]any{"type": "array", "items": map[string]any{"type": "number"}},
			}, []string{"projectKey", "title"}, false),
		mcpTool("update_issue", "Update an issue's title, description, priority, state, or assignee.",
			map[string]any{
				"issueId": map[string]any{"type": "string"}, "title": map[string]any{"type": "string"},
				"description": map[string]any{"type": "string"}, "priority": map[string]any{"type": "string"},
				"columnId": map[string]any{"type": "number"}, "assigneeUserId": map[string]any{"type": "string"},
			}, []string{"issueId"}, false),
		mcpTool("search", "Search issues across accessible MCP-enabled projects.",
			map[string]any{
				"query": map[string]any{"type": "string"}, "q": map[string]any{"type": "string"},
				"projectKey": map[string]any{"type": "string"}, "limit": map[string]any{"type": "number"},
			}, nil, true),
		mcpTool("add_comment", "Add a comment to an issue.",
			map[string]any{
				"issueId": map[string]any{"type": "string"}, "body": map[string]any{"type": "string"},
			}, []string{"issueId", "body"}, false),
	}
	if !catalog {
		return tools
	}
	// Catalog mode lists the primary tools plus a compact discover helper.
	primary := map[string]bool{
		"list_projects": true, "get_project": true, "list_issues": true,
		"get_issue": true, "create_issue": true, "update_issue": true, "search": true,
	}
	out := make([]map[string]any, 0, len(tools)+1)
	for _, t := range tools {
		if primary[t["name"].(string)] {
			out = append(out, t)
		}
	}
	out = append(out, mcpTool("add_comment", "Add a comment to an issue.",
		map[string]any{"issueId": map[string]any{"type": "string"}, "body": map[string]any{"type": "string"}},
		[]string{"issueId", "body"}, false))
	return out
}

func (s *Server) mcpToolKnown(name string, catalog bool) bool {
	for _, t := range s.mcpTools(catalog) {
		if t["name"] == name {
			return true
		}
	}
	return false
}

func mcpArgString(args map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := args[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func mcpArgInt(args map[string]any, keys ...string) (int, bool) {
	for _, k := range keys {
		v, ok := args[k]
		if !ok || v == nil {
			continue
		}
		switch n := v.(type) {
		case float64:
			return int(math.Round(n)), true
		case int:
			return n, true
		case int64:
			return int(n), true
		case string:
			if i, err := strconv.Atoi(strings.TrimSpace(n)); err == nil {
				return i, true
			}
		}
	}
	return 0, false
}

func mcpArgInts(args map[string]any, key string) []int {
	raw, ok := args[key].([]any)
	if !ok {
		return nil
	}
	out := []int{}
	for _, v := range raw {
		if f, ok := v.(float64); ok {
			out = append(out, int(math.Round(f)))
		}
	}
	return out
}

func mcpResult(structured any, isError bool) map[string]any {
	text := ""
	if isError {
		if m, ok := structured.(map[string]any); ok {
			if msg, ok := m["error"].(string); ok {
				text = msg
			}
		}
		if text == "" {
			text = fmt.Sprint(structured)
		}
	} else {
		if b, err := json.Marshal(structured); err == nil {
			text = string(b)
		} else {
			text = fmt.Sprint(structured)
		}
	}
	result := map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
	}
	if structured != nil {
		result["structuredContent"] = structured
	}
	if isError {
		result["isError"] = true
	}
	return result
}

func mcpToolError(msg string) map[string]any {
	return mcpResult(map[string]any{"error": msg}, true)
}

type mcpProjectAccess struct {
	Project   store.Project
	Team      store.Team
	Workspace store.Workspace
}

func (s *Server) mcpAccessibleProjects(r *http.Request, u *store.User) []mcpProjectAccess {
	ctx := r.Context()
	workspaces, _ := s.Store.Workspaces(ctx, u.ID, true)
	out := []mcpProjectAccess{}
	for _, ws := range workspaces {
		isMgr := s.Store.IsWorkspaceManager(ctx, ws.ID, u.ID)
		projects, _ := s.Store.ProjectsForUser(ctx, ws.ID, u.ID, isMgr)
		for _, p := range projects {
			team, err := s.Store.TeamByID(ctx, p.TeamID)
			if err != nil {
				continue
			}
			if !isMgr && s.Store.TeamRole(ctx, team.ID, u.ID) == "" && s.Store.ProjectRole(ctx, p.ID, u.ID) == "" {
				continue
			}
			out = append(out, mcpProjectAccess{Project: p, Team: *team, Workspace: ws})
		}
	}
	return out
}

func (s *Server) mcpProjectByRef(r *http.Request, u *store.User, ref string, requireMCP bool) (*mcpProjectAccess, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, errors.New("projectKey is required")
	}
	all := s.mcpAccessibleProjects(r, u)
	for i := range all {
		acc := &all[i]
		if strings.EqualFold(acc.Project.Key, ref) || strings.EqualFold(acc.Team.Slug+"."+acc.Project.Key, ref) ||
			strconv.Itoa(acc.Project.ID) == ref {
			if requireMCP && (!acc.Project.MCPEnabled || !acc.Team.MCPEnabled) {
				return nil, errors.New("MCP is disabled for this project")
			}
			return acc, nil
		}
	}
	return nil, fmt.Errorf("Project not found: %s", ref)
}

func mcpProjectSummary(acc mcpProjectAccess) map[string]any {
	return map[string]any{
		"id": acc.Project.ID, "key": acc.Project.Key, "name": acc.Project.Name,
		"description": acc.Project.Description, "teamId": acc.Team.ID, "teamName": acc.Team.Name,
		"workspaceId": acc.Workspace.ID, "workspaceSlug": acc.Workspace.Slug,
		"mcpEnabled": acc.Project.MCPEnabled && acc.Team.MCPEnabled,
	}
}

func mcpIssueSummary(x store.IssueWithMeta) map[string]any {
	return map[string]any{
		"id": x.ID, "key": x.Key, "projectId": x.ProjectID, "sequenceNumber": x.SequenceNumber,
		"title": x.Title, "description": x.Description, "priority": x.Priority,
		"columnId": x.ColumnID, "columnName": x.ColumnName, "stateType": x.StateType,
		"assigneeUserId": x.AssigneeUserID, "assigneeName": x.AssigneeName,
		"parentId": x.ParentID, "cycleId": x.CycleID, "labels": x.Labels,
		"createdAt": x.CreatedAt, "updatedAt": x.UpdatedAt, "archivedAt": x.ArchivedAt,
	}
}

var mcpIdentifierRe = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_]*)-\d+$`)

func (s *Server) mcpIssueByArg(r *http.Request, u *store.User, args map[string]any) (*store.IssueWithMeta, *mcpProjectAccess, error) {
	ctx := r.Context()
	if id, ok := mcpArgInt(args, "issueId", "id"); ok && id > 0 {
		x, err := s.Store.IssueByID(ctx, id)
		if err != nil {
			return nil, nil, errors.New("Issue not found")
		}
		acc, err := s.mcpProjectByRef(r, u, strconv.Itoa(x.ProjectID), true)
		if err != nil {
			return nil, nil, err
		}
		return x, acc, nil
	}
	idStr := mcpArgString(args, "issueId", "identifier")
	if idStr != "" {
		if i, err := strconv.Atoi(idStr); err == nil {
			x, err := s.Store.IssueByID(ctx, i)
			if err != nil {
				return nil, nil, errors.New("Issue not found")
			}
			acc, err := s.mcpProjectByRef(r, u, strconv.Itoa(x.ProjectID), true)
			if err != nil {
				return nil, nil, err
			}
			return x, acc, nil
		}
		if m := mcpIdentifierRe.FindStringSubmatch(idStr); m != nil {
			key := m[1]
			seq, _ := strconv.Atoi(idStr[len(m[1])+1:])
			acc, err := s.mcpProjectByRef(r, u, key, true)
			if err != nil {
				return nil, nil, err
			}
			x, err := s.Store.IssueByNumber(ctx, acc.Project.ID, seq)
			if err != nil {
				return nil, nil, errors.New("Issue not found")
			}
			return x, acc, nil
		}
	}
	if pk := mcpArgString(args, "projectKey"); pk != "" {
		seq, ok := mcpArgInt(args, "sequenceNumber", "number")
		if !ok {
			return nil, nil, errors.New("sequenceNumber is required")
		}
		acc, err := s.mcpProjectByRef(r, u, pk, true)
		if err != nil {
			return nil, nil, err
		}
		x, err := s.Store.IssueByNumber(ctx, acc.Project.ID, seq)
		if err != nil {
			return nil, nil, errors.New("Issue not found")
		}
		return x, acc, nil
	}
	return nil, nil, errors.New("issueId or identifier is required")
}

func (s *Server) callMCPTool(r *http.Request, u *store.User, name string, args map[string]any) map[string]any {
	ctx := r.Context()
	if args == nil {
		args = map[string]any{}
	}
	switch name {
	case "list_projects":
		wsFilter, _ := mcpArgInt(args, "workspaceId")
		teamFilter, _ := mcpArgInt(args, "teamId")
		items := []map[string]any{}
		for _, acc := range s.mcpAccessibleProjects(r, u) {
			if !acc.Project.MCPEnabled || !acc.Team.MCPEnabled {
				continue
			}
			if wsFilter > 0 && acc.Workspace.ID != wsFilter {
				continue
			}
			if teamFilter > 0 && acc.Team.ID != teamFilter {
				continue
			}
			items = append(items, mcpProjectSummary(acc))
		}
		return mcpResult(map[string]any{"projects": items}, false)
	case "get_project":
		acc, err := s.mcpProjectByRef(r, u, mcpArgString(args, "projectKey", "project"), true)
		if err != nil {
			return mcpToolError(err.Error())
		}
		return mcpResult(map[string]any{"project": mcpProjectSummary(*acc)}, false)
	case "list_issues":
		acc, err := s.mcpProjectByRef(r, u, mcpArgString(args, "projectKey", "project"), true)
		if err != nil {
			return mcpToolError(err.Error())
		}
		limit, _ := mcpArgInt(args, "limit")
		if limit <= 0 || limit > 200 {
			limit = 50
		}
		offset, _ := mcpArgInt(args, "offset")
		if offset < 0 {
			offset = 0
		}
		f := store.IssueFilter{
			ProjectID: acc.Project.ID, Limit: limit, Offset: offset,
			Search: mcpArgString(args, "search", "query", "q"),
		}
		if colID, ok := mcpArgInt(args, "columnId"); ok && colID > 0 {
			f.ColumnID = &colID
		}
		if assignee := mcpArgString(args, "assigneeUserId"); assignee != "" {
			f.AssigneeID = &assignee
		}
		issues, err := s.Store.ListIssues(ctx, f)
		if err != nil {
			return mcpToolError(err.Error())
		}
		items := make([]map[string]any, 0, len(issues))
		for _, x := range issues {
			items = append(items, mcpIssueSummary(x))
		}
		return mcpResult(map[string]any{"project": mcpProjectSummary(*acc), "issues": items, "count": len(items)}, false)
	case "get_issue":
		x, acc, err := s.mcpIssueByArg(r, u, args)
		if err != nil {
			return mcpToolError(err.Error())
		}
		labels, _ := s.Store.IssueLabels(ctx, x.ID)
		return mcpResult(map[string]any{"issue": mcpIssueSummary(*x), "labels": labels,
			"project": mcpProjectSummary(*acc)}, false)
	case "create_issue":
		acc, err := s.mcpProjectByRef(r, u, mcpArgString(args, "projectKey", "project"), true)
		if err != nil {
			return mcpToolError(err.Error())
		}
		title := mcpArgString(args, "title")
		if title == "" {
			return mcpToolError("title is required")
		}
		cols, err := s.Store.Columns(ctx, acc.Project.ID)
		if err != nil || len(cols) == 0 {
			return mcpToolError("The project has no workflow column")
		}
		columnID := cols[0].ID
		if requested, ok := mcpArgInt(args, "columnId"); ok && requested > 0 {
			valid := false
			for _, c := range cols {
				if c.ID == requested {
					valid = true
				}
			}
			if !valid {
				return mcpToolError("columnId does not belong to this project")
			}
			columnID = requested
		}
		x := &store.Issue{
			ProjectID: acc.Project.ID, Title: title,
			Description: mcpArgString(args, "description"), ColumnID: columnID,
			CreatedByUserID: &u.ID,
		}
		if p := mcpArgString(args, "priority"); p != "" {
			x.Priority = &p
		}
		if assignee := mcpArgString(args, "assigneeUserId"); assignee != "" {
			x.AssigneeUserID = &assignee
		}
		if err := s.Store.CreateIssue(ctx, x, columnID, u.ID); err != nil {
			return mcpToolError(err.Error())
		}
		if labelIDs := mcpArgInts(args, "labelIds"); len(labelIDs) > 0 {
			_ = s.Store.SetIssueLabels(ctx, x.ID, labelIDs)
		}
		full, err := s.Store.IssueByID(ctx, x.ID)
		if err != nil {
			return mcpToolError(err.Error())
		}
		s.dispatch(r, &acc.Project, full, "issue.created", u, nil)
		return mcpResult(map[string]any{"issue": mcpIssueSummary(*full)}, false)
	case "update_issue":
		x, acc, err := s.mcpIssueByArg(r, u, args)
		if err != nil {
			return mcpToolError(err.Error())
		}
		patch := store.IssuePatch{}
		if v := mcpArgString(args, "title"); v != "" {
			patch["title"] = v
		}
		if v, present := args["description"]; present {
			if s, ok := v.(string); ok {
				patch["description"] = s
			}
		}
		if v, present := args["priority"]; present {
			if s, ok := v.(string); ok {
				if s == "" {
					patch["priority"] = nil
				} else {
					patch["priority"] = s
				}
			}
		}
		if v, present := args["assigneeUserId"]; present {
			if s, ok := v.(string); ok {
				if s == "" {
					patch["assignee_user_id"] = nil
				} else {
					patch["assignee_user_id"] = s
				}
			}
		}
		if colID, ok := mcpArgInt(args, "columnId"); ok && colID > 0 {
			cols, _ := s.Store.Columns(ctx, acc.Project.ID)
			valid := false
			for _, c := range cols {
				if c.ID == colID {
					valid = true
				}
			}
			if !valid {
				return mcpToolError("columnId does not belong to this project")
			}
			patch["column_id"] = colID
		}
		if len(patch) > 0 {
			if _, err := s.Store.UpdateIssue(ctx, x.ID, patch); err != nil {
				return mcpToolError(err.Error())
			}
		}
		if archived, ok := args["archived"].(bool); ok {
			_ = s.Store.ArchiveIssue(ctx, x.ID, archived)
		}
		full, err := s.Store.IssueByID(ctx, x.ID)
		if err != nil {
			return mcpToolError(err.Error())
		}
		s.dispatch(r, &acc.Project, full, "issue.updated", u, nil)
		return mcpResult(map[string]any{"issue": mcpIssueSummary(*full)}, false)
	case "search", "search_issues":
		q := mcpArgString(args, "query", "q", "search")
		if q == "" {
			return mcpToolError("query is required")
		}
		projectIDs := []int{}
		if pk := mcpArgString(args, "projectKey", "project"); pk != "" {
			acc, err := s.mcpProjectByRef(r, u, pk, true)
			if err != nil {
				return mcpToolError(err.Error())
			}
			projectIDs = append(projectIDs, acc.Project.ID)
		} else {
			for _, acc := range s.mcpAccessibleProjects(r, u) {
				if acc.Project.MCPEnabled && acc.Team.MCPEnabled {
					projectIDs = append(projectIDs, acc.Project.ID)
				}
			}
		}
		if len(projectIDs) == 0 {
			return mcpResult(map[string]any{"issues": []any{}, "count": 0}, false)
		}
		limit, _ := mcpArgInt(args, "limit")
		if limit <= 0 || limit > 100 {
			limit = 25
		}
		issues, err := s.Store.SearchIssues(ctx, projectIDs, q, limit)
		if err != nil {
			return mcpToolError(err.Error())
		}
		items := make([]map[string]any, 0, len(issues))
		for _, x := range issues {
			items = append(items, mcpIssueSummary(x))
		}
		return mcpResult(map[string]any{"issues": items, "count": len(items)}, false)
	case "add_comment":
		x, acc, err := s.mcpIssueByArg(r, u, args)
		if err != nil {
			return mcpToolError(err.Error())
		}
		body := mcpArgString(args, "body", "text")
		if body == "" {
			return mcpToolError("body is required")
		}
		act, err := s.Store.AddComment(ctx, &x.ID, nil, u, body, nil)
		if err != nil {
			return mcpToolError(err.Error())
		}
		s.dispatch(r, &acc.Project, x, "comment.created", u, map[string]any{"comment": act})
		return mcpResult(map[string]any{"comment": act, "issue": mcpIssueSummary(*x)}, false)
	default:
		return mcpToolError("Unknown tool: " + name)
	}
}

// ---------------- OAuth / discovery metadata ----------------

func (s *Server) mcpOAuthMetadata(w http.ResponseWriter, r *http.Request) error {
	base := s.mcpPublicBase()
	return s.ok(w, map[string]any{
		"issuer":                                base,
		"authorization_endpoint":                base + "/api/auth/oauth2/authorize",
		"token_endpoint":                        base + "/api/auth/oauth2/token",
		"registration_endpoint":                 base + "/api/auth/oauth2/register",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none", "client_secret_post", "client_secret_basic"},
		"scopes_supported":                      []string{"openid", "profile", "email", "offline_access", "mcp"},
		"subject_types_supported":               []string{"public"},
	})
}

func (s *Server) mcpOIDCMetadata(w http.ResponseWriter, r *http.Request) error {
	base := s.mcpPublicBase()
	return s.ok(w, map[string]any{
		"issuer":                                base,
		"authorization_endpoint":                base + "/api/auth/oauth2/authorize",
		"token_endpoint":                        base + "/api/auth/oauth2/token",
		"registration_endpoint":                 base + "/api/auth/oauth2/register",
		"userinfo_endpoint":                     base + "/me",
		"jwks_uri":                              base + "/api/auth/jwks",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"scopes_supported":                      []string{"openid", "profile", "email", "offline_access", "mcp"},
	})
}

func (s *Server) mcpProtectedResource(w http.ResponseWriter, r *http.Request) error {
	base := s.mcpPublicBase()
	return s.ok(w, map[string]any{
		"resource":                 base + "/mcp",
		"authorization_servers":    []string{base},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         []string{"mcp", "openid", "profile", "email"},
		"resource_name":            "Itsaplan MCP",
	})
}

// Keep context import used for future tool helpers.
var _ = context.Background
