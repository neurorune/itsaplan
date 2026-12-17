package store

import "context"

// FavoriteRow is one entry of a user's favorites list in a workspace.
type FavoriteRow struct {
	ID           int
	WorkspaceID  int
	FolderID     *int
	Position     int
	IssueID      *int
	BoardID      *int
	InitiativeID *int
	ViewID       *int
	DocumentID   *int
}

// FavoriteFolderRow is a folder holding some of a user's favorites.
type FavoriteFolderRow struct {
	ID          int
	WorkspaceID int
	Name        string
	Position    int
}

const favoriteCols = `id,workspace_id,folder_id,position,issue_id,board_id,initiative_id,view_id,document_id`

func scanFavorite(row Scanner) (*FavoriteRow, error) {
	var f FavoriteRow
	err := row.Scan(&f.ID, &f.WorkspaceID, &f.FolderID, &f.Position, &f.IssueID, &f.BoardID,
		&f.InitiativeID, &f.ViewID, &f.DocumentID)
	return &f, err
}

// SyncFavorites pulls the caller's per-entity stars into the favorites list and
// drops entries whose star is gone, so the sidebar lists what the star buttons set.
func (s *Store) SyncFavorites(ctx context.Context, userID string, workspaceID int) error {
	inserts := []string{
		`INSERT INTO favorite(user_id,workspace_id,issue_id,position)
		 SELECT $1,$2,f.issue_id,(SELECT COALESCE(max(position),0)+1000 FROM favorite WHERE user_id=$1 AND workspace_id=$2)
		 FROM issue_favorite f
		 JOIN issue i ON i.id=f.issue_id JOIN project p ON p.id=i.project_id JOIN team t ON t.id=p.team_id
		 WHERE f.user_id=$1 AND t.workspace_id=$2
		   AND NOT EXISTS (SELECT 1 FROM favorite x WHERE x.user_id=$1 AND x.issue_id=f.issue_id)`,
		`INSERT INTO favorite(user_id,workspace_id,board_id,position)
		 SELECT $1,$2,f.board_id,(SELECT COALESCE(max(position),0)+1000 FROM favorite WHERE user_id=$1 AND workspace_id=$2)
		 FROM board_favorite f JOIN board b ON b.id=f.board_id
		 WHERE f.user_id=$1 AND b.workspace_id=$2
		   AND NOT EXISTS (SELECT 1 FROM favorite x WHERE x.user_id=$1 AND x.board_id=f.board_id)`,
		`INSERT INTO favorite(user_id,workspace_id,initiative_id,position)
		 SELECT $1,$2,f.initiative_id,(SELECT COALESCE(max(position),0)+1000 FROM favorite WHERE user_id=$1 AND workspace_id=$2)
		 FROM initiative_favorite f
		 JOIN initiative x ON x.id=f.initiative_id JOIN project p ON p.id=x.project_id JOIN team t ON t.id=p.team_id
		 WHERE f.user_id=$1 AND t.workspace_id=$2
		   AND NOT EXISTS (SELECT 1 FROM favorite y WHERE y.user_id=$1 AND y.initiative_id=f.initiative_id)`,
		`INSERT INTO favorite(user_id,workspace_id,view_id,position)
		 SELECT $1,$2,f.view_id,(SELECT COALESCE(max(position),0)+1000 FROM favorite WHERE user_id=$1 AND workspace_id=$2)
		 FROM project_view_preference f
		 JOIN project_view v ON v.id=f.view_id JOIN project p ON p.id=v.project_id JOIN team t ON t.id=p.team_id
		 WHERE f.user_id=$1 AND f.is_favorite AND t.workspace_id=$2
		   AND NOT EXISTS (SELECT 1 FROM favorite x WHERE x.user_id=$1 AND x.view_id=f.view_id)`,
		`INSERT INTO favorite(user_id,workspace_id,document_id,position)
		 SELECT $1,$2,f.document_id,(SELECT COALESCE(max(position),0)+1000 FROM favorite WHERE user_id=$1 AND workspace_id=$2)
		 FROM document_favorite f JOIN project_document d ON d.id=f.document_id
		 WHERE f.user_id=$1 AND d.workspace_id=$2
		   AND NOT EXISTS (SELECT 1 FROM favorite x WHERE x.user_id=$1 AND x.document_id=f.document_id)`,
	}
	for _, q := range inserts {
		if _, err := s.Pool.Exec(ctx, q, userID, workspaceID); err != nil {
			return err
		}
	}
	cleanups := []string{
		`DELETE FROM favorite WHERE user_id=$1 AND workspace_id=$2 AND issue_id IS NOT NULL
		 AND NOT EXISTS (SELECT 1 FROM issue_favorite f WHERE f.issue_id=favorite.issue_id AND f.user_id=$1)`,
		`DELETE FROM favorite WHERE user_id=$1 AND workspace_id=$2 AND board_id IS NOT NULL
		 AND NOT EXISTS (SELECT 1 FROM board_favorite f WHERE f.board_id=favorite.board_id AND f.user_id=$1)`,
		`DELETE FROM favorite WHERE user_id=$1 AND workspace_id=$2 AND initiative_id IS NOT NULL
		 AND NOT EXISTS (SELECT 1 FROM initiative_favorite f WHERE f.initiative_id=favorite.initiative_id AND f.user_id=$1)`,
		`DELETE FROM favorite WHERE user_id=$1 AND workspace_id=$2 AND view_id IS NOT NULL
		 AND NOT EXISTS (SELECT 1 FROM project_view_preference f WHERE f.view_id=favorite.view_id AND f.user_id=$1 AND f.is_favorite)`,
		`DELETE FROM favorite WHERE user_id=$1 AND workspace_id=$2 AND document_id IS NOT NULL
		 AND NOT EXISTS (SELECT 1 FROM document_favorite f WHERE f.document_id=favorite.document_id AND f.user_id=$1)`,
	}
	for _, q := range cleanups {
		if _, err := s.Pool.Exec(ctx, q, userID, workspaceID); err != nil {
			return err
		}
	}
	return nil
}

