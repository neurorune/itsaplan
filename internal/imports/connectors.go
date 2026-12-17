// Package imports contains minimal HTTP connectors for the Plane, Linear and
// Trello import sources shared by the API (connection tests/previews) and the
// worker (issue import jobs).
package imports

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/security"
)

// IssueData is the normalized issue payload produced by every connector.
type IssueData struct {
	SourceID    string
	Identifier  string
	Title       string
	Description string
	State       string
	Priority    string
	Labels      []string
	DueDate     *time.Time
}

func safeHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 20 * time.Second,
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           security.NewSafeDialer(nil, false),
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          10,
			IdleConnTimeout:       30 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 15 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 4 {
				return errors.New("too many redirects")
			}
			_, _, err := security.ValidateOutboundURL(req.Context(), req.URL.String(), security.OutboundOptions{AllowHTTP: true})
			return err
		},
	}
}

var httpClient = safeHTTPClient()

func readJSON(ctx context.Context, method, endpoint string, headers map[string]string, body any, out any) error {
	_, _, err := security.ValidateOutboundURL(ctx, endpoint, security.OutboundOptions{AllowHTTP: true})
	if err != nil {
		return fmt.Errorf("blocked URL: %w", err)
	}
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "itsaplan-imports/1")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return fmt.Errorf("source returned HTTP %d: %s", res.StatusCode, msg)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("invalid source response: %w", err)
		}
	}
	return nil
}

// NormalizeBaseURL validates and returns an origin without a trailing slash.
func NormalizeBaseURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("baseUrl must be a valid http(s) URL")
	}
	return strings.TrimRight(u.Scheme+"://"+u.Host+u.Path, "/"), nil
}

func stateCategory(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "completed", "done", "complete":
		return "completed"
	case "canceled", "cancelled":
		return "canceled"
	case "started", "in_progress", "in progress", "doing", "review":
		return "started"
	case "unstarted", "todo", "to do", "open", "next":
		return "unstarted"
	default:
		return "backlog"
	}
}

func listFromAny(raw json.RawMessage) []map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var arr []map[string]any
	if json.Unmarshal(raw, &arr) == nil {
		return arr
	}
	var wrap struct {
		Results []map[string]any `json:"results"`
		Nodes   []map[string]any `json:"nodes"`
		Data    []map[string]any `json:"data"`
	}
	if json.Unmarshal(raw, &wrap) == nil {
		if len(wrap.Results) > 0 {
			return wrap.Results
		}
		if len(wrap.Nodes) > 0 {
			return wrap.Nodes
		}
		if len(wrap.Data) > 0 {
			return wrap.Data
		}
	}
	return nil
}

func strField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			switch t := v.(type) {
			case string:
				if t != "" {
					return t
				}
			case float64:
				return fmt.Sprintf("%.0f", t)
			}
		}
	}
	return ""
}

func dateField(m map[string]any, keys ...string) *time.Time {
	for _, k := range keys {
		if s := strField(m, k); len(s) >= 10 {
			if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
				return &t
			}
		}
	}
	return nil
}

// ---------------- Plane ----------------

func PlaneTestConnection(ctx context.Context, baseURL, workspaceSlug, apiToken string) ([]map[string]any, error) {
	base, err := NormalizeBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(workspaceSlug) == "" || strings.TrimSpace(apiToken) == "" {
		return nil, errors.New("workspaceSlug and apiToken are required")
	}
	endpoint := base + "/api/v1/workspaces/" + url.PathEscape(workspaceSlug) + "/projects/"
	var raw json.RawMessage
	if err := readJSON(ctx, http.MethodGet, endpoint, map[string]string{"X-API-Key": apiToken}, nil, &raw); err != nil {
		return nil, err
	}
	projects := listFromAny(raw)
	out := make([]map[string]any, 0, len(projects))
	for _, p := range projects {
		out = append(out, map[string]any{
			"id":         strField(p, "id"),
			"name":       strField(p, "name"),
			"identifier": strField(p, "identifier", "key"),
		})
	}
	return out, nil
}

