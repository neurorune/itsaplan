package api

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

// ---------------- webhook API v2 ----------------

var upstreamWebhookEvents = []struct {
	Event  string
	Group  string
	Action string
	Type   string
}{
	{"issue.created", "issue", "create", "Issue"},
	{"issue.updated", "issue", "update", "Issue"},
	{"issue.deleted", "issue", "remove", "Issue"},
	{"issue.assigned", "issue", "update", "Issue"},
	{"issue.state_changed", "issue", "update", "Issue"},
	{"issue.label_changed", "issue", "update", "Issue"},
	{"issue.link_changed", "issue", "update", "Issue"},
	{"comment.created", "comment", "create", "Comment"},
	{"comment.updated", "comment", "update", "Comment"},
	{"comment.deleted", "comment", "remove", "Comment"},
	{"agent_run.finished", "agent_run", "update", "AgentRun"},
}

var legacyWebhookEvents = []string{
	"issue.comment", "run.completed", "document.created", "*",
}

func webhookEventTypesData() []map[string]any {
	out := make([]map[string]any, 0, len(upstreamWebhookEvents))
	for _, d := range upstreamWebhookEvents {
		data := map[string]any{
			"id": 1, "projectId": 1, "title": "Example",
		}
		switch d.Group {
		case "issue":
			data = map[string]any{
				"id": 4821, "projectId": 7, "sequenceNumber": 142, "identifier": "WEB-142",
				"title": "Checkout fails on Safari 17", "description": "Example issue",
				"priority": "high", "columnId": 28, "assigneeUserId": nil,
				"createdAt": "2026-01-14T16:02:11Z", "updatedAt": "2026-01-15T10:24:07Z",
				"url":    "https://example.test/web/issue/WEB-142",
				"state":  map[string]any{"id": 28, "name": "Todo", "type": "unstarted"},
				"labels": []any{},
			}
		case "comment":
			data = map[string]any{
				"id": 90312, "issueId": 4821, "kind": "comment", "body": "Reproduced on 17.2.",
				"createdAt": "2026-01-15T10:24:07Z",
			}
		case "agent_run":
			data = map[string]any{
				"id": 5530, "status": "success", "trigger": "delegation",
				"projectId": 7, "issueId": 4821, "createdAt": "2026-01-15T10:20:02Z",
				"finishedAt": "2026-01-15T10:24:07Z",
			}
		}
		example := map[string]any{
			"action": d.Action, "type": d.Type, "event": d.Event,
			"actor":            map[string]any{"type": "human", "id": "user-1", "name": "Maya Chen"},
			"createdAt":        "2026-01-15T10:24:07.512Z",
			"data":             data,
			"webhookTimestamp": 1768472647512,
			"webhookId":        1,
		}
		out = append(out, map[string]any{"event": d.Event, "group": d.Group, "example": example})
	}
	return out
}

func webhookKnownEvents() map[string]bool {
	known := map[string]bool{}
	for _, d := range upstreamWebhookEvents {
		known[d.Event] = true
	}
	for _, e := range legacyWebhookEvents {
		known[e] = true
	}
	return known
}

func validateWebhookEvents(events []string, kept []string) error {
	if len(events) == 0 {
		return errors.New("Select at least one event")
	}
	known := webhookKnownEvents()
	for _, k := range kept {
		known[k] = true
	}
	for _, ev := range events {
		if !known[ev] {
			return errors.New("Unknown webhook event: " + ev)
		}
	}
	return nil
}

func webhookDTO(wb *store.Webhook) map[string]any {
	events := wb.Events
	if events == nil {
		events = []string{}
	}
	return map[string]any{
		"id": wb.ID, "projectId": wb.ProjectID, "url": wb.URL, "events": events,
		"isActive": wb.IsActive, "createdAt": wb.CreatedAt,
	}
}

func (s *Server) webhookEventTypesV2(w http.ResponseWriter, r *http.Request) error {
	if _, _, _, err := s.project(r, r.PathValue("projectRef")); err != nil {
		return err
	}
	return s.ok(w, webhookEventTypesData())
}

