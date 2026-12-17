package store

import (
	"context"
	"fmt"
	"time"
)

// InitiativeFeedPage reads one page of an initiative's activity feed, newest
// first: the initiative's own events and the activity of its linked issues.
func (s *Store) InitiativeFeedPage(ctx context.Context, initiativeID int, before *time.Time, beforeID, limit int) ([]Activity, bool, error) {
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	q := `SELECT a.id,a.issue_id,a.initiative_id,a.kind,a.reply_to_id,a.actor_user_id,a.actor_name,a.actor_source,
		a.body,a.action,a.payload,a.edited_at,a.created_at
		FROM issue_activity a LEFT JOIN issue i ON i.id=a.issue_id
		WHERE (a.initiative_id=$1 OR i.initiative_id=$1)`
	args := []any{initiativeID}
	if before != nil {
		args = append(args, *before, beforeID)
		q += fmt.Sprintf(` AND (a.created_at < $%d OR (a.created_at = $%d AND a.id < $%d))`, len(args)-1, len(args)-1, len(args))
	}
	args = append(args, limit+1)
	q += fmt.Sprintf(` ORDER BY a.created_at DESC, a.id DESC LIMIT $%d`, len(args))
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	out := []Activity{}
	for rows.Next() {
		var a Activity
		var payload []byte
		if err := rows.Scan(&a.ID, &a.IssueID, &a.InitiativeID, &a.Kind, &a.ReplyToID, &a.ActorUserID, &a.ActorName,
			&a.ActorSource, &a.Body, &a.Action, &payload, &a.EditedAt, &a.CreatedAt); err != nil {
			return nil, false, err
		}
		a.Payload = map[string]any{}
		DecodeJSON(payload, &a.Payload)
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(out) > limit
	if hasMore {
		out = out[:limit]
	}
	return out, hasMore, nil
}