func PlanePreviewStates(ctx context.Context, baseURL, workspaceSlug, apiToken, projectID string) ([]map[string]any, error) {
	base, err := NormalizeBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	if projectID == "" {
		return nil, errors.New("planeProjectId is required")
	}
	endpoint := base + "/api/v1/workspaces/" + url.PathEscape(workspaceSlug) + "/projects/" +
		url.PathEscape(projectID) + "/states/"
	var raw json.RawMessage
	if err := readJSON(ctx, http.MethodGet, endpoint, map[string]string{"X-API-Key": apiToken}, nil, &raw); err != nil {
		return nil, err
	}
	states := listFromAny(raw)
	out := make([]map[string]any, 0, len(states))
	for _, s := range states {
		out = append(out, map[string]any{
			"id":       strField(s, "id"),
			"name":     strField(s, "name"),
			"category": stateCategory(strField(s, "group", "category", "type")),
		})
	}
	return out, nil
}

func PlaneFetchIssues(ctx context.Context, baseURL, workspaceSlug, apiToken, projectID string) ([]IssueData, error) {
	base, err := NormalizeBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	endpoint := base + "/api/v1/workspaces/" + url.PathEscape(workspaceSlug) + "/projects/" +
		url.PathEscape(projectID) + "/issues/?per_page=100"
	var raw json.RawMessage
	if err := readJSON(ctx, http.MethodGet, endpoint, map[string]string{"X-API-Key": apiToken}, nil, &raw); err != nil {
		return nil, err
	}
	issues := listFromAny(raw)
	out := make([]IssueData, 0, len(issues))
	for _, it := range issues {
		seq := strField(it, "sequence_id")
		id := strField(it, "id")
		identifier := strField(it, "identifier")
		if identifier == "" && seq != "" {
			identifier = seq
		}
		state := ""
		switch v := it["state"].(type) {
		case string:
			state = v
		case map[string]any:
			state = strField(v, "name", "id")
		}
		var labels []string
		if arr, ok := it["labels"].([]any); ok {
			for _, l := range arr {
				switch v := l.(type) {
				case string:
					labels = append(labels, v)
				case map[string]any:
					if name := strField(v, "name"); name != "" {
						labels = append(labels, name)
					}
				}
			}
		}
		out = append(out, IssueData{
			SourceID:    id,
			Identifier:  identifier,
			Title:       strField(it, "name", "title"),
			Description: strField(it, "description_stripped", "description", "description_html"),
			State:       state,
			Priority:    strField(it, "priority"),
			Labels:      labels,
			DueDate:     dateField(it, "target_date", "due_date"),
		})
	}
	return out, nil
}

// ---------------- Linear ----------------

const linearGraphQL = "https://api.linear.app/graphql"

func linearQuery(ctx context.Context, apiToken, query string, variables map[string]any, out any) error {
	if strings.TrimSpace(apiToken) == "" {
		return errors.New("apiToken is required")
	}
	payload := map[string]any{"query": query}
	if variables != nil {
		payload["variables"] = variables
	}
	var resp struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := readJSON(ctx, http.MethodPost, linearGraphQL, map[string]string{"Authorization": apiToken}, payload, &resp); err != nil {
		return err
	}
	if len(resp.Errors) > 0 {
		return fmt.Errorf("Linear API error: %s", resp.Errors[0].Message)
	}
	if out != nil {
		if err := json.Unmarshal(resp.Data, out); err != nil {
			return fmt.Errorf("invalid Linear response: %w", err)
		}
	}
	return nil
}

func LinearTestConnection(ctx context.Context, apiToken string) ([]map[string]any, error) {
	const q = `query { teams { nodes { id key name projects { nodes { id name } } } } }`
	var data struct {
		Teams struct {
			Nodes []struct {
				ID       string `json:"id"`
				Key      string `json:"key"`
				Name     string `json:"name"`
				Projects struct {
					Nodes []struct {
						ID   string `json:"id"`
						Name string `json:"name"`
					} `json:"nodes"`
				} `json:"projects"`
			} `json:"nodes"`
		} `json:"teams"`
	}
	if err := linearQuery(ctx, apiToken, q, nil, &data); err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(data.Teams.Nodes))
	for _, t := range data.Teams.Nodes {
		projects := make([]map[string]any, 0, len(t.Projects.Nodes))
		for _, p := range t.Projects.Nodes {
			projects = append(projects, map[string]any{"id": p.ID, "name": p.Name})
		}
		out = append(out, map[string]any{"id": t.ID, "key": t.Key, "name": t.Name, "projects": projects})
	}
	return out, nil
}

