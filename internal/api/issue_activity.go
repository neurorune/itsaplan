package api

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/neurorune/itsaplan/internal/store"
)

// ---------------- upstream ActivityPayload sides ----------------
// The web feed renders a change-log row from `action` plus the `from`/`to`/
// `subject` sides of its payload, each side carrying display-ready text (and the
// id of the row behind it when it names one).

func activityTextSide(value string) map[string]any {
	return map[string]any{"value": value}
}

func activityRowSide(value string, id any) map[string]any {
	side := map[string]any{"value": value}
	if id != nil {
		side["id"] = id
	}
	return side
}

func activityStatusSide(name string, id int, stateType string) map[string]any {
	return map[string]any{"value": name, "id": id, "stateType": stateType}
}

func activityPtrText(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func activityPtrInt(v *int) string {
	if v == nil {
		return ""
	}
	return strconv.Itoa(*v)
}

func activityPtrFloat(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

// activityDate renders a date field as the ISO date the feed formats.
func activityDate(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("2006-01-02")
}

// activityTimeText renders minutes the way the issue properties do:
// 90 -> '1h 30m', 120 -> '2h', 30 -> '30m'.
func activityTimeText(minutes int) string {
	h, m := minutes/60, minutes%60
	switch {
	case h == 0:
		return fmt.Sprintf("%dm", m)
	case m == 0:
		return fmt.Sprintf("%dh", h)
	}
	return fmt.Sprintf("%dh %dm", h, m)
}

func (s *Server) logIssueActivity(ctx context.Context, issueID int, actor *store.User, action string, payload map[string]any) {
	if payload == nil {
		payload = map[string]any{}
	}
	s.Store.LogActivity(ctx, &issueID, actor, action, payload)
}

// logIssueUpdate writes the upstream per-field change-log entries of one
// PATCH /issues/{id}: a row per changed field, each with the sides the feed
// words it from. It replaces the legacy single `issue.updated` row.
func (s *Server) logIssueUpdate(ctx context.Context, p *store.Project, before, after *store.IssueWithMeta, patch store.IssuePatch, labelIDs []int, actor *store.User) {
	log := func(action string, payload map[string]any) {
		s.logIssueActivity(ctx, before.ID, actor, action, payload)
	}

	var types []store.IssueType
	typesLoaded := false
	typeName := func(id *int) string {
		if id == nil {
			return ""
		}
		if !typesLoaded {
			types, _ = s.Store.IssueTypes(ctx, p.ID)
			typesLoaded = true
		}
		for _, t := range types {
			if t.ID == *id {
				return t.Name
			}
		}
		return activityPtrInt(id)
	}
	userName := func(id *string) string {
		if id == nil {
			return ""
		}
		if u, err := s.Store.UserByID(ctx, *id); err == nil {
			return u.Name
		}
		return *id
	}
	issueKey := func(id *int) (string, any) {
		if id == nil {
			return "", nil
		}
		if x, err := s.Store.IssueByID(ctx, *id); err == nil {
			return x.Key, x.ID
		}
		return strconv.Itoa(*id), *id
	}

	if before.Title != after.Title {
		log("title", map[string]any{"from": activityTextSide(before.Title), "to": activityTextSide(after.Title)})
	}
	if before.Description != after.Description {
		log("description", map[string]any{"to": activityTextSide(after.Description)})
	}
	if before.ColumnID != after.ColumnID {
		log("status", map[string]any{
			"from": activityStatusSide(before.ColumnName, before.ColumnID, before.StateType),
			"to":   activityStatusSide(after.ColumnName, after.ColumnID, after.StateType),
		})
	}
	if activityPtrInt(before.TypeID) != activityPtrInt(after.TypeID) {
		log("type", map[string]any{
			"from": activityRowSide(typeName(before.TypeID), before.TypeID),
			"to":   activityRowSide(typeName(after.TypeID), after.TypeID),
		})
	}
	if activityPtrInt(before.InitiativeID) != activityPtrInt(after.InitiativeID) {
		name := func(id *int) string {
			if id == nil {
				return ""
			}
			if v, err := s.Store.InitiativeByID(ctx, *id); err == nil {
				return v.Title
			}
			return strconv.Itoa(*id)
		}
		log("initiative", map[string]any{
			"from": activityRowSide(name(before.InitiativeID), before.InitiativeID),
			"to":   activityRowSide(name(after.InitiativeID), after.InitiativeID),
		})
	}
	if activityPtrInt(before.CycleID) != activityPtrInt(after.CycleID) {
		name := func(id *int) string {
			if id == nil {
				return ""
			}
			if v, err := s.Store.CycleByID(ctx, *id); err == nil {
				return v.Name
			}
			return strconv.Itoa(*id)
		}
		log("cycle", map[string]any{
			"from": activityRowSide(name(before.CycleID), before.CycleID),
			"to":   activityRowSide(name(after.CycleID), after.CycleID),
		})
	}
	if activityPtrText(before.AssigneeUserID) != activityPtrText(after.AssigneeUserID) {
		log("assignee", map[string]any{
			"from": activityRowSide(userName(before.AssigneeUserID), before.AssigneeUserID),
			"to":   activityRowSide(userName(after.AssigneeUserID), after.AssigneeUserID),
		})
	}
	if activityPtrText(before.DelegateUserID) != activityPtrText(after.DelegateUserID) {
		log("delegate", map[string]any{
			"from": activityRowSide(userName(before.DelegateUserID), before.DelegateUserID),
			"to":   activityRowSide(userName(after.DelegateUserID), after.DelegateUserID),
		})
	}
	if activityPtrText(before.Priority) != activityPtrText(after.Priority) {
		log("priority", map[string]any{
			"from": activityTextSide(activityPtrText(before.Priority)),
			"to":   activityTextSide(activityPtrText(after.Priority)),
		})
	}
	if activityPtrFloat(before.EstimatePoints) != activityPtrFloat(after.EstimatePoints) {
		log("estimate", map[string]any{
			"subject": activityTextSide("points"),
			"from":    activityTextSide(activityPtrFloat(before.EstimatePoints)),
			"to":      activityTextSide(activityPtrFloat(after.EstimatePoints)),
		})
	}
	if activityPtrInt(before.EstimateMinutes) != activityPtrInt(after.EstimateMinutes) {
		text := func(v *int) string {
			if v == nil {
				return ""
			}
			return activityTimeText(*v)
		}
		log("estimate", map[string]any{
			"subject": activityTextSide("time"),
			"from":    activityTextSide(text(before.EstimateMinutes)),
			"to":      activityTextSide(text(after.EstimateMinutes)),
		})
	}
	if activityDate(before.StartDate) != activityDate(after.StartDate) {
		log("start_date", map[string]any{
			"from": activityTextSide(activityDate(before.StartDate)),
			"to":   activityTextSide(activityDate(after.StartDate)),
		})
	}
	if activityDate(before.DueDate) != activityDate(after.DueDate) {
		log("due_date", map[string]any{
			"from": activityTextSide(activityDate(before.DueDate)),
			"to":   activityTextSide(activityDate(after.DueDate)),
		})
	}
	if activityPtrInt(before.ParentID) != activityPtrInt(after.ParentID) {
		fromKey, fromID := issueKey(before.ParentID)
		toKey, toID := issueKey(after.ParentID)
		log("parent", map[string]any{
			"from": activityRowSide(fromKey, fromID),
			"to":   activityRowSide(toKey, toID),
		})
	}
	if (before.ArchivedAt == nil) != (after.ArchivedAt == nil) {
		if after.ArchivedAt == nil {
			log("restored", map[string]any{})
		} else {
			log("archived", map[string]any{})
		}
	}
	if labelIDs != nil {
		beforeSet := map[int]bool{}
		for _, id := range before.LabelIDs {
			beforeSet[id] = true
		}
		afterSet := map[int]bool{}
		for _, id := range after.LabelIDs {
			afterSet[id] = true
		}
		names := map[int]string{}
		if labels, err := s.Store.Labels(ctx, p.ID); err == nil {
			for _, l := range labels {
				names[l.ID] = l.Name
			}
		}
		for _, id := range after.LabelIDs {
			if !beforeSet[id] {
				log("label_add", map[string]any{"to": activityRowSide(names[id], id)})
			}
		}
		for _, id := range before.LabelIDs {
			if !afterSet[id] {
				log("label_remove", map[string]any{"from": activityRowSide(names[id], id)})
			}
		}
	}
}
