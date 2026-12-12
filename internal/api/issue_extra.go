package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// ---------------- issue timeline + development links ----------------

func (s *Server) issueTimelineItems(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	states, err := s.Store.IssueTimeline(r.Context(), x.ID)
	if err != nil {
		return err
	}
	activities, _ := s.Store.IssueFeed(r.Context(), x.ID, queryInt(r, "limit", 100))
	items := []map[string]any{}
	for _, a := range activities {
		items = append(items, map[string]any{
			"id":        a.ID,
			"kind":      "activity",
			"type":      a.Action,
			"userId":    a.ActorUserID,
			"userName":  a.ActorName,
			"createdAt": a.CreatedAt,
			"payload":   a.Payload,
		})
	}
	for _, st := range states {
		items = append(items, map[string]any{
			"kind":      "state",
			"stateType": st.StateType,
			"columnId":  st.ColumnID,
			"enteredAt": st.EnteredAt,
			"leftAt":    st.LeftAt,
		})
	}
	return s.ok(w, map[string]any{"items": items, "states": states, "activity": activities})
}

type devLink struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	State    string `json:"state"`
	Provider string `json:"provider"`
}

func (s *Server) issueDevLinks(r *http.Request, projectID, issueID int) []devLink {
	setting, err := s.Store.ProjectSetting(r.Context(), projectID, "issue-dev:"+strconv.Itoa(issueID))
	if err != nil || setting == nil {
		return []devLink{}
	}
	raw, err := json.Marshal(setting["links"])
	if err != nil {
		return []devLink{}
	}
	var out []devLink
	if json.Unmarshal(raw, &out) != nil {
		return []devLink{}
	}
	return out
}

func (s *Server) saveIssueDevLinks(r *http.Request, projectID, issueID int, links []devLink) error {
	return s.Store.SetProjectSetting(r.Context(), projectID, "issue-dev:"+strconv.Itoa(issueID),
		map[string]any{"links": links})
}

func (s *Server) issueDevelopment(w http.ResponseWriter, r *http.Request) error {
	x, p, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	links := s.issueDevLinks(r, p.ID, x.ID)
	pullRequests := []devLink{}
	branches := []devLink{}
	for _, l := range links {
		switch l.Kind {
		case "pull_request":
			pullRequests = append(pullRequests, l)
		case "branch":
			branches = append(branches, l)
		}
	}
	return s.ok(w, map[string]any{"links": links, "pullRequests": pullRequests, "branches": branches,
		"commits": []any{}})
}

func (s *Server) linkIssueDevelopment(w http.ResponseWriter, r *http.Request) error {
	x, p, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	var in struct {
		URL      string `json:"url"`
		Title    string `json:"title"`
		Kind     string `json:"kind"`
		Provider string `json:"provider"`
		Number   int    `json:"number"`
		State    string `json:"state"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.URL) == "" && strings.TrimSpace(in.Title) == "" {
		return badRequest("Provide a link or title")
	}
	kind := in.Kind
	if kind == "" {
		kind = "pull_request"
	}
	title := in.Title
	if title == "" && in.Number > 0 {
		title = "#" + strconv.Itoa(in.Number)
	}
	link := devLink{ID: randomToken(8), Kind: kind, Title: title, URL: in.URL,
		State: firstNonEmpty(in.State, "open"), Provider: firstNonEmpty(in.Provider, "github")}
	links := append(s.issueDevLinks(r, p.ID, x.ID), link)
	if err := s.saveIssueDevLinks(r, p.ID, x.ID, links); err != nil {
		return err
	}
	return s.created(w, link)
}

func (s *Server) issueDevRepositories(w http.ResponseWriter, r *http.Request) error {
	_, p, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	repos, err := s.Store.GitRepositories(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, repos)
}

func (s *Server) issueDevBranches(w http.ResponseWriter, r *http.Request) error {
	if _, _, err := s.resolveIssue(r); err != nil {
		return err
	}
	return s.ok(w, []any{})
}

func (s *Server) issueDevPullRequests(w http.ResponseWriter, r *http.Request) error {
	x, p, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	out := []devLink{}
	for _, l := range s.issueDevLinks(r, p.ID, x.ID) {
		if l.Kind == "pull_request" {
			out = append(out, l)
		}
	}
	return s.ok(w, out)
}
