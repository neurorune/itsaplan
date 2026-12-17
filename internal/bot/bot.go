// Package bot runs the Telegram bot: account linking and read-only issue access.
package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/config"
	"github.com/neurorune/itsaplan/internal/store"
	"github.com/neurorune/itsaplan/internal/telegram"
)

// Bot long-polls Telegram and answers commands.
type Bot struct {
	cfg *config.Config
	st  *store.Store
	log *slog.Logger
	tg  *telegram.Client
}

// New builds a bot. The token may also come from god:telegram-settings, so a
// nil client here is resolved again in Run.
func New(cfg *config.Config, st *store.Store, log *slog.Logger) *Bot {
	b := &Bot{cfg: cfg, st: st, log: log}
	if tok := strings.TrimSpace(cfg.TelegramToken); tok != "" {
		b.tg = telegram.New(tok)
	}
	return b
}

// resolveToken prefers the environment and falls back to the admin setting.
func resolveToken(ctx context.Context, st *store.Store, cfg *config.Config) string {
	if tok := strings.TrimSpace(cfg.TelegramToken); tok != "" {
		return tok
	}
	raw, err := st.Setting(ctx, "god:telegram-settings")
	if err != nil || raw == nil {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	for _, k := range []string{"botToken", "token", "telegramBotToken"} {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// Run polls until the context is canceled.
func (b *Bot) Run(ctx context.Context) {
	if b == nil {
		return
	}
	if b.tg == nil {
		if tok := resolveToken(ctx, b.st, b.cfg); tok != "" {
			b.tg = telegram.New(tok)
		}
	}
	if b.tg == nil {
		b.log.Warn("telegram bot disabled: no bot token configured")
		return
	}
	b.registerCommands(ctx)
	b.log.Info("telegram bot polling")
	offset := b.st.TelegramBotOffset(ctx)
	backoff := time.Second
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		updates, err := b.tg.GetUpdates(ctx, offset, 30*time.Second)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			b.log.Warn("telegram getUpdates", "err", err)
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return
			}
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
		}
		backoff = time.Second
		for _, u := range updates {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			if u.Message != nil {
				b.handle(ctx, u)
			}
		}
		if len(updates) > 0 {
			if err := b.st.SetTelegramBotOffset(ctx, offset); err != nil {
				b.log.Warn("save telegram offset", "err", err)
			}
		}
	}
}

func (b *Bot) registerCommands(ctx context.Context) {
	commands := []telegram.BotCommand{
		{Command: "issues", Description: "Your open assigned issues"},
		{Command: "issue", Description: "Details for one issue: /issue KEY-12"},
		{Command: "search", Description: "Search issues: /search login bug"},
		{Command: "unlink", Description: "Disconnect this Telegram chat"},
		{Command: "help", Description: "Show the command list"},
	}
	callCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := b.tg.SetMyCommands(callCtx, commands); err != nil {
		b.log.Debug("telegram setMyCommands", "err", err)
	}
}

func (b *Bot) handle(ctx context.Context, u telegram.Update) {
	m := u.Message
	chatID := m.Chat.ID
	text := strings.TrimSpace(m.Text)
	username, firstName := "", ""
	if m.From != nil {
		username, firstName = m.From.Username, m.From.FirstName
	}
	if text == "" {
		return
	}
	fields := strings.Fields(text)
	cmd := strings.ToLower(strings.SplitN(fields[0], "@", 2)[0])
	switch cmd {
	case "/start":
		if len(fields) > 1 {
			userID, err := b.st.ConfirmTelegramLink(ctx, fields[1], chatID, username, firstName)
			if err != nil {
				b.reply(ctx, chatID, "That link code is not valid or has expired. Generate a new one from Settings → Notifications.")
				return
			}
			user, _ := b.st.UserByID(ctx, userID)
			name := "there"
			if user != nil && user.Name != "" {
				name = user.Name
			}
			b.reply(ctx, chatID, fmt.Sprintf("Connected, %s. You will get notifications here. Try /issues or /help.", name))
			return
		}
		b.reply(ctx, chatID, "Hi! This is the "+b.cfg.AppName+" bot.\n\nConnect your account from Settings → Notifications, then open the link it gives you.\n\nCommands: /issues, /issue KEY-1, /search, /unlink, /help")
	case "/help":
		b.reply(ctx, chatID, b.cfg.AppName+" bot\n\n/issues — your open issues\n/issue KEY-12 — details for one issue\n/search <text> — search issues you can see\n/unlink — disconnect this chat\n/help — this message")
	case "/issues":
		b.listIssues(ctx, chatID)
	case "/issue":
		if len(fields) < 2 {
			b.reply(ctx, chatID, "Usage: /issue KEY-12")
			return
		}
		b.showIssue(ctx, chatID, fields[1])
	case "/search":
		query := strings.TrimSpace(strings.TrimPrefix(text, fields[0]))
		if query == "" {
			b.reply(ctx, chatID, "Usage: /search <text>")
			return
		}
		b.searchIssues(ctx, chatID, query)
	case "/unlink":
		user, err := b.st.UserByTelegramChat(ctx, chatID)
		if err != nil {
			b.reply(ctx, chatID, "This chat is not connected to an account.")
			return
		}
		if err := b.st.UnlinkTelegram(ctx, user.ID); err != nil {
			b.reply(ctx, chatID, "Could not disconnect right now. Try again later.")
			return
		}
		b.reply(ctx, chatID, "Disconnected. You will no longer get notifications here.")
	default:
		b.reply(ctx, chatID, "Unknown command. Try /help.")
	}
}

