package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Slack and Discord notification delivery. The API stores the bot tokens
// encrypted in the instance (god:*) or workspace setting rows; the worker reads
// them at send time, exactly like Telegram's instance token. Members are
// addressed by the account they linked (Slack user id / Discord user id), which
// the outbox row carries as its recipient.

// notificationChannelConfig is the set of chat integrations usable for a
// project's notifications.
type notificationChannelConfig struct {
	SlackTeamID  string
	SlackToken   string
	DiscordToken string
}

func (w *Worker) decryptSecret(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if w.cipher != nil && w.cipher.Enabled() {
		if plain, err := w.cipher.Decrypt(value); err == nil {
			return plain
		}
	}
	return value
}

// notificationChannels resolves the Slack/Discord credentials that serve a
// project: its workspace's own app when enabled, otherwise the instance app.
func (w *Worker) notificationChannels(ctx context.Context, projectID int) notificationChannelConfig {
	var out notificationChannelConfig
	p, err := w.st.ProjectByID(ctx, projectID)
	if err != nil {
		return out
	}
	team, err := w.st.TeamByID(ctx, p.TeamID)
	if err != nil {
		return out
	}
	workspaceSlackTeamID := ""
	if st, err := w.st.GetSlackSetting(ctx, team.WorkspaceID); err == nil && st != nil {
		workspaceSlackTeamID = st.SlackTeamID
		if st.Enabled && st.Own {
			if token := w.decryptSecret(st.BotToken); token != "" {
				out.SlackToken, out.SlackTeamID = token, st.SlackTeamID
			}
		}
	}
	if out.SlackToken == "" {
		var inst struct {
			Enabled     bool   `json:"enabled"`
			BotToken    string `json:"botToken"`
			SlackTeamID string `json:"slackTeamId"`
		}
		if raw, err := w.st.Setting(ctx, "god:slack-settings"); err == nil && len(raw) > 0 {
			_ = json.Unmarshal(raw, &inst)
			if inst.Enabled {
				if token := w.decryptSecret(inst.BotToken); token != "" {
					out.SlackToken = token
					if inst.SlackTeamID != "" {
						out.SlackTeamID = inst.SlackTeamID
					} else {
						out.SlackTeamID = workspaceSlackTeamID
					}
				}
			}
		}
	}
	if st, err := w.st.GetDiscordSetting(ctx, team.WorkspaceID); err == nil && st != nil && st.Enabled && st.Own {
		out.DiscordToken = w.decryptSecret(st.BotToken)
	}
	if out.DiscordToken == "" {
		var inst struct {
			Enabled  bool   `json:"enabled"`
			BotToken string `json:"botToken"`
		}
		if raw, err := w.st.Setting(ctx, "god:discord-settings"); err == nil && len(raw) > 0 {
			_ = json.Unmarshal(raw, &inst)
			if inst.Enabled {
				out.DiscordToken = w.decryptSecret(inst.BotToken)
			}
		}
	}
	return out
}

// slackTransient reports the Slack error codes that are worth retrying.
func slackTransient(code string) bool {
	switch code {
	case "ratelimited", "internal_error", "fatal_error", "service_unavailable", "request_timeout":
		return true
	}
	return false
}

func (w *Worker) sendSlack(ctx context.Context, projectID int, recipient, text, link string) (bool, bool, string) {
	if recipient == "" {
		return false, false, "no slack user id"
	}
	cfg := w.notificationChannels(ctx, projectID)
	if cfg.SlackToken == "" {
		return false, false, "slack not configured"
	}
	msg := text
	if link != "" {
		msg = strings.TrimRight(msg, "\n") + "\n\n" + link
	}
	body, _ := json.Marshal(map[string]any{
		"channel": recipient, "text": msg,
		"unfurl_links": false, "unfurl_media": false,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://slack.com/api/chat.postMessage", bytes.NewReader(body))
	if err != nil {
		return false, false, err.Error()
	}
	req.Header.Set("Authorization", "Bearer "+cfg.SlackToken)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	res, err := w.http.Do(req)
	if err != nil {
		return false, true, err.Error()
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
		return false, true, fmt.Sprintf("Slack chat.postMessage HTTP %d", res.StatusCode)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return false, false, fmt.Sprintf("Slack chat.postMessage HTTP %d", res.StatusCode)
	}
	var answer struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	_ = json.Unmarshal(raw, &answer)
	if answer.OK {
		return true, false, ""
	}
	code := answer.Error
	if code == "" {
		code = "unknown_error"
	}
	return false, slackTransient(code), "Slack chat.postMessage: " + code
}

const discordAPI = "https://discord.com/api/v10"

// discordPost sends one JSON request to the Discord API.
func (w *Worker) discordPost(ctx context.Context, token, path string, in any) (map[string]any, int, error) {
	body, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, discordAPI+path, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bot "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "DiscordBot (https://itsaplan.dev, 1.0)")
	res, err := w.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 8192))
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out, res.StatusCode, nil
}

func (w *Worker) sendDiscord(ctx context.Context, projectID int, recipient, text, link string) (bool, bool, string) {
	if recipient == "" {
		return false, false, "no discord user id"
	}
	cfg := w.notificationChannels(ctx, projectID)
	if cfg.DiscordToken == "" {
		return false, false, "discord not configured"
	}
	content := text
	if link != "" {
		content = strings.TrimRight(content, "\n") + "\n\n" + link
	}
	// Discord rejects messages over 2000 characters.
	if len(content) > 2000 {
		content = content[:1997] + "..."
	}
	dm, status, err := w.discordPost(ctx, cfg.DiscordToken, "/users/@me/channels", map[string]any{"recipient_id": recipient})
	if err != nil {
		return false, true, err.Error()
	}
	dmID, _ := dm["id"].(string)
	if status < 200 || status >= 300 || dmID == "" {
		code, _ := dm["code"].(float64)
		retry := status == http.StatusTooManyRequests || status >= 500
		why := fmt.Sprintf("HTTP %d", status)
		if msg, _ := dm["message"].(string); msg != "" {
			why = msg
		}
		if code == 50007 || code == 50278 {
			retry = false
			why = "the member shares no server with the bot or does not take direct messages"
		}
		return false, retry, "Discord direct message: " + why
	}
	sent, status, err := w.discordPost(ctx, cfg.DiscordToken, "/channels/"+dmID+"/messages", map[string]any{
		"content": content, "flags": 1 << 2, "allowed_mentions": map[string]any{"parse": []string{}},
	})
	if err != nil {
		return false, true, err.Error()
	}
	if status >= 200 && status < 300 {
		return true, false, ""
	}
	retry := status == http.StatusTooManyRequests || status >= 500
	why := fmt.Sprintf("HTTP %d", status)
	if msg, _ := sent["message"].(string); msg != "" {
		why = msg
	}
	return false, retry, "Discord message: " + why
}
