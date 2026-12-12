// Package bot runs the Telegram bot: account linking and read-only issue access.
package bot

import (
	"context"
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

// New builds a bot. It returns nil when no token is configured.
func New(cfg *config.Config, st *store.Store, log *slog.Logger) *Bot {
	if strings.TrimSpace(cfg.TelegramToken) == "" {
		return nil
	}
	return &Bot{cfg: cfg, st: st, log: log, tg: telegram.New(cfg.TelegramToken)}
}

// Run polls until the context is canceled.
func (b *Bot) Run(ctx context.Context) {
	if b == nil {
		return
	}
	b.log.Info("telegram bot polling")
	var offset int64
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
		b.reply(ctx, chatID, "Hi! This is the "+b.cfg.AppName+" bot.\n\nConnect your account from Settings → Notifications, then open the link it gives you.\n\nCommands: /issues, /issue KEY-1, /help")
	case "/help":
		b.reply(ctx, chatID, b.cfg.AppName+" bot\n\n/issues — your open issues\n/issue KEY-12 — details for one issue\n/help — this message")
	case "/issues":
		b.listIssues(ctx, chatID)
	case "/issue":
		if len(fields) < 2 {
			b.reply(ctx, chatID, "Usage: /issue KEY-12")
			return
		}
		b.showIssue(ctx, chatID, fields[1])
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