func (b *Bot) reply(ctx context.Context, chatID int64, text string) {
	if err := b.tg.SendMessage(ctx, chatID, text); err != nil {
		b.log.Warn("telegram send", "err", err)
	}
}

func (b *Bot) projectsFor(ctx context.Context, user *store.User) []store.Project {
	var out []store.Project
	workspaces, _ := b.st.Workspaces(ctx, user.ID, false)
	for _, ws := range workspaces {
		projects, _ := b.st.ProjectsForUser(ctx, ws.ID, user.ID, b.st.IsWorkspaceManager(ctx, ws.ID, user.ID))
		out = append(out, projects...)
	}
	return out
}

func (b *Bot) listIssues(ctx context.Context, chatID int64) {
	user, err := b.st.UserByTelegramChat(ctx, chatID)
	if err != nil {
		b.reply(ctx, chatID, "Connect your account first: Settings → Notifications → Telegram.")
		return
	}
	var lines []string
	for _, p := range b.projectsFor(ctx, user) {
		issues, err := b.st.ListIssues(ctx, store.IssueFilter{ProjectID: p.ID, AssigneeID: &user.ID, Limit: 10, Order: "priority"})
		if err != nil {
			continue
		}
		for _, x := range issues {
			if x.StateType == "completed" || x.StateType == "canceled" {
				continue
			}
			lines = append(lines, fmt.Sprintf("• %s %s", x.Key, x.Title))
		}
	}
	if len(lines) == 0 {
		b.reply(ctx, chatID, "You have no open assigned issues. Nice.")
		return
	}
	if len(lines) > 20 {
		lines = lines[:20]
	}
	b.reply(ctx, chatID, "Your open issues:\n\n"+strings.Join(lines, "\n"))
}

func (b *Bot) searchIssues(ctx context.Context, chatID int64, query string) {
	user, err := b.st.UserByTelegramChat(ctx, chatID)
	if err != nil {
		b.reply(ctx, chatID, "Connect your account first: Settings → Notifications → Telegram.")
		return
	}
	var lines []string
	for _, p := range b.projectsFor(ctx, user) {
		issues, err := b.st.ListIssues(ctx, store.IssueFilter{ProjectID: p.ID, Search: query, Limit: 5, Order: "updated"})
		if err != nil {
			continue
		}
		for _, x := range issues {
			lines = append(lines, fmt.Sprintf("• %s %s (%s)", x.Key, x.Title, x.ColumnName))
			if len(lines) >= 12 {
				break
			}
		}
		if len(lines) >= 12 {
			break
		}
	}
	if len(lines) == 0 {
		b.reply(ctx, chatID, "No issues matched \""+query+"\".")
		return
	}
	b.reply(ctx, chatID, "Search results for \""+query+"\":\n\n"+strings.Join(lines, "\n"))
}

func (b *Bot) showIssue(ctx context.Context, chatID int64, ref string) {
	user, err := b.st.UserByTelegramChat(ctx, chatID)
	if err != nil {
		b.reply(ctx, chatID, "Connect your account first: Settings → Notifications → Telegram.")
		return
	}
	parts := strings.SplitN(ref, "-", 2)
	if len(parts) != 2 {
		b.reply(ctx, chatID, "Use a key like ABC-12.")
		return
	}
	seq, err := strconv.Atoi(parts[1])
	if err != nil {
		b.reply(ctx, chatID, "Use a key like ABC-12.")
		return
	}
	for _, p := range b.projectsFor(ctx, user) {
		if !strings.EqualFold(p.Key, parts[0]) {
			continue
		}
		x, err := b.st.IssueByNumber(ctx, p.ID, seq)
		if err != nil {
			continue
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, "%s · %s\n\n%s\n\nState: %s", x.Key, p.Name, x.Title, x.ColumnName)
		if x.Priority != nil {
			fmt.Fprintf(&sb, "\nPriority: %s", *x.Priority)
		}
		if x.Description != "" {
			desc := x.Description
			if len(desc) > 600 {
				desc = desc[:600] + "…"
			}
			fmt.Fprintf(&sb, "\n\n%s", desc)
		}
		fmt.Fprintf(&sb, "\n\n%s/issues/%d", b.cfg.AppURL, x.ID)
		b.reply(ctx, chatID, sb.String())
		return
	}
	b.reply(ctx, chatID, "Issue not found.")
}
