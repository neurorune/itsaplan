package api

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/auth"
	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

func authUser(r *http.Request) *store.User { return auth.UserFrom(r.Context()) }

func tokenURL(n int) string { return security.Token(n) }

// trustedRedirect returns raw when it is a relative path or an absolute URL on
// one of the instance's trusted origins, and fallback otherwise. Auth callbacks
// come from the query string, so they must never be redirected to as-is.
func (s *Server) trustedRedirect(raw, fallback string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fallback
	}
	if u.Scheme == "" && u.Host == "" {
		if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
			return raw
		}
		return fallback
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fallback
	}
	for _, origin := range s.Cfg.TrustedOrigins() {
		allowed, err := url.Parse(origin)
		if err != nil || allowed.Host == "" {
			continue
		}
		if strings.EqualFold(u.Host, allowed.Host) && strings.EqualFold(u.Scheme, allowed.Scheme) {
			return raw
		}
	}
	return fallback
}

func decodeBase64(s string) ([]byte, error) {
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.URLEncoding.DecodeString(s)
}

// importFromURL downloads a remote file into storage. The URL is user-supplied,
// so it is checked against the SSRF policy before any request, and every
// connection (redirects included) goes through the safe dialer.
func (s *Server) importFromURL(r *http.Request, issueID int, rawURL, filename string) (*store.Attachment, error) {
	opts := security.OutboundOptions{AllowHTTP: true, AllowedHosts: s.Cfg.SSRFAllowedHosts}
	u, _, err := security.ValidateOutboundURL(r.Context(), rawURL, opts)
	if err != nil {
		return nil, badRequest("That URL is not allowed")
	}
	client := &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{DialContext: security.NewSafeDialer(s.Cfg.SSRFAllowedHosts, false)},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			_, _, err := security.ValidateOutboundURL(req.Context(), req.URL.String(), opts)
			return err
		},
	}
	resp, err := client.Get(u.String())
	if err != nil {
		return nil, badRequest("Could not download that file: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, badRequest("Download failed with status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAttachment))
	if err != nil {
		return nil, err
	}
	if filename == "" {
		filename = filenameFromURL(rawURL)
	}
	key, size, err := s.Storage.Save(strings.NewReader(string(body)), filename)
	if err != nil {
		return nil, err
	}
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = guessContentType(filename)
	}
	return s.Store.CreateAttachment(r.Context(), issueID, key, filename, ct, size, rawURL)
}

func filenameFromURL(raw string) string {
	if i := strings.IndexByte(raw, '?'); i >= 0 {
		raw = raw[:i]
	}
	parts := strings.Split(raw, "/")
	name := parts[len(parts)-1]
	if name == "" {
		name = "attachment"
	}
	if len(name) > 120 {
		name = name[len(name)-120:]
	}
	return name
}

// triggerAgents queues runs for agents that react to this event.
func (s *Server) triggerAgents(r *http.Request, p *store.Project, x *store.IssueWithMeta, _ *store.Team, actor *store.User, event string) {
	ctx := r.Context()
	team, err := s.Store.TeamByID(ctx, p.TeamID)
	if err != nil {
		return
	}
	agents, err := s.Store.Agents(ctx, team.ID)
	if err != nil {
		return
	}
	for _, a := range agents {
		should := false
		trigger := event
		if event == "mention" {
			if a.TriggerOnMention {
				body, _ := s.Store.IssueFeed(ctx, x.ID, 1)
				_ = body
				should = true
				trigger = "mention"
			}
		}
		if event == "issue.created" && a.TriggerOnAssign && x.AssigneeUserID != nil && *x.AssigneeUserID == a.UserID {
			should = true
			trigger = "assigned"
		}
		if event == "issue.updated" && a.TriggerOnAssign && x.AssigneeUserID != nil && *x.AssigneeUserID == a.UserID {
			should = true
			trigger = "assigned"
		}
		if !should || x.AssigneeUserID != nil && *x.AssigneeUserID == a.UserID && a.UserID == actor.ID {
			continue
		}
		prompt := fmt.Sprintf("You were triggered (%s) on %s: %s", trigger, x.Key, x.Title)
		run := &store.AgentRun{AgentID: a.ID, ProjectID: p.ID, IssueID: &x.ID, Trigger: trigger, Prompt: prompt, RequestedBy: &actor.ID}
		_ = s.Store.EnqueueRun(ctx, run)
	}
}