func LinearPreviewStates(ctx context.Context, apiToken, teamID string) ([]map[string]any, error) {
	const q = `query($teamId: String!) { team(id: $teamId) { states { nodes { id name type } } } }`
	var data struct {
		Team struct {
			States struct {
				Nodes []struct {
					ID   string `json:"id"`
					Name string `json:"name"`
					Type string `json:"type"`
				} `json:"nodes"`
			} `json:"states"`
		} `json:"team"`
	}
	if err := linearQuery(ctx, apiToken, q, map[string]any{"teamId": teamID}, &data); err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(data.Team.States.Nodes))
	for _, s := range data.Team.States.Nodes {
		out = append(out, map[string]any{"id": s.ID, "name": s.Name, "category": stateCategory(s.Type)})
	}
	return out, nil
}

func LinearFetchIssues(ctx context.Context, apiToken, teamID, projectFilter, projectID string) ([]IssueData, error) {
	const q = `query($teamId: String!, $projectId: String, $mode: String!) {
		team(id: $teamId) {
			issues(first: 100, includeArchived: true, filter: { project: { id: { eq: $projectId } } }) {
				nodes { id identifier title description priority dueDate state { name type } labels { nodes { name } } }
			}
		}
	}`
	// Two queries keep the GraphQL filter shape valid for both modes.
	query := `query($teamId: String!) {
		team(id: $teamId) {
			issues(first: 100, includeArchived: true) {
				nodes { id identifier title description priority dueDate state { name type } labels { nodes { name } } }
			}
		}
	}`
	vars := map[string]any{"teamId": teamID}
	if projectFilter == "project" && projectID != "" {
		query = `query($teamId: String!, $projectId: String!) {
			team(id: $teamId) {
				issues(first: 100, includeArchived: true, filter: { project: { id: { eq: $projectId } } }) {
					nodes { id identifier title description priority dueDate state { name type } labels { nodes { name } } }
				}
			}
		}`
		vars["projectId"] = projectID
	} else if projectFilter == "none" {
		query = `query($teamId: String!) {
			team(id: $teamId) {
				issues(first: 100, includeArchived: true, filter: { project: { null: true } }) {
					nodes { id identifier title description priority dueDate state { name type } labels { nodes { name } } }
				}
			}
		}`
	}
	_ = q
	var data struct {
		Team struct {
			Issues struct {
				Nodes []struct {
					ID          string `json:"id"`
					Identifier  string `json:"identifier"`
					Title       string `json:"title"`
					Description string `json:"description"`
					Priority    any    `json:"priority"`
					DueDate     string `json:"dueDate"`
					State       struct {
						Name string `json:"name"`
						Type string `json:"type"`
					} `json:"state"`
					Labels struct {
						Nodes []struct {
							Name string `json:"name"`
						} `json:"nodes"`
					} `json:"labels"`
				} `json:"nodes"`
			} `json:"issues"`
		} `json:"team"`
	}
	if err := linearQuery(ctx, apiToken, query, vars, &data); err != nil {
		return nil, err
	}
	out := make([]IssueData, 0, len(data.Team.Issues.Nodes))
	for _, it := range data.Team.Issues.Nodes {
		labels := make([]string, 0, len(it.Labels.Nodes))
		for _, l := range it.Labels.Nodes {
			labels = append(labels, l.Name)
		}
		priority := ""
		switch v := it.Priority.(type) {
		case string:
			priority = v
		case float64:
			switch int(v) {
			case 1:
				priority = "urgent"
			case 2:
				priority = "high"
			case 3:
				priority = "medium"
			case 4:
				priority = "low"
			}
		}
		var due *time.Time
		if len(it.DueDate) >= 10 {
			if t, err := time.Parse("2006-01-02", it.DueDate[:10]); err == nil {
				due = &t
			}
		}
		out = append(out, IssueData{
			SourceID: it.ID, Identifier: it.Identifier, Title: it.Title,
			Description: it.Description, State: firstNonEmpty(it.State.Name, it.State.Type),
			Priority: priority, Labels: labels, DueDate: due,
		})
	}
	return out, nil
}

// ---------------- Trello ----------------

