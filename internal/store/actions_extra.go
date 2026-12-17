package store

import "context"

// ReorderIssueActions stores the order of a project's saved actions.
func (s *Store) ReorderIssueActions(ctx context.Context, projectID int, ids []int) error {
	for i, id := range ids {
		if _, err := s.Pool.Exec(ctx, `UPDATE issue_saved_action SET position=$3 WHERE id=$1 AND project_id=$2`, id, projectID, i); err != nil {
			return err
		}
	}
	return nil
}
