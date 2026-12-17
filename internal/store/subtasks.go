package store

import (
	"context"
	"fmt"
	"strings"
)

// Subtasks are issues carrying a parent's id in parent_id. The helpers below
// keep the walks inside the parent's project, as upstream does: a subtask an
// old import left in another project is not touched by a cascade.

// SubtaskIDs lists the direct subtasks of an issue in the same project,
// archived ones included, by issue number.
func (s *Store) SubtaskIDs(ctx context.Context, projectID, issueID int) ([]int, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id FROM issue
		WHERE parent_id=$1 AND project_id=$2 ORDER BY sequence_number,id`, issueID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int{}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// SubtreeIDs returns issueID and every issue under it in the same project,
// archived ones included.
func (s *Store) SubtreeIDs(ctx context.Context, projectID, issueID int) ([]int, error) {
	rows, err := s.Pool.Query(ctx, `WITH RECURSIVE tree(id) AS (
			SELECT id FROM issue WHERE id=$1 AND project_id=$2
			UNION
			SELECT i.id FROM issue i JOIN tree t ON i.parent_id=t.id WHERE i.project_id=$2)
		SELECT id FROM tree`, issueID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int{}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func placeholders(n int) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = fmt.Sprintf("$%d", i+1)
	}
	return strings.Join(parts, ",")
}

func intArgs(ids []int) []any {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return args
}

// attachmentKeysForIssues lists the storage keys held by the given issues.
func (s *Store) attachmentKeysForIssues(ctx context.Context, ids []int) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.Pool.Query(ctx, `SELECT storage_key FROM issue_attachment WHERE issue_id IN (`+
		placeholders(len(ids))+`)`, intArgs(ids)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		out = append(out, key)
	}
	return out, rows.Err()
}

// CascadeDeleteSubtree deletes every issue under issueID (not issueID itself)
// in the same project and returns the attachment storage keys it removed, for
// the caller to purge. Children outside the project are detached first, as
// upstream's ON DELETE SET NULL would leave them.
func (s *Store) CascadeDeleteSubtree(ctx context.Context, projectID, issueID int) ([]string, error) {
	ids, err := s.SubtreeIDs(ctx, projectID, issueID)
	if err != nil {
		return nil, err
	}
	descendants := make([]int, 0, len(ids))
	for _, id := range ids {
		if id != issueID {
			descendants = append(descendants, id)
		}
	}
	keys, err := s.attachmentKeysForIssues(ctx, descendants)
	if err != nil {
		return nil, err
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE issue SET parent_id=NULL,updated_at=now()
		WHERE parent_id=$1 AND project_id<>$2`, issueID, projectID); err != nil {
		return nil, err
	}
	if len(descendants) == 0 {
		return keys, nil
	}
	_, err = s.Pool.Exec(ctx, `DELETE FROM issue WHERE id IN (`+placeholders(len(descendants))+`)`,
		intArgs(descendants)...)
	return keys, err
}

// CascadeArchiveSubtree archives or restores every issue under issueID in the
// same project. A restore clears archived_at on all of them, so a subtask
// archived on its own comes back too, as upstream does.
func (s *Store) CascadeArchiveSubtree(ctx context.Context, projectID, issueID int, archived bool) error {
	ids, err := s.SubtreeIDs(ctx, projectID, issueID)
	if err != nil {
		return err
	}
	descendants := make([]int, 0, len(ids))
	for _, id := range ids {
		if id != issueID {
			descendants = append(descendants, id)
		}
	}
	if len(descendants) == 0 {
		return nil
	}
	if archived {
		_, err = s.Pool.Exec(ctx, `UPDATE issue SET archived_at=now(),updated_at=now()
			WHERE id IN (`+placeholders(len(descendants))+`)`, intArgs(descendants)...)
	} else {
		_, err = s.Pool.Exec(ctx, `UPDATE issue SET archived_at=NULL,updated_at=now()
			WHERE id IN (`+placeholders(len(descendants))+`)`, intArgs(descendants)...)
	}
	return err
}
