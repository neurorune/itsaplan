package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

// ---------------- outbound HTTP helpers ----------------

func (s *Server) outboundHTTP() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			DialContext:           security.SafeDialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 15 * time.Second,
			IdleConnTimeout:       30 * time.Second,
		},
	}
}

func validateOutboundHTTPURL(ctx context.Context, raw string, publicOnly, requireHTTPS bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("URL is required")
	}
	u, _, err := security.ValidateOutboundURL(ctx, raw, security.OutboundOptions{
		PublicOnly: publicOnly, RequireHTTPS: requireHTTPS, AllowHTTP: !requireHTTPS,
	})
	if err != nil {
		if errors.Is(err, security.ErrURLNotAllowed) || errors.Is(err, security.ErrPrivateAddress) {
			return "", errors.New(err.Error())
		}
		return "", errors.New("URL is not allowed")
	}
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/"), nil
}

func (s *Server) outboundDo(req *http.Request) (int, []byte, error) {
	resp, err := s.outboundHTTP().Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return resp.StatusCode, nil, err
	}
	return resp.StatusCode, body, nil
}

func (s *Server) outboundJSON(ctx context.Context, method, rawURL string, headers map[string]string, body any, out any) (int, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rdr)
	if err != nil {
		return 0, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if body != nil && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", "itsaplan/"+s.Cfg.Version)
	status, raw, err := s.outboundDo(req)
	if err != nil {
		return 0, err
	}
	if out != nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, out)
	}
	return status, nil
}

func (s *Server) outboundForm(ctx context.Context, rawURL string, values url.Values, headers map[string]string, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, strings.NewReader(values.Encode()))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("User-Agent", "itsaplan/"+s.Cfg.Version)
	status, raw, err := s.outboundDo(req)
	if err != nil {
		return 0, err
	}
	if out != nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, out)
	}
	return status, nil
}

func (s *Server) encSecret(v string) string {
	if v == "" || s.Cipher == nil || !s.Cipher.Enabled() {
		return v
	}
	out, err := s.Cipher.Encrypt(v)
	if err != nil {
		return v
	}
	return out
}

func (s *Server) decSecret(v string) string {
	if v == "" || s.Cipher == nil || !s.Cipher.Enabled() {
		return v
	}
	out, err := s.Cipher.Decrypt(v)
	if err != nil {
		return v
	}
	return out
}

// ---------------- git provider API ----------------

type gitProfile struct {
	ID        string
	Login     string
	Name      string
	AvatarURL string
}

func normalizeGitBaseURL(ctx context.Context, provider, raw string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(provider))
	if p == "" {
		p = "github"
	}
	if raw == "" {
		switch p {
		case "gitlab":
			raw = "https://gitlab.com"
		case "gitea":
			raw = "https://gitea.com"
		case "forgejo":
			raw = "https://codeberg.org"
		case "bitbucket":
			raw = "https://bitbucket.org"
		default:
			raw = "https://github.com"
		}
	}
	validated, err := validateOutboundHTTPURL(ctx, raw, false, false)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(validated)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("baseUrl must be a valid http(s) URL")
	}
	return validated, nil
}

func gitAPIBase(provider, baseURL string) string {
	u, err := url.Parse(baseURL)
	host := ""
	if err == nil {
		host = strings.ToLower(u.Hostname())
	}
	switch provider {
	case "github":
		if host == "github.com" || host == "api.github.com" {
			return "https://api.github.com"
		}
		return strings.TrimRight(baseURL, "/") + "/api/v3"
	case "gitlab":
		return strings.TrimRight(baseURL, "/") + "/api/v4"
	case "gitea", "forgejo":
		return strings.TrimRight(baseURL, "/") + "/api/v1"
	case "bitbucket":
		if host == "bitbucket.org" || host == "api.bitbucket.org" {
			return "https://api.bitbucket.org/2.0"
		}
		return strings.TrimRight(baseURL, "/") + "/2.0"
	}
	return strings.TrimRight(baseURL, "/")
}

func gitAuthHeaders(provider, token string) map[string]string {
	switch provider {
	case "gitlab":
		return map[string]string{"PRIVATE-TOKEN": token, "Authorization": "Bearer " + token}
	case "gitea", "forgejo":
		return map[string]string{"Authorization": "token " + token}
	case "bitbucket":
		return map[string]string{"Authorization": "Bearer " + token}
	default:
		return map[string]string{"Authorization": "Bearer " + token, "Accept": "application/vnd.github+json"}
	}
}

func strFromAny(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		if x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case json.Number:
		return x.String()
	}
	return ""
}

func (s *Server) gitProfile(ctx context.Context, provider, baseURL, token string) (*gitProfile, int, error) {
	var endpoint string
	switch provider {
	case "github":
		endpoint = gitAPIBase(provider, baseURL) + "/user"
	case "gitlab":
		endpoint = strings.TrimRight(baseURL, "/") + "/api/v4/user"
	case "gitea", "forgejo":
		endpoint = strings.TrimRight(baseURL, "/") + "/api/v1/user"
	case "bitbucket":
		endpoint = gitAPIBase(provider, baseURL) + "/user"
	default:
		return nil, 0, errors.New("Unknown Git provider")
	}
	var body map[string]any
	status, err := s.outboundJSON(ctx, http.MethodGet, endpoint, gitAuthHeaders(provider, token), nil, &body)
	if err != nil {
		return nil, 0, fmt.Errorf("could not reach the repository host: %v", err)
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return nil, status, errors.New("The repository host rejected the token")
	}
	if status < 200 || status >= 300 {
		return nil, status, fmt.Errorf("The repository host request failed with status %d", status)
	}
	login := firstNonEmpty(strFromAny(body["login"]), strFromAny(body["username"]), strFromAny(body["nickname"]))
	name := firstNonEmpty(strFromAny(body["name"]), strFromAny(body["full_name"]), strFromAny(body["display_name"]), login)
	id := firstNonEmpty(strFromAny(body["id"]), strFromAny(body["uuid"]), strFromAny(body["node_id"]))
	avatar := firstNonEmpty(strFromAny(body["avatar_url"]), strFromAny(body["web_url"]))
	if login == "" {
		return nil, status, errors.New("The repository host did not return an account login")
	}
	return &gitProfile{ID: id, Login: login, Name: name, AvatarURL: avatar}, status, nil
}