func trelloGet(ctx context.Context, path, apiKey, apiToken string, out any) error {
	if strings.TrimSpace(apiKey) == "" || strings.TrimSpace(apiToken) == "" {
		return errors.New("apiKey and apiToken are required")
	}
	u := "https://api.trello.com/1" + path
	sep := "?"
	if strings.Contains(u, "?") {
		sep = "&"
	}
	endpoint := u + sep + "key=" + url.QueryEscape(apiKey) + "&token=" + url.QueryEscape(apiToken)
	// The endpoint is fixed to Trello's host; validation still runs through the
	// shared SSRF helper.
	return readJSON(ctx, http.MethodGet, endpoint, nil, nil, out)
}

func TrelloTestConnection(ctx context.Context, apiKey, apiToken string) ([]map[string]any, error) {
	var boards []struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Closed bool   `json:"closed"`
	}
	if err := trelloGet(ctx, "/members/me/boards?fields=id,name,closed", apiKey, apiToken, &boards); err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(boards))
	for _, b := range boards {
		out = append(out, map[string]any{"id": b.ID, "name": b.Name, "closed": b.Closed})
	}
	return out, nil
}

func TrelloPreview(ctx context.Context, apiKey, apiToken, boardID string) ([]map[string]any, []map[string]any, error) {
	var lists []struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Closed bool   `json:"closed"`
	}
	if err := trelloGet(ctx, "/boards/"+url.PathEscape(boardID)+"/lists?fields=id,name,closed", apiKey, apiToken, &lists); err != nil {
		return nil, nil, err
	}
	states := make([]map[string]any, 0, len(lists))
	for _, l := range lists {
		states = append(states, map[string]any{"id": l.ID, "name": l.Name, "category": stateCategory(l.Name)})
	}
	var members []struct {
		ID       string `json:"id"`
		FullName string `json:"fullName"`
		Username string `json:"username"`
	}
	if err := trelloGet(ctx, "/boards/"+url.PathEscape(boardID)+"/members?fields=id,fullName,username", apiKey, apiToken, &members); err != nil {
		return nil, nil, err
	}
	outMembers := make([]map[string]any, 0, len(members))
	for _, m := range members {
		outMembers = append(outMembers, map[string]any{"id": m.ID, "fullName": m.FullName, "username": m.Username})
	}
	return states, outMembers, nil
}

func TrelloFetchIssues(ctx context.Context, apiKey, apiToken, boardID string) ([]IssueData, error) {
	var lists []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := trelloGet(ctx, "/boards/"+url.PathEscape(boardID)+"/lists?fields=id,name", apiKey, apiToken, &lists); err != nil {
		return nil, err
	}
	listNames := map[string]string{}
	for _, l := range lists {
		listNames[l.ID] = l.Name
	}
	var cards []struct {
		ID       string `json:"id"`
		IDShort  int    `json:"idShort"`
		Name     string `json:"name"`
		Desc     string `json:"desc"`
		Closed   bool   `json:"closed"`
		IDList   string `json:"idList"`
		Due      string `json:"due"`
		ShortURL string `json:"shortUrl"`
		Labels   []struct {
			Name  string `json:"name"`
			Color string `json:"color"`
		} `json:"labels"`
	}
	if err := trelloGet(ctx, "/boards/"+url.PathEscape(boardID)+"/cards?fields=id,idShort,name,desc,closed,idList,due,shortUrl&labels=true", apiKey, apiToken, &cards); err != nil {
		return nil, err
	}
	out := make([]IssueData, 0, len(cards))
	for _, c := range cards {
		labels := make([]string, 0, len(c.Labels))
		for _, l := range c.Labels {
			if l.Name != "" {
				labels = append(labels, l.Name)
			}
		}
		var due *time.Time
		if len(c.Due) >= 10 {
			if t, err := time.Parse("2006-01-02", c.Due[:10]); err == nil {
				due = &t
			}
		}
		state := listNames[c.IDList]
		if state == "" {
			state = stateCategory(listNames[c.IDList])
		}
		out = append(out, IssueData{
			SourceID: c.ID, Identifier: fmt.Sprintf("%d", c.IDShort),
			Title: c.Name, Description: c.Desc, State: state, Labels: labels, DueDate: due,
		})
	}
	return out, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