func (s *Server) listWebhooksV2(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	items, err := s.Store.Webhooks(r.Context(), p.ID)
	if err != nil {
		return err
	}
	out := make([]map[string]any, 0, len(items))
	for i := range items {
		out = append(out, webhookDTO(&items[i]))
	}
	return s.ok(w, out)
}

func (s *Server) createWebhookV2(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can add webhooks")
	}
	var in struct {
		URL      string   `json:"url"`
		Events   []string `json:"events"`
		Secret   string   `json:"secret"`
		IsActive *bool    `json:"isActive"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	validated, err := validateOutboundHTTPURL(r.Context(), in.URL, false, false)
	if err != nil {
		return badRequest("Enter a valid webhook URL: %s", err.Error())
	}
	if err := validateWebhookEvents(in.Events, nil); err != nil {
		return badRequest("%s", err.Error())
	}
	secret := strings.TrimSpace(in.Secret)
	if secret == "" {
		secret = "whsec_" + security.Token(24)
	}
	wb := &store.Webhook{ProjectID: p.ID, URL: validated, Secret: secret, Events: in.Events, IsActive: true}
	if in.IsActive != nil {
		wb.IsActive = *in.IsActive
	}
	if err := s.Store.CreateWebhook(r.Context(), wb); err != nil {
		return err
	}
	out := webhookDTO(wb)
	out["secret"] = wb.Secret
	return s.created(w, out)
}

func (s *Server) webhookProjectV2(r *http.Request, manage bool) (*store.Webhook, *store.Project, error) {
	wb, _, err := s.webhookProject(r)
	if err != nil {
		return nil, nil, err
	}
	p, team, ws, err := s.projectByID(r, wb.ProjectID)
	if err != nil {
		return nil, nil, notFound("Webhook not found")
	}
	u, _ := s.requireUser(r)
	if manage {
		if !s.canManageProject(r, u, p) {
			return nil, nil, forbidden("Only project admins can change webhooks")
		}
	} else if !s.canAccessProject(r, u, p, team, ws) {
		return nil, nil, notFound("Webhook not found")
	}
	return wb, p, nil
}

func (s *Server) webhookDeliveriesV2(w http.ResponseWriter, r *http.Request) error {
	wb, _, err := s.webhookProjectV2(r, false)
	if err != nil {
		return err
	}
	var before *int
	if v := r.URL.Query().Get("before"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			before = &n
		}
	}
	items, next, err := s.Store.WebhookDeliveriesPage(r.Context(), wb.ID, before, queryInt(r, "limit", 25))
	if err != nil {
		return err
	}
	var cursor any
	if next != nil {
		cursor = *next
	}
	return s.ok(w, map[string]any{"items": items, "nextCursor": cursor})
}

func (s *Server) updateWebhookV2(w http.ResponseWriter, r *http.Request) error {
	wb, _, err := s.webhookProjectV2(r, true)
	if err != nil {
		return err
	}
	var in struct {
		URL      *string   `json:"url"`
		Events   *[]string `json:"events"`
		IsActive *bool     `json:"isActive"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.URL != nil {
		validated, err := validateOutboundHTTPURL(r.Context(), *in.URL, false, false)
		if err != nil {
			return badRequest("Enter a valid webhook URL: %s", err.Error())
		}
		wb.URL = validated
	}
	if in.Events != nil {
		if err := validateWebhookEvents(*in.Events, wb.Events); err != nil {
			return badRequest("%s", err.Error())
		}
		wb.Events = *in.Events
	}
	if in.IsActive != nil {
		wb.IsActive = *in.IsActive
	}
	if err := s.Store.UpdateWebhook(r.Context(), wb); err != nil {
		return err
	}
	if in.IsActive != nil && *in.IsActive {
		_ = s.Store.ResetWebhookFailures(r.Context(), wb.ID)
	}
	return s.ok(w, webhookDTO(wb))
}

