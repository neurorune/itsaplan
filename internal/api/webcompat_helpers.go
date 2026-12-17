package api

// webPermissionResources mirrors the upstream permission matrix resources.
var webPermissionResources = []string{
	"work_items", "initiatives", "global_initiatives", "cycles", "team_cycles",
	"dashboards", "documents", "views", "members_invite", "members_manage",
	"states", "issue_types", "labels", "ai_agents", "agent_schedules",
	"integrations", "agent_skills", "agent_tools", "agent_usage", "custom_fields",
	"issue_templates", "workflow_config", "actions", "webhooks", "repositories",
	"note_boards", "danger_zone", "import_export",
}

// webFullPermissions grants the resolved owner/manager matrix; per-role
// overrides are enforced by the individual handlers.
func webFullPermissions() map[string]any {
	out := make(map[string]any, len(webPermissionResources))
	for _, key := range webPermissionResources {
		out[key] = map[string]any{"create": true, "edit": true, "read": true, "delete": true}
	}
	return out
}

// webPage wraps a list in the page envelope the upstream web app reads.
func webPage(items any, total, page, pageSize int) map[string]any {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 50
	}
	return map[string]any{"items": items, "total": total, "page": page, "pageSize": pageSize}
}
