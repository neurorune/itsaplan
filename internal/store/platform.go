package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"
)

// TelegramAccount is a linked chat for a user.
type TelegramAccount struct {
	UserID    string    `json:"userId"`
	ChatID    int64     `json:"chatId"`
	Username  *string   `json:"username,omitempty"`
	FirstName *string   `json:"firstName,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// TelegramNotification is a queued inbox item with the recipient chat.
type TelegramNotification struct {
	ID          int    `json:"id"`
	ChatID      int64  `json:"chatId"`
	UserID      string `json:"userId"`
	Type        string `json:"type"`
	ActorName   string `json:"actorName"`
	IssueTitle  string `json:"issueTitle"`
	IssueKey    string `json:"issueKey"`
	ProjectName string `json:"projectName"`
}

// CreateTelegramLink issues a short-lived link code for the user.
func (s *Store) CreateTelegramLink(ctx context.Context, userID string) (string, time.Time, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", time.Time{}, err
	}
	code := hex.EncodeToString(buf)
	expires := time.Now().Add(15 * time.Minute)
	_, err := s.Pool.Exec(ctx, `INSERT INTO user_telegram_account(user_id,chat_id,link_code,link_code_expires_at)
		VALUES($1,0,$2,$3)
		ON CONFLICT (user_id) DO UPDATE SET link_code=$2, link_code_expires_at=$3`, userID, code, expires)
	if err != nil {
		return "", time.Time{}, err
	}
	return code, expires, nil
}

// TelegramAccountFor returns a user's linked chat, if any.
func (s *Store) TelegramAccountFor(ctx context.Context, userID string) (*TelegramAccount, error) {
	var a TelegramAccount
	err := s.Pool.QueryRow(ctx, `SELECT user_id,chat_id,username,first_name,created_at
		FROM user_telegram_account WHERE user_id=$1 AND chat_id<>0`, userID).
		Scan(&a.UserID, &a.ChatID, &a.Username, &a.FirstName, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// UserByTelegramChat finds the user linked to a Telegram chat.
func (s *Store) UserByTelegramChat(ctx context.Context, chatID int64) (*User, error) {
	var userID string
	if err := s.Pool.QueryRow(ctx, `SELECT user_id FROM user_telegram_account WHERE chat_id=$1`, chatID).Scan(&userID); err != nil {
		return nil, err
	}
	return s.UserByID(ctx, userID)
}

// ConfirmTelegramLink redeems a link code for a chat.
func (s *Store) ConfirmTelegramLink(ctx context.Context, code string, chatID int64, username, firstName string) (string, error) {
	var userID string
	err := s.Pool.QueryRow(ctx, `SELECT user_id FROM user_telegram_account
		WHERE link_code=$1 AND link_code_expires_at > now()`, code).Scan(&userID)
	if err != nil {
		return "", errors.New("invalid link code")
	}
	var conflict string
	if err := s.Pool.QueryRow(ctx, `SELECT user_id FROM user_telegram_account
		WHERE chat_id=$1 AND user_id<>$2`, chatID, userID).Scan(&conflict); err == nil && conflict != "" {
		return "", errors.New("this Telegram account is already linked to someone else")
	}
	_, err = s.Pool.Exec(ctx, `UPDATE user_telegram_account SET chat_id=$2, username=NULLIF($3,''), first_name=NULLIF($4,''),
		link_code=NULL, link_code_expires_at=NULL, created_at=now() WHERE user_id=$1`, userID, chatID, username, firstName)
	if err != nil {
		return "", err
	}
	return userID, nil
}

// UnlinkTelegram removes a user's Telegram connection.
func (s *Store) UnlinkTelegram(ctx context.Context, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM user_telegram_account WHERE user_id=$1`, userID)
	return err
}

// PendingTelegramNotifications lists recent notifications that have not been sent to Telegram.
func (s *Store) PendingTelegramNotifications(ctx context.Context, limit int) ([]TelegramNotification, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.Pool.Query(ctx, `SELECT n.id,t.chat_id,n.user_id,n.type,COALESCE(n.actor_name,''),
		COALESCE(i.title,''),COALESCE(p.key||'-'||i.sequence_number,''),COALESCE(p.name,'')
		FROM notification n
		JOIN user_telegram_account t ON t.user_id=n.user_id AND t.chat_id<>0
		LEFT JOIN issue i ON i.id=n.issue_id
		LEFT JOIN project p ON p.id=n.project_id
		WHERE n.telegram_sent_at IS NULL AND n.created_at > datetime('now','-2 days')
		ORDER BY n.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TelegramNotification{}
	for rows.Next() {
		var n TelegramNotification
		if err := rows.Scan(&n.ID, &n.ChatID, &n.UserID, &n.Type, &n.ActorName, &n.IssueTitle, &n.IssueKey, &n.ProjectName); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// MarkTelegramSent marks a notification as pushed to Telegram.
func (s *Store) MarkTelegramSent(ctx context.Context, id int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE notification SET telegram_sent_at=now() WHERE id=$1`, id)
	return err
}