func (s *Server) deleteWebhookV2(w http.ResponseWriter, r *http.Request) error {
	wb, _, err := s.webhookProjectV2(r, true)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteWebhook(r.Context(), wb.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) rotateWebhookSecretV2(w http.ResponseWriter, r *http.Request) error {
	wb, _, err := s.webhookProjectV2(r, true)
	if err != nil {
		return err
	}
	wb.Secret = "whsec_" + security.Token(24)
	if err := s.Store.UpdateWebhook(r.Context(), wb); err != nil {
		return err
	}
	out := webhookDTO(wb)
	out["secret"] = wb.Secret
	return s.ok(w, out)
}

func (s *Server) webhookSecretV2(w http.ResponseWriter, r *http.Request) error {
	wb, _, err := s.webhookProjectV2(r, true)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "private, no-store")
	return s.ok(w, map[string]any{"secret": wb.Secret})
}

// ---------------- inbound git webhooks ----------------

func gitHeader(r *http.Request, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(r.Header.Get(k)); v != "" {
			return v
		}
	}
	return ""
}

func detectGitProvider(r *http.Request) string {
	switch {
	case gitHeader(r, "X-Gitlab-Token", "X-Gitlab-Event") != "":
		return "gitlab"
	case gitHeader(r, "X-Gitea-Event", "X-Gitea-Signature", "X-Gitea-Delivery") != "":
		return "gitea"
	case gitHeader(r, "X-Forgejo-Event", "X-Forgejo-Signature", "X-Forgejo-Delivery") != "":
		return "forgejo"
	case gitHeader(r, "X-GitHub-Event", "X-GitHub-Delivery", "X-Hub-Signature-256", "X-Hub-Signature") != "":
		return "github"
	case gitHeader(r, "X-Itsaplan-Signature", "X-Itsaplan-Event", "X-Signature") != "":
		return "git"
	}
	return ""
}

func hmacHex(secret string, body []byte, sha1Mode bool) string {
	if sha1Mode {
		m := hmac.New(sha1.New, []byte(secret))
		m.Write(body)
		return hex.EncodeToString(m.Sum(nil))
	}
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

func verifyHexMAC(secret string, body []byte, header string, sha1Mode bool) bool {
	sig := strings.TrimSpace(header)
	if sig == "" {
		return false
	}
	if i := strings.IndexByte(sig, '='); i >= 0 {
		sig = sig[i+1:]
	}
	expected := hmacHex(secret, body, sha1Mode)
	return subtle.ConstantTimeCompare([]byte(strings.ToLower(sig)), []byte(expected)) == 1
}

func verifyGitWebhookSignature(provider, secret string, body []byte, r *http.Request) bool {
	switch provider {
	case "gitlab":
		token := strings.TrimSpace(r.Header.Get("X-Gitlab-Token"))
		return token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(secret)) == 1
	case "github":
		if h := r.Header.Get("X-Hub-Signature-256"); h != "" {
			return verifyHexMAC(secret, body, h, false)
		}
		if h := r.Header.Get("X-Hub-Signature"); h != "" {
			return verifyHexMAC(secret, body, h, true)
		}
		return false
	case "gitea":
		if h := gitHeader(r, "X-Gitea-Signature", "X-Hub-Signature-256"); h != "" {
			return verifyHexMAC(secret, body, h, false)
		}
		return false
	case "forgejo":
		if h := gitHeader(r, "X-Forgejo-Signature", "X-Gitea-Signature", "X-Hub-Signature-256"); h != "" {
			return verifyHexMAC(secret, body, h, false)
		}
		return false
	default:
		header := gitHeader(r, "X-Itsaplan-Signature", "X-Signature", "X-Hub-Signature-256")
		if header == "" {
			return false
		}
		if strings.HasPrefix(header, "t=") {
			ts, _ := security.ParseSignatureHeader(header)
			if ts < 0 {
				return false
			}
			now := time.Now().Unix()
			diff := now - ts
			if diff < 0 {
				diff = -diff
			}
			if diff > 300 {
				return false
			}
			return security.VerifyPayloadSignature(secret, ts, body, header)
		}
		if strings.HasPrefix(strings.TrimSpace(header), "sha256=") || !strings.Contains(header, "=") {
			return verifyHexMAC(secret, body, header, false)
		}
		return verifyHexMAC(secret, body, header, false)
	}
}

