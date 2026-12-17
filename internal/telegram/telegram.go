// Package telegram implements the small subset of the Telegram Bot API used by
// the bot and worker services.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const maxMessageRunes = 4096

// Client talks to the Telegram Bot API.
type Client struct {
	Token   string
	HTTP    *http.Client
	BaseURL string
}

// New returns a client for a bot token.
func New(token string) *Client {
	return &Client{
		Token:   token,
		BaseURL: "https://api.telegram.org",
		HTTP:    &http.Client{Timeout: 65 * time.Second},
	}
}

// Update is a Telegram update.
type Update struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		MessageID int64  `json:"message_id"`
		Date      int64  `json:"date"`
		Text      string `json:"text"`
		Chat      struct {
			ID        int64  `json:"id"`
			Type      string `json:"type"`
			Username  string `json:"username"`
			FirstName string `json:"first_name"`
		} `json:"chat"`
		From *struct {
			ID        int64  `json:"id"`
			Username  string `json:"username"`
			FirstName string `json:"first_name"`
		} `json:"from"`
	} `json:"message"`
}

type apiResponse struct {
	OK          bool            `json:"ok"`
	ErrorCode   int             `json:"error_code"`
	Description string          `json:"description"`
	Result      json.RawMessage `json:"result"`
}

// APIError is a non-OK Telegram Bot API reply.
type APIError struct {
	Code        int
	Description string
}

func (e *APIError) Error() string {
	if e.Description != "" {
		return fmt.Sprintf("telegram: %s", e.Description)
	}
	return fmt.Sprintf("telegram: HTTP %d", e.Code)
}

func (c *Client) baseURL() string {
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return "https://api.telegram.org"
}

func (c *Client) call(ctx context.Context, method string, payload any) (json.RawMessage, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	url := fmt.Sprintf("%s/bot%s/%s", c.baseURL(), c.Token, method)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "itsaplan-bot/1")
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var out apiResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("telegram: HTTP %d", res.StatusCode)
	}
	if !out.OK {
		code := out.ErrorCode
		if code == 0 {
			code = res.StatusCode
		}
		return nil, &APIError{Code: code, Description: out.Description}
	}
	return out.Result, nil
}

// GetUpdates long-polls for updates.
func (c *Client) GetUpdates(ctx context.Context, offset int64, timeout time.Duration) ([]Update, error) {
	payload := map[string]any{"offset": offset, "timeout": int(timeout.Seconds()), "allowed_updates": []string{"message"}}
	raw, err := c.call(ctx, "getUpdates", payload)
	if err != nil {
		return nil, err
	}
	var updates []Update
	if err := json.Unmarshal(raw, &updates); err != nil {
		return nil, err
	}
	return updates, nil
}

// SendMessage sends plain text to a chat. Plain text has no parse_mode, so
// user content cannot inject Telegram markup.
func (c *Client) SendMessage(ctx context.Context, chatID int64, text string) error {
	clean := Truncate(SanitizeText(text), maxMessageRunes)
	_, err := c.call(ctx, "sendMessage", map[string]any{
		"chat_id":                  chatID,
		"text":                     clean,
		"link_preview_options":     map[string]any{"is_disabled": true},
		"disable_web_page_preview": true,
	})
	return err
}

// SendMessageHTML sends HTML-formatted text. Callers must escape every
// user-controlled value with EscapeHTML first.
func (c *Client) SendMessageHTML(ctx context.Context, chatID int64, html string) error {
	clean := Truncate(html, maxMessageRunes)
	_, err := c.call(ctx, "sendMessage", map[string]any{
		"chat_id":                  chatID,
		"text":                     clean,
		"parse_mode":               "HTML",
		"link_preview_options":     map[string]any{"is_disabled": true},
		"disable_web_page_preview": true,
	})
	return err
}

// GetMe validates the bot token and returns the bot's username.
func (c *Client) GetMe(ctx context.Context) (string, error) {
	raw, err := c.call(ctx, "getMe", map[string]any{})
	if err != nil {
		return "", err
	}
	var me struct {
		Username string `json:"username"`
	}
	if err := json.Unmarshal(raw, &me); err != nil {
		return "", err
	}
	return me.Username, nil
}

// BotCommand is one entry of the Telegram command menu.
type BotCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// SetMyCommands publishes the bot command menu. Callers treat failures as
// best effort.
func (c *Client) SetMyCommands(ctx context.Context, commands []BotCommand) error {
	_, err := c.call(ctx, "setMyCommands", map[string]any{"commands": commands})
	return err
}

// EscapeHTML escapes text for parse_mode HTML.
func EscapeHTML(s string) string {
	return strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
	).Replace(s)
}

// SanitizeText removes NUL and control characters that break Telegram
// rendering, keeping newlines, tabs and carriage returns.
func SanitizeText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t' || r == '\r':
			b.WriteRune(r)
		case r == 0 || (r < 0x20 && r != '\n') || r == 0x7f:
			continue
		default:
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// Truncate cuts text to at most max runes, appending an ellipsis when cut.
func Truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	runes := []rune(s)
	return string(runes[:max-1]) + "…"
}