type gitRepoOption struct {
	ExternalID string
	FullName   string
	WebURL     string
	Private    bool
}

func (s *Server) gitProviderRepositories(ctx context.Context, provider, baseURL, token string, page int, search string) ([]gitRepoOption, *int, error) {
	if page < 1 {
		page = 1
	}
	const perPage = 50
	out := []gitRepoOption{}
	nextPage := (*int)(nil)
	switch provider {
	case "github":
		var rows []map[string]any
		endpoint := fmt.Sprintf("%s/user/repos?per_page=%d&page=%d&sort=full_name&affiliation=owner,collaborator,organization_member",
			gitAPIBase(provider, baseURL), perPage, page)
		status, err := s.outboundJSON(ctx, http.MethodGet, endpoint, gitAuthHeaders(provider, token), nil, &rows)
		if err != nil {
			return nil, nil, fmt.Errorf("could not reach GitHub: %v", err)
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			return nil, nil, errors.New("GitHub rejected the token")
		}
		if status < 200 || status >= 300 {
			return nil, nil, fmt.Errorf("GitHub request failed with status %d", status)
		}
		for _, r := range rows {
			full := strFromAny(r["full_name"])
			opt := gitRepoOption{
				ExternalID: firstNonEmpty(strFromAny(r["id"]), strFromAny(r["node_id"]), full),
				FullName:   full, WebURL: strFromAny(r["html_url"]), Private: r["private"] == true,
			}
			if search == "" || strings.Contains(strings.ToLower(full), strings.ToLower(search)) {
				out = append(out, opt)
			}
		}
		if len(rows) == perPage {
			p := page + 1
			nextPage = &p
		}
	case "gitlab":
		var rows []map[string]any
		endpoint := fmt.Sprintf("%s/projects?membership=true&simple=true&per_page=%d&page=%d",
			strings.TrimRight(baseURL, "/")+"/api/v4", perPage, page)
		if search != "" {
			endpoint += "&search=" + url.QueryEscape(search)
		}
		status, err := s.outboundJSON(ctx, http.MethodGet, endpoint, gitAuthHeaders(provider, token), nil, &rows)
		if err != nil {
			return nil, nil, fmt.Errorf("could not reach GitLab: %v", err)
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			return nil, nil, errors.New("GitLab rejected the token")
		}
		if status < 200 || status >= 300 {
			return nil, nil, fmt.Errorf("GitLab request failed with status %d", status)
		}
		for _, r := range rows {
			vis := strings.ToLower(strFromAny(r["visibility"]))
			out = append(out, gitRepoOption{
				ExternalID: firstNonEmpty(strFromAny(r["id"]), strFromAny(r["path_with_namespace"])),
				FullName:   strFromAny(r["path_with_namespace"]),
				WebURL:     strFromAny(r["web_url"]),
				Private:    vis == "" || vis == "private" || vis == "internal",
			})
		}
		if len(rows) == perPage {
			p := page + 1
			nextPage = &p
		}
	case "gitea", "forgejo":
		var rows []map[string]any
		endpoint := fmt.Sprintf("%s/user/repos?limit=%d&page=%d", strings.TrimRight(baseURL, "/")+"/api/v1", perPage, page)
		if search != "" {
			endpoint += "&q=" + url.QueryEscape(search)
		}
		status, err := s.outboundJSON(ctx, http.MethodGet, endpoint, gitAuthHeaders(provider, token), nil, &rows)
		if err != nil {
			return nil, nil, fmt.Errorf("could not reach the repository host: %v", err)
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			return nil, nil, errors.New("The repository host rejected the token")
		}
		if status < 200 || status >= 300 {
			return nil, nil, fmt.Errorf("The repository host request failed with status %d", status)
		}
		for _, r := range rows {
			full := strFromAny(r["full_name"])
			out = append(out, gitRepoOption{
				ExternalID: firstNonEmpty(strFromAny(r["id"]), full),
				FullName:   full,
				WebURL:     firstNonEmpty(strFromAny(r["html_url"]), strFromAny(r["web_url"])),
				Private:    r["private"] == true,
			})
		}
		if len(rows) == perPage {
			p := page + 1
			nextPage = &p
		}
	case "bitbucket":
		var body map[string]any
		endpoint := fmt.Sprintf("%s/repositories?role=member&pagelen=%d&page=%d", gitAPIBase(provider, baseURL), perPage, page)
		status, err := s.outboundJSON(ctx, http.MethodGet, endpoint, gitAuthHeaders(provider, token), nil, &body)
		if err != nil {
			return nil, nil, fmt.Errorf("could not reach Bitbucket: %v", err)
		}
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			return nil, nil, errors.New("Bitbucket rejected the token")
		}
		if status < 200 || status >= 300 {
			return nil, nil, fmt.Errorf("Bitbucket request failed with status %d", status)
		}
		values, _ := body["values"].([]any)
		for _, raw := range values {
			r, _ := raw.(map[string]any)
			full := strFromAny(r["full_name"])
			webURL := ""
			if links, ok := r["links"].(map[string]any); ok {
				if html, ok := links["html"].(map[string]any); ok {
					webURL = strFromAny(html["href"])
				}
			}
			if search != "" && !strings.Contains(strings.ToLower(full), strings.ToLower(search)) {
				continue
			}
			out = append(out, gitRepoOption{
				ExternalID: firstNonEmpty(strFromAny(r["uuid"]), strFromAny(r["id"]), full),
				FullName:   full, WebURL: webURL, Private: r["is_private"] == true,
			})
		}
		if strFromAny(body["next"]) != "" {
			p := page + 1
			nextPage = &p
		}
	default:
		return nil, nil, errors.New("Unknown Git provider")
	}
	return out, nextPage, nil
}