func gitDeliveryID(r *http.Request) string {
	return gitHeader(r, "X-GitHub-Delivery", "X-Gitea-Delivery", "X-Forgejo-Delivery",
		"Idempotency-Key", "X-Gitlab-Event-UUID", "X-Request-UUID", "X-Request-Id")
}

func gitEventName(provider string, r *http.Request, payload map[string]any) string {
	switch provider {
	case "gitlab":
		if v := strFromAny(payload["object_kind"]); v != "" {
			return strings.ToLower(v)
		}
		return strings.ToLower(gitHeader(r, "X-Gitlab-Event"))
	case "gitea":
		return strings.ToLower(gitHeader(r, "X-Gitea-Event"))
	case "forgejo":
		return strings.ToLower(gitHeader(r, "X-Forgejo-Event"))
	case "github":
		return strings.ToLower(gitHeader(r, "X-GitHub-Event"))
	default:
		if v := gitHeader(r, "X-Itsaplan-Event"); v != "" {
			return strings.ToLower(v)
		}
		if v := strFromAny(payload["event"]); v != "" {
			return strings.ToLower(v)
		}
		return strings.ToLower(gitHeader(r, "X-GitHub-Event"))
	}
}

func payloadRepo(payload map[string]any) string {
	if repo, ok := payload["repository"].(map[string]any); ok {
		if v := strFromAny(repo["full_name"]); v != "" {
			return v
		}
		if v := strFromAny(repo["path_with_namespace"]); v != "" {
			return v
		}
		if v := strFromAny(repo["name"]); v != "" {
			return v
		}
	}
	if project, ok := payload["project"].(map[string]any); ok {
		if v := strFromAny(project["path_with_namespace"]); v != "" {
			return v
		}
		if v := strFromAny(project["web_url"]); v != "" {
			if u, err := http.NewRequest(http.MethodGet, v, nil); err == nil && u.URL != nil {
				return strings.TrimPrefix(u.URL.Path, "/")
			}
			return v
		}
	}
	return ""
}

func payloadWebURL(payload map[string]any, provider, repo string) string {
	if repoObj, ok := payload["repository"].(map[string]any); ok {
		if v := strFromAny(repoObj["html_url"]); v != "" {
			return v
		}
		if v := strFromAny(repoObj["web_url"]); v != "" {
			return v
		}
	}
	if project, ok := payload["project"].(map[string]any); ok {
		if v := strFromAny(project["web_url"]); v != "" {
			return v
		}
	}
	return "https://" + provider + ".com/" + repo
}

func numberFromAny(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case string:
		n, _ := strconv.Atoi(x)
		return n
	}
	return 0
}

func gitSettingInt(settings map[string]any, key string) int {
	switch v := settings[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		n, _ := strconv.Atoi(v)
		return n
	}
	return 0
}

func gitSettingString(settings map[string]any, key string) string {
	switch v := settings[key].(type) {
	case string:
		return v
	}
	return ""
}

func (s *Server) collectDevLinkIssues(r *http.Request, projectID int, projectKey string, texts ...string) ([]store.IssueWithMeta, error) {
	issues, err := s.Store.ListIssues(r.Context(), store.IssueFilter{ProjectID: projectID, Limit: 5000})
	if err != nil {
		return nil, err
	}
	re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(projectKey) + `-(\d+)\b`)
	seqs := map[int]bool{}
	for _, text := range texts {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			if n, err := strconv.Atoi(m[1]); err == nil {
				seqs[n] = true
			}
		}
	}
	if len(seqs) == 0 {
		return nil, nil
	}
	out := []store.IssueWithMeta{}
	for _, x := range issues {
		if seqs[x.SequenceNumber] {
			out = append(out, x)
		}
	}
	return out, nil
}

