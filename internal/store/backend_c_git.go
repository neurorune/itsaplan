package store

import (
	"context"
	"strings"
)

// UserSyncedRepositoriesForHost lists repositories this user can see that are
// connected through a provider host, grouped by repository.
func (s *Store) UserSyncedRepositoriesForHost(ctx context.Context, userID, baseURL string) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT DISTINCT COALESCE(NULLIF(r.external_id,''),r.full_name),
		r.full_name,r.provider,COALESCE(NULLIF(r.web_url,''),''),p.id,p.name
		FROM git_repository r
		JOIN project p ON p.id=r.project_id
		JOIN project_member pm ON pm.project_id=p.id AND pm.user_id=$1
		LEFT JOIN git_provider_connection c ON c.id=r.connection_id
		WHERE c.base_url=$2
		ORDER BY lower(r.full_name), p.name`, userID, baseURL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	order := []string{}
	byKey := map[string]map[string]any{}
	projects := map[string][]map[string]any{}
	for rows.Next() {
		var key, fullName, provider, webURL, projectName string
		var projectID int
		if err := rows.Scan(&key, &fullName, &provider, &webURL, &projectID, &projectName); err != nil {
			return nil, err
		}
		if webURL == "" {
			webURL = strings.TrimRight(baseURL, "/") + "/" + fullName
		}
		if _, ok := byKey[key]; !ok {
			byKey[key] = map[string]any{
				"externalId": key, "fullName": fullName, "webUrl": webURL,
				"provider": provider,
			}
			order = append(order, key)
		}
		projects[key] = append(projects[key], map[string]any{"id": projectID, "name": projectName})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, key := range order {
		item := byKey[key]
		item["projects"] = projects[key]
		out = append(out, item)
	}
	return out, nil
}