// ---------------- git account handlers ----------------

func (s *Server) gitSignIn(r *http.Request) (string, string, string, *gitProfile, error) {
	var in struct {
		Provider string `json:"provider"`
		BaseURL  string `json:"baseUrl"`
		Token    string `json:"token"`
		Code     string `json:"code"`
		Username string `json:"username"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return "", "", "", nil, err
	}
	provider := strings.ToLower(strings.TrimSpace(in.Provider))
	if provider == "" {
		provider = "github"
	}
	token := strings.TrimSpace(firstNonEmpty(in.Token, in.Code))
	if token == "" {
		return "", "", "", nil, badRequest("token is required")
	}
	baseURL, err := normalizeGitBaseURL(r.Context(), provider, in.BaseURL)
	if err != nil {
		return "", "", "", nil, badRequest("%s", err.Error())
	}
	profile, _, err := s.gitProfile(r.Context(), provider, baseURL, token)
	if err != nil {
		return "", "", "", nil, badRequest("%s", err.Error())
	}
	return provider, baseURL, token, profile, nil
}

func (s *Server) gitAccountsV2(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	rows, err := s.Store.GitAccountsFull(r.Context(), u.ID)
	if err != nil {
		return err
	}
	return s.ok(w, rows)
}

func (s *Server) checkGitAccountV2(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireUser(r); err != nil {
		return err
	}
	provider, baseURL, _, profile, err := s.gitSignIn(r)
	if err != nil {
		return err
	}
	var accountName any
	if profile.Name != "" {
		accountName = profile.Name
	}
	var avatarURL any
	if profile.AvatarURL != "" {
		avatarURL = profile.AvatarURL
	}
	return s.ok(w, map[string]any{
		"provider": provider, "baseUrl": baseURL, "accountLogin": profile.Login,
		"accountName": accountName, "avatarUrl": avatarURL,
	})
}

func (s *Server) linkGitAccountV2(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	provider, baseURL, token, profile, err := s.gitSignIn(r)
	if err != nil {
		return err
	}
	id, err := s.Store.SaveGitAccountFull(r.Context(), u.ID, provider, baseURL, profile.ID, profile.Login, profile.Name, s.encSecret(token))
	if err != nil {
		return err
	}
	rows, _ := s.Store.GitAccountsFull(r.Context(), u.ID)
	for _, row := range rows {
		if row["id"] == id {
			return s.created(w, row)
		}
	}
	return s.created(w, map[string]any{"id": id, "provider": provider, "baseUrl": baseURL,
		"accountLogin": profile.Login, "createdAt": time.Now()})
}

func (s *Server) unlinkGitAccountV2(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	id, err := pathInt(r, "accountId")
	if err != nil {
		return err
	}
	if err := s.Store.DeleteGitAccountByID(r.Context(), u.ID, id); err != nil {
		if store.IsNotFound(err) {
			return notFound("Account not connected")
		}
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) gitAccountSyncedRepositories(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	id, err := pathInt(r, "accountId")
	if err != nil {
		return err
	}
	acct, err := s.Store.GitAccountByID(r.Context(), u.ID, id)
	if err != nil {
		return notFound("Account not connected")
	}
	baseURL, _ := acct["baseUrl"].(string)
	repos, err := s.Store.UserSyncedRepositoriesForHost(r.Context(), u.ID, baseURL)
	if err != nil {
		return err
	}
	return s.ok(w, repos)
}

func (s *Server) gitAccountRepositoriesV2(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	id, err := pathInt(r, "accountId")
	if err != nil {
		return err
	}
	acct, err := s.Store.GitAccountByID(r.Context(), u.ID, id)
	if err != nil {
		return notFound("Account not connected")
	}
	provider, _ := acct["provider"].(string)
	baseURL, _ := acct["baseUrl"].(string)
	token, _ := acct["token"].(string)
	token = s.decSecret(token)
	page := queryInt(r, "page", 1)
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	repos, next, err := s.gitProviderRepositories(r.Context(), provider, baseURL, token, page, search)
	if err != nil {
		return statusErr(http.StatusBadGateway, "%s", err.Error())
	}
	synced, _ := s.Store.UserSyncedRepositoriesForHost(r.Context(), u.ID, baseURL)
	projectsByKey := map[string][]map[string]any{}
	for _, row := range synced {
		key := firstNonEmpty(strFromAny(row["fullName"]), strFromAny(row["externalId"]))
		if list, ok := row["projects"].([]map[string]any); ok {
			projectsByKey[key] = list
		}
	}
	items := make([]map[string]any, 0, len(repos))
	for _, repo := range repos {
		projects := projectsByKey[repo.FullName]
		if projects == nil {
			projects = []map[string]any{}
		}
		items = append(items, map[string]any{
			"externalId": repo.ExternalID, "fullName": repo.FullName,
			"webUrl": repo.WebURL, "projects": projects,
		})
	}
	var nextAny any
	if next != nil {
		nextAny = *next
	}
	return s.ok(w, map[string]any{"repositories": items, "nextPage": nextAny})
}

// ---------------- Slack / Discord / Telegram helpers ----------------

func (s *Server) slackRedirectURL() string {
	return strings.TrimRight(s.firstOrigin(), "/") + "/slack/connect"
}

func (s *Server) discordRedirectURL() string {
	return strings.TrimRight(s.firstOrigin(), "/") + "/discord/connect"
}

type instanceSlackConfig struct {
	Enabled       bool   `json:"enabled"`
	BotToken      string `json:"botToken"`
	ClientID      string `json:"clientId"`
	ClientSecret  string `json:"clientSecret"`
	SlackTeamID   string `json:"slackTeamId"`
	SlackTeamName string `json:"slackTeamName"`
}

func (s *Server) loadInstanceSlack(ctx context.Context) instanceSlackConfig {
	var cfg instanceSlackConfig
	if raw, err := s.Store.Setting(ctx, "god:slack-settings"); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &cfg)
	}
	cfg.BotToken = s.decSecret(cfg.BotToken)
	cfg.ClientSecret = s.decSecret(cfg.ClientSecret)
	return cfg
}

func (s *Server) saveInstanceSlack(ctx context.Context, cfg instanceSlackConfig) error {
	return s.Store.SetSetting(ctx, "god:slack-settings", map[string]any{
		"enabled": cfg.Enabled, "botToken": s.encSecret(cfg.BotToken), "clientId": cfg.ClientID,
		"clientSecret": s.encSecret(cfg.ClientSecret), "slackTeamId": cfg.SlackTeamID,
		"slackTeamName": cfg.SlackTeamName,
	})
}

func (s *Server) slackInstanceDTO(cfg instanceSlackConfig) map[string]any {
	return map[string]any{
		"enabled": cfg.Enabled, "hasBotToken": cfg.BotToken != "", "clientId": cfg.ClientID,
		"hasClientSecret": cfg.ClientSecret != "", "slackTeamName": cfg.SlackTeamName,
		"redirectUrl": s.slackRedirectURL(),
	}
}

func (s *Server) godSlackSettings(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	return s.ok(w, s.slackInstanceDTO(s.loadInstanceSlack(r.Context())))
}

func (s *Server) saveGodSlackSettings(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	var in struct {
		Enabled       *bool  `json:"enabled"`
		BotToken      string `json:"botToken"`
		ClientID      string `json:"clientId"`
		ClientSecret  string `json:"clientSecret"`
		SlackTeamID   string `json:"slackTeamId"`
		SlackTeamName string `json:"slackTeamName"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	cfg := s.loadInstanceSlack(r.Context())
	if in.Enabled != nil {
		cfg.Enabled = *in.Enabled
	}
	if strings.TrimSpace(in.BotToken) != "" {
		cfg.BotToken = strings.TrimSpace(in.BotToken)
	}
	if in.ClientID != "" {
		cfg.ClientID = strings.TrimSpace(in.ClientID)
	}
	if strings.TrimSpace(in.ClientSecret) != "" {
		cfg.ClientSecret = strings.TrimSpace(in.ClientSecret)
	}
	if in.SlackTeamID != "" {
		cfg.SlackTeamID = strings.TrimSpace(in.SlackTeamID)
	}
	if in.SlackTeamName != "" {
		cfg.SlackTeamName = strings.TrimSpace(in.SlackTeamName)
	}
	if cfg.Enabled && (cfg.BotToken == "" || cfg.ClientID == "" || cfg.ClientSecret == "") {
		return badRequest("Add the bot token, client ID and client secret first")
	}
	if err := s.saveInstanceSlack(r.Context(), cfg); err != nil {
		return err
	}
	return s.ok(w, s.slackInstanceDTO(cfg))
}

type workspaceSlackConfig struct {
	WorkspaceID   int
	Enabled       bool
	Own           bool
	BotToken      string
	ClientID      string
	ClientSecret  string
	SlackTeamID   string
	SlackTeamName string
}

func (s *Server) loadWorkspaceSlack(r *http.Request, workspaceID int) workspaceSlackConfig {
	st, err := s.Store.GetSlackSetting(r.Context(), workspaceID)
	if err != nil || st == nil {
		return workspaceSlackConfig{WorkspaceID: workspaceID}
	}
	return workspaceSlackConfig{
		WorkspaceID: workspaceID, Enabled: st.Enabled, Own: st.Own,
		BotToken: s.decSecret(st.BotToken), ClientID: st.ClientID, ClientSecret: s.decSecret(st.ClientSecret),
		SlackTeamID: st.SlackTeamID, SlackTeamName: st.SlackTeamName,
	}
}

func (s *Server) workspaceSlackDTO(r *http.Request, cfg workspaceSlackConfig) map[string]any {
	inst := s.loadInstanceSlack(r.Context())
	var instanceName any
	if inst.Enabled && inst.SlackTeamName != "" {
		instanceName = inst.SlackTeamName
	}
	return map[string]any{
		"enabled": cfg.Enabled, "own": cfg.Own, "hasBotToken": cfg.BotToken != "",
		"clientId": cfg.ClientID, "hasClientSecret": cfg.ClientSecret != "",
		"slackTeamName": cfg.SlackTeamName, "redirectUrl": s.slackRedirectURL(),
		"instanceSlackTeamName": instanceName,
	}
}

func (s *Server) workspaceSlackSettings(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	return s.ok(w, s.workspaceSlackDTO(r, s.loadWorkspaceSlack(r, ws.ID)))
}

func (s *Server) saveWorkspaceSlackSettings(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canAdminWorkspace(r, u, ws) {
		return forbidden("Only workspace admins can change Slack settings")
	}
	var in struct {
		Enabled       bool   `json:"enabled"`
		Own           bool   `json:"own"`
		BotToken      string `json:"botToken"`
		ClientID      string `json:"clientId"`
		ClientSecret  string `json:"clientSecret"`
		SlackTeamID   string `json:"slackTeamId"`
		SlackTeamName string `json:"slackTeamName"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	cur := s.loadWorkspaceSlack(r, ws.ID)
	cur.Enabled = in.Enabled
	cur.Own = in.Own
	if strings.TrimSpace(in.BotToken) != "" {
		cur.BotToken = strings.TrimSpace(in.BotToken)
	}
	if in.ClientID != "" {
		cur.ClientID = strings.TrimSpace(in.ClientID)
	}
	if strings.TrimSpace(in.ClientSecret) != "" {
		cur.ClientSecret = strings.TrimSpace(in.ClientSecret)
	}
	if in.SlackTeamID != "" {
		cur.SlackTeamID = strings.TrimSpace(in.SlackTeamID)
	}
	if in.SlackTeamName != "" {
		cur.SlackTeamName = strings.TrimSpace(in.SlackTeamName)
	}
	if cur.Enabled && cur.Own && (cur.BotToken == "" || cur.ClientID == "" || cur.ClientSecret == "") {
		return badRequest("Add the bot token, client ID and client secret first")
	}
	st := &store.SlackSetting{
		WorkspaceID: ws.ID, Enabled: cur.Enabled, Own: cur.Own,
		BotToken: s.encSecret(cur.BotToken), ClientID: cur.ClientID, ClientSecret: s.encSecret(cur.ClientSecret),
		SlackTeamID: cur.SlackTeamID, SlackTeamName: cur.SlackTeamName,
	}
	if err := s.Store.SaveSlackSetting(r.Context(), st); err != nil {
		return err
	}
	return s.ok(w, s.workspaceSlackDTO(r, cur))
}

type slackAppRef struct {
	ClientID      string
	ClientSecret  string
	SlackTeamID   string
	SlackTeamName string
}

func (s *Server) userWorkspaceIDs(r *http.Request, u *store.User) []int {
	workspaces, _ := s.Store.Workspaces(r.Context(), u.ID, true)
	ids := []int{}
	for _, ws := range workspaces {
		if s.CanAccessWorkspaceForUser(r.Context(), u, ws.ID) {
			ids = append(ids, ws.ID)
		}
	}
	return ids
}

func (s *Server) CanAccessWorkspaceForUser(ctx context.Context, u *store.User, workspaceID int) bool {
	if u == nil {
		return false
	}
	if u.Role == "admin" || s.Store.IsWorkspaceManager(ctx, workspaceID, u.ID) || s.Store.IsWorkspaceMember(ctx, workspaceID, u.ID) {
		return true
	}
	projects, _ := s.Store.ProjectsForUser(ctx, workspaceID, u.ID, false)
	return len(projects) > 0
}

func (s *Server) slackAppForWorkspace(r *http.Request, workspaceID int) *slackAppRef {
	ws := s.loadWorkspaceSlack(r, workspaceID)
	if ws.Enabled && ws.Own && ws.ClientID != "" && ws.ClientSecret != "" {
		return &slackAppRef{ClientID: ws.ClientID, ClientSecret: ws.ClientSecret,
			SlackTeamID: ws.SlackTeamID, SlackTeamName: ws.SlackTeamName}
	}
	inst := s.loadInstanceSlack(r.Context())
	if inst.Enabled && inst.ClientID != "" && inst.ClientSecret != "" {
		return &slackAppRef{ClientID: inst.ClientID, ClientSecret: inst.ClientSecret,
			SlackTeamID: inst.SlackTeamID, SlackTeamName: inst.SlackTeamName}
	}
	return nil
}

func (s *Server) slackAppForUserTeam(r *http.Request, u *store.User, slackTeamID string) *slackAppRef {
	var fallback *slackAppRef
	for _, wsID := range s.userWorkspaceIDs(r, u) {
		ws := s.loadWorkspaceSlack(r, wsID)
		if ws.Enabled && ws.Own && ws.ClientID != "" && ws.ClientSecret != "" {
			ref := &slackAppRef{ClientID: ws.ClientID, ClientSecret: ws.ClientSecret,
				SlackTeamID: ws.SlackTeamID, SlackTeamName: ws.SlackTeamName}
			if ws.SlackTeamID == slackTeamID {
				return ref
			}
			if fallback == nil {
				fallback = ref
			}
		}
	}
	inst := s.loadInstanceSlack(r.Context())
	if inst.Enabled && inst.ClientID != "" && inst.ClientSecret != "" {
		ref := &slackAppRef{ClientID: inst.ClientID, ClientSecret: inst.ClientSecret,
			SlackTeamID: inst.SlackTeamID, SlackTeamName: inst.SlackTeamName}
		if inst.SlackTeamID == slackTeamID {
			return ref
		}
		if fallback == nil {
			fallback = ref
		}
	}
	if fallback != nil && fallback.SlackTeamID == "" {
		fallback.SlackTeamID = slackTeamID
	}
	return fallback
}

func (s *Server) slackAccountsV2(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	rows, err := s.Store.ListSlackAccounts(r.Context(), u.ID)
	if err != nil {
		return err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		var link any
		if row.LinkedAt != nil || row.Name != nil {
			link = map[string]any{"name": row.Name, "linkedAt": row.LinkedAt}
		}
		out = append(out, map[string]any{
			"slackTeamId": row.SlackTeamID, "slackTeamName": row.SlackTeamName,
			"available": row.Available, "link": link,
		})
	}
	return s.ok(w, out)
}

func (s *Server) slackLinkV2(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	slackTeamID := strings.TrimSpace(r.PathValue("slackTeamId"))
	if slackTeamID == "" {
		return notFound("None of your projects sends to this Slack workspace")
	}
	rows, _ := s.Store.ListSlackAccounts(r.Context(), u.ID)
	available := false
	for _, row := range rows {
		if row.SlackTeamID == slackTeamID && row.Available {
			available = true
		}
	}
	if !available {
		return notFound("None of your projects sends to this Slack workspace")
	}
	app := s.slackAppForUserTeam(r, u, slackTeamID)
	if app == nil || app.ClientID == "" {
		return badRequest("Slack is not set up on this instance")
	}
	state := security.Token(18)
	if err := s.Store.CreateSlackLinkRequest(r.Context(), state, u.ID, slackTeamID, time.Now().Add(15*time.Minute)); err != nil {
		return err
	}
	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("scope", "openid profile")
	q.Set("client_id", app.ClientID)
	q.Set("state", state)
	q.Set("nonce", state)
	q.Set("redirect_uri", s.slackRedirectURL())
	if app.SlackTeamID != "" {
		q.Set("team", app.SlackTeamID)
	}
	return s.ok(w, map[string]any{"url": "https://slack.com/openid/connect/authorize?" + q.Encode()})
}

func decodeJWTPayload(token string) map[string]any {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return map[string]any{}
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return map[string]any{}
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

func (s *Server) slackCompleteV2(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in struct {
		Code  string `json:"code"`
		State string `json:"state"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	code, state := strings.TrimSpace(in.Code), strings.TrimSpace(in.State)
	if code == "" || state == "" {
		return badRequest("code and state are required")
	}
	slackTeamID, err := s.Store.ConsumeSlackLinkRequest(r.Context(), state, u.ID)
	if err != nil {
		return notFound("This Slack connection was started from another account. Connect again from your notification settings")
	}
	app := s.slackAppForUserTeam(r, u, slackTeamID)
	if app == nil || app.ClientID == "" || app.ClientSecret == "" {
		return badRequest("Slack is not set up for this project's workspace")
	}
	form := url.Values{}
	form.Set("client_id", app.ClientID)
	form.Set("client_secret", app.ClientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", s.slackRedirectURL())
	form.Set("grant_type", "authorization_code")
	var body map[string]any
	status, err := s.outboundForm(r.Context(), "https://slack.com/api/openid.connect.token", form, nil, &body)
	if err != nil || status == 0 {
		return badRequest("Could not reach Slack. Try again")
	}
	if status < 200 || status >= 300 || body["ok"] != true {
		return badRequest("Slack did not confirm the connection. Try again")
	}
	idToken := strFromAny(body["id_token"])
	claims := decodeJWTPayload(idToken)
	slackUserID := strFromAny(claims["https://slack.com/user_id"])
	teamID := strFromAny(claims["https://slack.com/team_id"])
	if strFromAny(claims["aud"]) != app.ClientID || strFromAny(claims["nonce"]) != state || slackUserID == "" {
		return badRequest("Slack did not confirm the connection. Try again")
	}
	if teamID != "" && slackTeamID != "" && teamID != slackTeamID {
		return badRequest("Sign in to the %s Slack workspace, then connect again", firstNonEmpty(app.SlackTeamName, slackTeamID))
	}
	if teamID != "" {
		slackTeamID = teamID
	}
	name := strFromAny(claims["name"])
	if err := s.Store.SaveSlackAccount(r.Context(), slackTeamID, u.ID, slackUserID, name); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) slackUnlinkV2(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteSlackAccount(r.Context(), r.PathValue("slackTeamId"), u.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------------- Discord ----------------

type instanceDiscordConfig struct {
	Enabled         bool   `json:"enabled"`
	BotToken        string `json:"botToken"`
	ClientSecret    string `json:"clientSecret"`
	ApplicationID   string `json:"applicationId"`
	ApplicationName string `json:"applicationName"`
}

func (s *Server) loadInstanceDiscord(ctx context.Context) instanceDiscordConfig {
	var cfg instanceDiscordConfig
	if raw, err := s.Store.Setting(ctx, "god:discord-settings"); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &cfg)
	}
	cfg.BotToken = s.decSecret(cfg.BotToken)
	cfg.ClientSecret = s.decSecret(cfg.ClientSecret)
	return cfg
}

func (s *Server) saveInstanceDiscord(ctx context.Context, cfg instanceDiscordConfig) error {
	return s.Store.SetSetting(ctx, "god:discord-settings", map[string]any{
		"enabled": cfg.Enabled, "botToken": s.encSecret(cfg.BotToken),
		"clientSecret": s.encSecret(cfg.ClientSecret), "applicationId": cfg.ApplicationID,
		"applicationName": cfg.ApplicationName,
	})
}

func (s *Server) discordInstanceDTO(cfg instanceDiscordConfig) map[string]any {
	return map[string]any{
		"enabled": cfg.Enabled, "hasBotToken": cfg.BotToken != "",
		"hasClientSecret": cfg.ClientSecret != "", "applicationName": cfg.ApplicationName,
		"redirectUrl": s.discordRedirectURL(),
	}
}

func (s *Server) godDiscordSettings(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	return s.ok(w, s.discordInstanceDTO(s.loadInstanceDiscord(r.Context())))
}

func (s *Server) saveGodDiscordSettings(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	var in struct {
		Enabled         *bool  `json:"enabled"`
		BotToken        string `json:"botToken"`
		ClientSecret    string `json:"clientSecret"`
		ApplicationID   string `json:"applicationId"`
		ApplicationName string `json:"applicationName"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	cfg := s.loadInstanceDiscord(r.Context())
	if in.Enabled != nil {
		cfg.Enabled = *in.Enabled
	}
	if strings.TrimSpace(in.BotToken) != "" {
		cfg.BotToken = strings.TrimSpace(in.BotToken)
	}
	if strings.TrimSpace(in.ClientSecret) != "" {
		cfg.ClientSecret = strings.TrimSpace(in.ClientSecret)
	}
	if in.ApplicationID != "" {
		cfg.ApplicationID = strings.TrimSpace(in.ApplicationID)
	}
	if in.ApplicationName != "" {
		cfg.ApplicationName = strings.TrimSpace(in.ApplicationName)
	}
	if cfg.Enabled && (cfg.BotToken == "" || cfg.ClientSecret == "") {
		return badRequest("Add the bot token and client secret first")
	}
	if err := s.saveInstanceDiscord(r.Context(), cfg); err != nil {
		return err
	}
	return s.ok(w, s.discordInstanceDTO(cfg))
}

type workspaceDiscordConfig struct {
	WorkspaceID     int
	Enabled         bool
	Own             bool
	BotToken        string
	ClientSecret    string
	ApplicationID   string
	ApplicationName string
}

func (s *Server) loadWorkspaceDiscord(r *http.Request, workspaceID int) workspaceDiscordConfig {
	st, err := s.Store.GetDiscordSetting(r.Context(), workspaceID)
	if err != nil || st == nil {
		return workspaceDiscordConfig{WorkspaceID: workspaceID}
	}
	return workspaceDiscordConfig{
		WorkspaceID: workspaceID, Enabled: st.Enabled, Own: st.Own,
		BotToken: s.decSecret(st.BotToken), ClientSecret: s.decSecret(st.ClientSecret),
		ApplicationID: st.ApplicationID, ApplicationName: st.ApplicationName,
	}
}

func (s *Server) workspaceDiscordDTO(r *http.Request, cfg workspaceDiscordConfig) map[string]any {
	inst := s.loadInstanceDiscord(r.Context())
	var instName any
	if inst.Enabled && inst.ApplicationName != "" {
		instName = inst.ApplicationName
	}
	return map[string]any{
		"enabled": cfg.Enabled, "own": cfg.Own, "hasBotToken": cfg.BotToken != "",
		"hasClientSecret": cfg.ClientSecret != "", "applicationName": cfg.ApplicationName,
		"redirectUrl": s.discordRedirectURL(), "instanceApplicationName": instName,
	}
}

func (s *Server) workspaceDiscordSettings(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	return s.ok(w, s.workspaceDiscordDTO(r, s.loadWorkspaceDiscord(r, ws.ID)))
}

func (s *Server) saveWorkspaceDiscordSettings(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canAdminWorkspace(r, u, ws) {
		return forbidden("Only workspace admins can change Discord settings")
	}
	var in struct {
		Enabled         bool   `json:"enabled"`
		Own             bool   `json:"own"`
		BotToken        string `json:"botToken"`
		ClientSecret    string `json:"clientSecret"`
		ApplicationID   string `json:"applicationId"`
		ApplicationName string `json:"applicationName"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	cur := s.loadWorkspaceDiscord(r, ws.ID)
	cur.Enabled = in.Enabled
	cur.Own = in.Own
	if strings.TrimSpace(in.BotToken) != "" {
		cur.BotToken = strings.TrimSpace(in.BotToken)
	}
	if strings.TrimSpace(in.ClientSecret) != "" {
		cur.ClientSecret = strings.TrimSpace(in.ClientSecret)
	}
	if in.ApplicationID != "" {
		cur.ApplicationID = strings.TrimSpace(in.ApplicationID)
	}
	if in.ApplicationName != "" {
		cur.ApplicationName = strings.TrimSpace(in.ApplicationName)
	}
	if cur.Enabled && cur.Own && (cur.BotToken == "" || cur.ClientSecret == "") {
		return badRequest("Add the bot token and client secret first")
	}
	st := &store.DiscordSetting{
		WorkspaceID: ws.ID, Enabled: cur.Enabled, Own: cur.Own,
		BotToken: s.encSecret(cur.BotToken), ClientSecret: s.encSecret(cur.ClientSecret),
		ApplicationID: cur.ApplicationID, ApplicationName: cur.ApplicationName,
	}
	if err := s.Store.SaveDiscordSetting(r.Context(), st); err != nil {
		return err
	}
	return s.ok(w, s.workspaceDiscordDTO(r, cur))
}

type discordAppRef struct {
	ApplicationID   string
	ClientSecret    string
	ApplicationName string
}

func (s *Server) discordAppForWorkspace(r *http.Request, workspaceID int) *discordAppRef {
	ws := s.loadWorkspaceDiscord(r, workspaceID)
	if ws.Enabled && ws.Own && ws.ApplicationID != "" && ws.ClientSecret != "" {
		return &discordAppRef{ApplicationID: ws.ApplicationID, ClientSecret: ws.ClientSecret,
			ApplicationName: ws.ApplicationName}
	}
	inst := s.loadInstanceDiscord(r.Context())
	if inst.Enabled && inst.ApplicationID != "" && inst.ClientSecret != "" {
		return &discordAppRef{ApplicationID: inst.ApplicationID, ClientSecret: inst.ClientSecret,
			ApplicationName: inst.ApplicationName}
	}
	return nil
}

func (s *Server) discordAppForUser(r *http.Request, u *store.User) *discordAppRef {
	for _, wsID := range s.userWorkspaceIDs(r, u) {
		if app := s.discordAppForWorkspace(r, wsID); app != nil {
			return app
		}
	}
	return nil
}

func (s *Server) discordAccountV2(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	available := s.discordAppForUser(r, u) != nil
	row, err := s.Store.DiscordAccountFor(r.Context(), u.ID)
	var link any
	if err == nil && row != nil {
		linkedAt := row.LinkedAt
		if linkedAt == nil {
			now := time.Now()
			linkedAt = &now
		}
		username := ""
		if row.Username != nil {
			username = *row.Username
		}
		link = map[string]any{"username": username, "name": row.Name, "linkedAt": linkedAt}
	}
	return s.ok(w, map[string]any{"available": available, "link": link})
}

func (s *Server) discordLinkV2(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	app := s.discordAppForUser(r, u)
	if app == nil || app.ApplicationID == "" {
		return notFound("None of your projects sends to Discord")
	}
	state := security.Token(18)
	if err := s.Store.CreateDiscordLinkRequest(r.Context(), state, u.ID, time.Now().Add(15*time.Minute)); err != nil {
		return err
	}
	q := url.Values{}
	q.Set("response_type", "code")
	q.Set("client_id", app.ApplicationID)
	q.Set("scope", "identify")
	q.Set("state", state)
	q.Set("redirect_uri", s.discordRedirectURL())
	return s.ok(w, map[string]any{"url": "https://discord.com/oauth2/authorize?" + q.Encode()})
}

func (s *Server) discordCompleteV2(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in struct {
		Code  string `json:"code"`
		State string `json:"state"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	code, state := strings.TrimSpace(in.Code), strings.TrimSpace(in.State)
	if code == "" || state == "" {
		return badRequest("code and state are required")
	}
	if err := s.Store.ConsumeDiscordLinkRequest(r.Context(), state, u.ID); err != nil {
		return notFound("This Discord connection was started from another account. Connect again from your notification settings")
	}
	app := s.discordAppForUser(r, u)
	if app == nil || app.ApplicationID == "" || app.ClientSecret == "" {
		return badRequest("Discord is not set up for this project's workspace")
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", s.discordRedirectURL())
	form.Set("client_id", app.ApplicationID)
	form.Set("client_secret", app.ClientSecret)
	var tok map[string]any
	status, err := s.outboundForm(r.Context(), "https://discord.com/api/v10/oauth2/token", form,
		map[string]string{"User-Agent": "DiscordBot (https://itsaplan.dev, 1.0)"}, &tok)
	if err != nil || status == 0 {
		return badRequest("Could not reach Discord. Try again")
	}
	accessToken := strFromAny(tok["access_token"])
	if status < 200 || status >= 300 || accessToken == "" {
		return badRequest("Discord did not confirm the connection. Try again")
	}
	var user map[string]any
	status, err = s.outboundJSON(r.Context(), http.MethodGet, "https://discord.com/api/v10/users/@me",
		map[string]string{"Authorization": "Bearer " + accessToken,
			"User-Agent": "DiscordBot (https://itsaplan.dev, 1.0)"}, nil, &user)
	if err != nil || status < 200 || status >= 300 {
		return badRequest("Discord did not confirm the connection. Try again")
	}
	discordID := strFromAny(user["id"])
	username := strFromAny(user["username"])
	name := firstNonEmpty(strFromAny(user["global_name"]), strFromAny(user["name"]))
	if discordID == "" || username == "" {
		return badRequest("Discord did not confirm the connection. Try again")
	}
	if err := s.Store.SaveDiscordAccount(r.Context(), u.ID, discordID, username, name); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) discordUnlinkV2(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteDiscordAccount(r.Context(), u.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------------- Telegram ----------------

func (s *Server) telegramBotUsername(r *http.Request) string {
	if strings.TrimSpace(s.Cfg.TelegramToken) == "" {
		return ""
	}
	var cfg map[string]any
	if raw, err := s.Store.Setting(r.Context(), "god:telegram-settings"); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &cfg)
	}
	name := firstNonEmpty(strFromAny(cfg["botUsername"]), strFromAny(cfg["username"]))
	return strings.TrimPrefix(name, "@")
}

func (s *Server) telegramAccountV2(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var botName any
	if name := s.telegramBotUsername(r); name != "" {
		botName = name
	}
	var link any
	if acct, err := s.Store.TelegramAccountFor(r.Context(), u.ID); err == nil && acct != nil {
		link = map[string]any{
			"username": acct.Username, "firstName": acct.FirstName,
			"linkedAt": acct.CreatedAt,
		}
	}
	return s.ok(w, map[string]any{"botUsername": botName, "link": link})
}

func (s *Server) telegramLinkV2(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	botName := s.telegramBotUsername(r)
	if botName == "" {
		return badRequest("Telegram is not configured on this instance")
	}
	code, expires, err := s.Store.CreateTelegramLink(r.Context(), u.ID)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{
		"url": "https://t.me/" + botName + "?start=" + code, "expiresAt": expires,
	})
}

func (s *Server) telegramUnlinkV2(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if err := s.Store.UnlinkTelegram(r.Context(), u.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// helper referenced in tests / future paths
var _ = strconv.Itoa

// firstOrigin is the canonical browser origin used to build OAuth redirects.
func (s *Server) firstOrigin() string {
	return strings.TrimRight(strings.TrimSpace(s.Cfg.AppURL), "/")
}