func (s *Server) handleGitWebhookPayload(r *http.Request, pid int, projectKey string, provider, event, repo string, settings map[string]any, payload map[string]any) (string, error) {
	webURL := payloadWebURL(payload, provider, repo)
	onMerge := gitSettingInt(settings, "onMergeColumnId")
	onOpen := gitSettingInt(settings, "onOpenColumnId")
	upsertLinks := func(issues []store.IssueWithMeta, link store.GitDevLink) error {
		for _, x := range issues {
			l := link
			l.IssueID = x.ID
			if _, err := s.Store.UpsertGitDevLink(r.Context(), &l); err != nil {
				return err
			}
		}
		return nil
	}
	switch event {
	case "push", "push-tag":
		ref := strFromAny(payload["ref"])
		branch := strings.TrimPrefix(ref, "refs/heads/")
		if branch == "" || strings.HasPrefix(ref, "refs/tags/") {
			return "ignored", nil
		}
		texts := []string{branch}
		if commits, ok := payload["commits"].([]any); ok {
			for _, raw := range commits {
				if c, ok := raw.(map[string]any); ok {
					texts = append(texts, strFromAny(c["message"]), strFromAny(c["title"]))
				}
			}
		}
		issues, err := s.collectDevLinkIssues(r, pid, projectKey, texts...)
		if err != nil {
			return "", err
		}
		if len(issues) == 0 {
			return "ignored", nil
		}
		url := strings.TrimRight(webURL, "/") + "/tree/" + branch
		title := branch
		if commits, ok := payload["commits"].([]any); ok && len(commits) > 0 {
			if c, ok := commits[0].(map[string]any); ok {
				if msg := firstNonEmpty(strFromAny(c["message"]), strFromAny(c["title"])); msg != "" {
					title = strings.SplitN(msg, "\n", 2)[0]
				}
			}
		}
		ext := branch
		link := store.GitDevLink{Provider: provider, Repository: repo, Kind: "branch",
			Title: title, URL: &url, State: "open", SourceBranch: &branch,
			TargetBranch: "", ExternalKey: &ext}
		if err := upsertLinks(issues, link); err != nil {
			return "", err
		}
		return "push", nil
	case "pull_request", "merge_request":
		number := 0
		title, body, state, url, headRef, baseRef, headSHA := "", "", "open", "", "", "", ""
		draft, merged := false, false
		action := ""
		if event == "pull_request" {
			pr, _ := payload["pull_request"].(map[string]any)
			action = strings.ToLower(strFromAny(payload["action"]))
			number = numberFromAny(payload["number"])
			if number == 0 {
				number = numberFromAny(pr["number"])
			}
			title = strFromAny(pr["title"])
			body = strFromAny(pr["body"])
			state = strings.ToLower(strFromAny(pr["state"]))
			url = firstNonEmpty(strFromAny(pr["html_url"]), strFromAny(pr["url"]))
			draft, _ = pr["draft"].(bool)
			merged, _ = pr["merged"].(bool)
			if merged || action == "closed" && strFromAny(pr["merged_at"]) != "" {
				merged = true
			}
			if head, ok := pr["head"].(map[string]any); ok {
				headRef = strFromAny(head["ref"])
				headSHA = strFromAny(head["sha"])
			}
			if base, ok := pr["base"].(map[string]any); ok {
				baseRef = strFromAny(base["ref"])
			}
		} else {
			mr, _ := payload["object_attributes"].(map[string]any)
			action = strings.ToLower(strFromAny(mr["action"]))
			number = numberFromAny(mr["iid"])
			title = strFromAny(mr["title"])
			body = strFromAny(mr["description"])
			state = strings.ToLower(strFromAny(mr["state"]))
			url = strFromAny(mr["url"])
			headRef = strFromAny(mr["source_branch"])
			baseRef = strFromAny(mr["target_branch"])
			draft, _ = mr["draft"].(bool)
			if lc, ok := mr["last_commit"].(map[string]any); ok {
				headSHA = strFromAny(lc["id"])
			}
			if action == "merge" || state == "merged" {
				merged = true
			}
		}
		endState := state
		if merged {
			endState = "merged"
		} else if endState == "" {
			endState = "open"
		}
		if endState == "closed" {
			endState = "closed"
		}
		texts := []string{title, body, headRef}
		issues, err := s.collectDevLinkIssues(r, pid, projectKey, texts...)
		if err != nil {
			return "", err
		}
		if url == "" {
			url = strings.TrimRight(webURL, "/") + "/pull/" + strconv.Itoa(number)
		}
		ext := fmt.Sprintf("%s#%d", repo, number)
		var numPtr *int
		if number > 0 {
			n := number
			numPtr = &n
		}
		link := store.GitDevLink{Provider: provider, Repository: repo, Kind: "pull_request",
			Number: numPtr, Title: title, URL: &url, State: endState, Draft: draft,
			SourceBranch: &headRef, TargetBranch: baseRef, HeadSHA: &headSHA, ExternalKey: &ext}
		if err := upsertLinks(issues, link); err != nil {
			return "", err
		}
		linkedIDs, _ := s.Store.LinkedIssueIDsForGit(r.Context(), pid, provider, repo, number)
		if number > 0 {
			_ = s.Store.UpdateGitLinkStateForRepoNumber(r.Context(), pid, provider, repo, number, endState, title)
		}
		if merged || action == "close" || action == "closed" {
			if onMerge > 0 {
				for _, id := range linkedIDs {
					_ = s.Store.SetIssueColumn(r.Context(), id, onMerge, 0)
				}
				for _, x := range issues {
					_ = s.Store.SetIssueColumn(r.Context(), x.ID, onMerge, 0)
				}
			}
		} else if action == "reopen" || action == "reopened" || action == "open" {
			if onOpen > 0 {
				for _, id := range linkedIDs {
					_ = s.Store.SetIssueColumn(r.Context(), id, onOpen, 0)
				}
				for _, x := range issues {
					_ = s.Store.SetIssueColumn(r.Context(), x.ID, onOpen, 0)
				}
			}
		}
		return "pull_request", nil
	case "issues", "issue":
		var issue map[string]any
		action := ""
		if event == "issues" {
			issue, _ = payload["issue"].(map[string]any)
			action = strings.ToLower(strFromAny(payload["action"]))
			if _, isPR := issue["pull_request"]; isPR {
				return "ignored", nil
			}
		} else {
			issue, _ = payload["object_attributes"].(map[string]any)
			action = strings.ToLower(strFromAny(issue["action"]))
		}
		number := numberFromAny(issue["number"])
		if number == 0 {
			number = numberFromAny(issue["iid"])
		}
		title := strFromAny(issue["title"])
		state := strings.ToLower(strFromAny(issue["state"]))
		url := firstNonEmpty(strFromAny(issue["html_url"]), strFromAny(issue["url"]))
		if number == 0 {
			return "ignored", nil
		}
		linkedIDs, _ := s.Store.LinkedIssueIDsForGit(r.Context(), pid, provider, repo, number)
		issues, _ := s.collectDevLinkIssues(r, pid, projectKey, title, strFromAny(issue["body"]), strFromAny(issue["description"]))
		if len(linkedIDs) == 0 && len(issues) == 0 {
			return "ignored", nil
		}
		if state == "" {
			state = "open"
		}
		_ = s.Store.UpdateGitLinkStateForRepoNumber(r.Context(), pid, provider, repo, number, state, title)
		ext := fmt.Sprintf("%s#%d", repo, number)
		n := number
		link := store.GitDevLink{Provider: provider, Repository: repo, Kind: "issue",
			Number: &n, Title: title, URL: &url, State: state, ExternalKey: &ext}
		for _, x := range issues {
			l := link
			l.IssueID = x.ID
			_, _ = s.Store.UpsertGitDevLink(r.Context(), &l)
		}
		if action == "closed" && onMerge > 0 {
			ids := append(append([]int{}, linkedIDs...), issueIDs(issues)...)
			for _, id := range ids {
				_ = s.Store.SetIssueColumn(r.Context(), id, onMerge, 0)
			}
		} else if action == "reopened" && onOpen > 0 {
			ids := append(append([]int{}, linkedIDs...), issueIDs(issues)...)
			for _, id := range ids {
				_ = s.Store.SetIssueColumn(r.Context(), id, onOpen, 0)
			}
		}
		return "issues", nil
	case "create", "delete":
		refType := strings.ToLower(strFromAny(payload["ref_type"]))
		if refType != "" && refType != "branch" {
			return "ignored", nil
		}
		branch := strFromAny(payload["ref"])
		if branch == "" {
			return "ignored", nil
		}
		issues, err := s.collectDevLinkIssues(r, pid, projectKey, branch)
		if err != nil {
			return "", err
		}
		if len(issues) == 0 {
			return "ignored", nil
		}
		if event == "delete" {
			_ = s.Store.DeleteGitBranchLinks(r.Context(), issueIDs(issues), provider, repo, branch)
			return "branch", nil
		}
		url := strings.TrimRight(webURL, "/") + "/tree/" + branch
		ext := branch
		link := store.GitDevLink{Provider: provider, Repository: repo, Kind: "branch",
			Title: branch, URL: &url, State: "open", SourceBranch: &branch, ExternalKey: &ext}
		for _, x := range issues {
			l := link
			l.IssueID = x.ID
			if _, err := s.Store.UpsertGitDevLink(r.Context(), &l); err != nil {
				return "", err
			}
		}
		return "branch", nil
	default:
		return "ignored", nil
	}
}

