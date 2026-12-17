package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/neurorune/itsaplan/internal/store"
)

// ---------------- subtask disposition ----------------
// A delete or an archive of an issue that has subtasks has to say what happens
// to them: cascade (they follow it), detach (they become ordinary issues) or
// reassign (they move under another issue). Upstream sends the choice as a
// query on DELETE and in the body on archive/bulk calls, and answers 409 when
// it is missing.

type subtaskDisposition struct {
	Mode        string
	NewParentID *int
}

func parseSubtaskDisposition(mode string, newParentID *int) (*subtaskDisposition, error) {
	mode = strings.TrimSpace(mode)
	if mode == "" {
		return nil, nil
	}
	switch mode {
	case "cascade", "detach", "reassign":
	default:
		return nil, badRequest("subtasks must be cascade, detach or reassign")
	}
	if mode == "reassign" && newParentID == nil {
		return nil, badRequest("A new parent is required to reassign")
	}
	return &subtaskDisposition{Mode: mode, NewParentID: newParentID}, nil
}

// decodeOptionalJSON decodes a body when the request carries one: archive
// accepts an empty body.
func decodeOptionalJSON(r *http.Request, v any) error {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(raw)) == "" {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return badRequest("Invalid JSON body: %v", err)
	}
	return nil
}

func queryIntPtr(r *http.Request, name string) *int {
	v := r.URL.Query().Get(name)
	if v == "" {
		return nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return nil
	}
	return &n
}

// validateSubtaskDisposition asserts every listed issue that has subtasks got
// a choice, and that a reassign target can hold them. It returns the issues
// that have subtasks.
func (s *Server) validateSubtaskDisposition(ctx context.Context, projectID int, ids []int, d *subtaskDisposition) ([]int, error) {
	parents := []int{}
	for _, id := range ids {
		subs, err := s.Store.SubtaskIDs(ctx, projectID, id)
		if err != nil {
			return nil, err
		}
		if len(subs) > 0 {
			parents = append(parents, id)
		}
	}
	if len(parents) == 0 {
		return nil, nil
	}
	if d == nil {
		return nil, statusErr(http.StatusConflict, "Choose what happens to the subtasks: cascade, detach or reassign")
	}
	if d.Mode != "reassign" {
		return parents, nil
	}
	targetID := *d.NewParentID
	target, err := s.Store.IssueByID(ctx, targetID)
	if err != nil || target.ProjectID != projectID {
		return nil, badRequest("Parent must belong to this project")
	}
	for _, id := range ids {
		tree, err := s.Store.SubtreeIDs(ctx, projectID, id)
		if err != nil {
			return nil, err
		}
		for _, x := range tree {
			if x == targetID {
				return nil, badRequest("Subtasks cannot be reassigned to an issue being removed or to one under it")
			}
		}
	}
	for _, id := range parents {
		subs, err := s.Store.SubtaskIDs(ctx, projectID, id)
		if err != nil {
			return nil, err
		}
		for _, sub := range subs {
			if sub == targetID {
				return nil, badRequest("A subtask cannot become its own parent")
			}
			tree, err := s.Store.SubtreeIDs(ctx, projectID, sub)
			if err != nil {
				return nil, err
			}
			for _, x := range tree {
				if x == targetID {
					return nil, badRequest("The new parent cannot be a subtask of the issue")
				}
			}
		}
	}
	return parents, nil
}

// disposeSubtasks applies the choice to the given parents before the caller
// deletes or archives them. It returns the attachment storage keys a
// cascading delete removed, for the caller to purge.
func (s *Server) disposeSubtasks(ctx context.Context, projectID int, parents []int, action string, d *subtaskDisposition, actor *store.User) ([]string, error) {
	keys := []string{}
	if d == nil || len(parents) == 0 {
		return keys, nil
	}
	for _, id := range parents {
		switch d.Mode {
		case "cascade":
			if action == "delete" {
				k, err := s.Store.CascadeDeleteSubtree(ctx, projectID, id)
				if err != nil {
					return keys, err
				}
				keys = append(keys, k...)
			} else if err := s.Store.CascadeArchiveSubtree(ctx, projectID, id, true); err != nil {
				return keys, err
			}
		case "detach", "reassign":
			var newParentID *int
			if d.Mode == "reassign" {
				newParentID = d.NewParentID
			}
			subs, err := s.Store.SubtaskIDs(ctx, projectID, id)
			if err != nil {
				return keys, err
			}
			parentKey := strconv.Itoa(id)
			if x, err := s.Store.IssueByID(ctx, id); err == nil {
				parentKey = x.Key
			}
			targetKey := ""
			if newParentID != nil {
				if t, err := s.Store.IssueByID(ctx, *newParentID); err == nil {
					targetKey = t.Key
				}
			}
			for _, sub := range subs {
				if _, err := s.Store.UpdateIssue(ctx, sub, store.IssuePatch{"parent_id": store.NullInt(newParentID)}); err != nil {
					return keys, err
				}
				payload := map[string]any{"from": activityRowSide(parentKey, id)}
				if newParentID != nil {
					payload["to"] = activityRowSide(targetKey, *newParentID)
				}
				s.logIssueActivity(ctx, sub, actor, "parent", payload)
			}
		}
	}
	return keys, nil
}

// bulkDisposition decodes the shared bulk body: ids plus the optional subtask
// choice.
func bulkDisposition(r *http.Request) ([]int, *subtaskDisposition, error) {
	var in struct {
		IDs         []int  `json:"ids"`
		IssueIDs    []int  `json:"issueIds"`
		Subtasks    string `json:"subtasks"`
		NewParentID *int   `json:"newParentId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return nil, nil, err
	}
	ids := in.IDs
	if len(ids) == 0 {
		ids = in.IssueIDs
	}
	if len(ids) == 0 {
		return nil, nil, badRequest("Select at least one issue")
	}
	d, err := parseSubtaskDisposition(in.Subtasks, in.NewParentID)
	return ids, d, err
}

// projectIssueIDs keeps the ids that belong to the project, in request order.
func (s *Server) projectIssueIDs(r *http.Request, projectID int, ids []int) []int {
	out := []int{}
	for _, id := range ids {
		if x, err := s.Store.IssueByID(r.Context(), id); err == nil && x.ProjectID == projectID {
			out = append(out, id)
		}
	}
	return out
}