// FavoritesForUser lists the user's favorites in a workspace in their order.
func (s *Store) FavoritesForUser(ctx context.Context, userID string, workspaceID int) ([]FavoriteRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+favoriteCols+` FROM favorite
		WHERE user_id=$1 AND workspace_id=$2 ORDER BY position,id`, userID, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FavoriteRow{}
	for rows.Next() {
		f, err := scanFavorite(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *f)
	}
	return out, rows.Err()
}

// FavoriteByID loads one of the user's favorites.
func (s *Store) FavoriteByID(ctx context.Context, id int, userID string) (*FavoriteRow, error) {
	return scanFavorite(s.Pool.QueryRow(ctx, `SELECT `+favoriteCols+` FROM favorite WHERE id=$1 AND user_id=$2`, id, userID))
}

// FavoriteFoldersForUser lists the user's folders in a workspace in their order.
func (s *Store) FavoriteFoldersForUser(ctx context.Context, userID string, workspaceID int) ([]FavoriteFolderRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,workspace_id,name,position FROM favorite_folder
		WHERE user_id=$1 AND workspace_id=$2 ORDER BY position,id`, userID, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FavoriteFolderRow{}
	for rows.Next() {
		var f FavoriteFolderRow
		if err := rows.Scan(&f.ID, &f.WorkspaceID, &f.Name, &f.Position); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// FavoriteFolderByID loads one of the user's folders.
func (s *Store) FavoriteFolderByID(ctx context.Context, id int, userID string) (*FavoriteFolderRow, error) {
	var f FavoriteFolderRow
	err := s.Pool.QueryRow(ctx, `SELECT id,workspace_id,name,position FROM favorite_folder WHERE id=$1 AND user_id=$2`,
		id, userID).Scan(&f.ID, &f.WorkspaceID, &f.Name, &f.Position)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// SetFavoritePlace sets a favorite's folder and order.
func (s *Store) SetFavoritePlace(ctx context.Context, id int, folderID *int, position int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE favorite SET folder_id=$2,position=$3 WHERE id=$1`, id, NullInt(folderID), position)
	return err
}