func issueIDs(issues []store.IssueWithMeta) []int {
	out := make([]int, 0, len(issues))
	for _, x := range issues {
		out = append(out, x.ID)
	}
	return out
}

func (s *Server) githubWebhookV2(w http.ResponseWriter, r *http.Request) error {
	rawID := strings.TrimSpace(r.PathValue("webhookId"))
	if rawID == "" {
		return notFound("Unknown webhook")
	}
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		return badRequest("Invalid payload")
	}
	var settings map[string]any
	projectID := 0
	if pid, st, err := s.Store.FindProjectByGitWebhookID(r.Context(), rawID); err == nil {
		projectID = pid
		settings = st
	} else if id, convErr := strconv.Atoi(rawID); convErr == nil && id > 0 {
		if wb, werr := s.Store.WebhookByID(r.Context(), id); werr == nil {
			projectID = wb.ProjectID
			settings = map[string]any{"enabled": wb.IsActive, "secret": wb.Secret}
		}
	}
	if projectID == 0 || settings == nil {
		return notFound("Unknown webhook")
	}
	secret := gitSettingString(settings, "secret")
	provider := detectGitProvider(r)
	if provider == "" {
		return badRequest("Unknown provider")
	}
	if strings.TrimSpace(secret) == "" {
		return statusErr(http.StatusUnauthorized, "Webhook secret is not configured")
	}
	if !verifyGitWebhookSignature(provider, secret, rawBody, r) {
		return statusErr(http.StatusUnauthorized, "Invalid signature")
	}
	var payload map[string]any
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return badRequest("Invalid JSON payload")
	}
	repo := payloadRepo(payload)
	if repo != "" {
		_ = s.Store.RecordGitRepositoryEvent(r.Context(), projectID, repo, provider)
	}
	enabled := true
	if v, ok := settings["enabled"].(bool); ok {
		enabled = v
	}
	event := gitEventName(provider, r, payload)
	if !enabled {
		return s.ok(w, map[string]any{"ok": true, "handled": "disabled"})
	}
	deliveryID := gitDeliveryID(r)
	claimed := false
	if deliveryID != "" {
		ok, err := s.Store.ClaimGitDelivery(r.Context(), projectID, deliveryID)
		if err != nil {
			return err
		}
		if !ok {
			return s.ok(w, map[string]any{"ok": true, "handled": "duplicate"})
		}
		claimed = true
	}
	project, err := s.Store.ProjectByID(r.Context(), projectID)
	if err != nil {
		if claimed {
			_ = s.Store.ReleaseGitDelivery(r.Context(), projectID, deliveryID)
		}
		return notFound("Unknown webhook")
	}
	handled, err := s.handleGitWebhookPayload(r, project.ID, project.Key, provider, event, repo, settings, payload)
	if err != nil {
		if claimed {
			_ = s.Store.ReleaseGitDelivery(r.Context(), projectID, deliveryID)
		}
		return err
	}
	return s.ok(w, map[string]any{"ok": true, "handled": handled})
}