// SetFavoriteFolderPosition sets a folder's order.
func (s *Store) SetFavoriteFolderPosition(ctx context.Context, id, position int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE favorite_folder SET position=$2 WHERE id=$1`, id, position)
	return err
}

// CreateFavoriteFolder adds a folder at the top of the list.
func (s *Store) CreateFavoriteFolder(ctx context.Context, userID string, workspaceID int, name string) (*FavoriteFolderRow, error) {
	var f FavoriteFolderRow
	err := s.Pool.QueryRow(ctx, `INSERT INTO favorite_folder(user_id,workspace_id,name,position)
		VALUES($1,$2,$3,(SELECT COALESCE(min(position),0)-1 FROM favorite_folder WHERE user_id=$1 AND workspace_id=$2))
		RETURNING id,workspace_id,name,position`, userID, workspaceID, name).
		Scan(&f.ID, &f.WorkspaceID, &f.Name, &f.Position)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// RenameFavoriteFolder renames one of the user's folders.
func (s *Store) RenameFavoriteFolder(ctx context.Context, id int, userID, name string) (*FavoriteFolderRow, error) {
	var f FavoriteFolderRow
	err := s.Pool.QueryRow(ctx, `UPDATE favorite_folder SET name=$3 WHERE id=$1 AND user_id=$2
		RETURNING id,workspace_id,name,position`, id, userID, name).
		Scan(&f.ID, &f.WorkspaceID, &f.Name, &f.Position)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// DeleteFavoriteFolder removes a folder; its favorites stay in the list.
func (s *Store) DeleteFavoriteFolder(ctx context.Context, id int, userID string) error {
	folder, err := s.FavoriteFolderByID(ctx, id, userID)
	if err != nil {
		return err
	}
	rows, err := s.FavoritesForUser(ctx, userID, folder.WorkspaceID)
	if err != nil {
		return err
	}
	position := folder.Position
	for _, row := range rows {
		if row.FolderID != nil && *row.FolderID == id {
			if _, err := s.Pool.Exec(ctx, `UPDATE favorite SET folder_id=NULL,position=$2 WHERE id=$1`, row.ID, position); err != nil {
				return err
			}
			position++
		}
	}
	_, err = s.Pool.Exec(ctx, `DELETE FROM favorite_folder WHERE id=$1 AND user_id=$2`, id, userID)
	return err
}

// ClearFavorites empties a user's favorite list in a workspace, and their stars.
func (s *Store) ClearFavorites(ctx context.Context, userID string, workspaceID int) error {
	stmts := []string{
		`DELETE FROM issue_favorite WHERE user_id=$1 AND issue_id IN (SELECT i.id FROM issue i JOIN project p ON p.id=i.project_id JOIN team t ON t.id=p.team_id WHERE t.workspace_id=$2)`,
		`DELETE FROM board_favorite WHERE user_id=$1 AND board_id IN (SELECT id FROM board WHERE workspace_id=$2)`,
		`DELETE FROM initiative_favorite WHERE user_id=$1 AND initiative_id IN (SELECT x.id FROM initiative x JOIN project p ON p.id=x.project_id JOIN team t ON t.id=p.team_id WHERE t.workspace_id=$2)`,
		`UPDATE project_view_preference SET is_favorite=false WHERE user_id=$1 AND view_id IN (SELECT v.id FROM project_view v JOIN project p ON p.id=v.project_id JOIN team t ON t.id=p.team_id WHERE t.workspace_id=$2)`,
		`DELETE FROM document_favorite WHERE user_id=$1 AND document_id IN (SELECT id FROM project_document WHERE workspace_id=$2)`,
		`DELETE FROM favorite WHERE user_id=$1 AND workspace_id=$2`,
		`DELETE FROM favorite_folder WHERE user_id=$1 AND workspace_id=$2`,
	}
	for _, q := range stmts {
		if _, err := s.Pool.Exec(ctx, q, userID, workspaceID); err != nil {
			return err
		}
	}
	return nil
}
