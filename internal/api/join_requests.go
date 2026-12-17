package api

import (
	"net/http"

	"github.com/neurorune/itsaplan/internal/store"
)

func (s *Server) registerJoinRequests(mux *http.ServeMux) {
	mux.HandleFunc("GET /join-requests/workspaces", s.h(s.listJoinableWorkspaces))
	mux.HandleFunc("GET /join-requests", s.h(s.listJoinRequests))
	mux.HandleFunc("POST /join-requests", s.h(s.createJoinRequests))
	mux.HandleFunc("GET /join-requests/{joinRequestId}", s.h(s.getJoinRequest))
	mux.HandleFunc("POST /join-requests/{joinRequestId}/accept", s.h(s.acceptJoinRequest))
	mux.HandleFunc("POST /join-requests/{joinRequestId}/decline", s.h(s.declineJoinRequest))
	mux.HandleFunc("POST /join-requests/{joinRequestId}/reopen", s.h(s.reopenJoinRequest))
	mux.HandleFunc("GET /workspaces/{workspaceId}/join-requests", s.h(s.workspaceJoinRequests))
}

// requireJoinRequester checks the person may ask to join a workspace on this
// instance: not an agent, and not while everyone gets a workspace of their own.
func (s *Server) requireJoinRequester(r *http.Request) (*store.User, error) {
	u, err := s.requireUser(r)
	if err != nil {
		return nil, err
	}
	if s.baPersonalWorkspaces(r) {
		return nil, forbidden("Requests to join are off on this instance")
	}
	if u.IsAgent {
		return nil, forbidden("An AI agent cannot ask to join a workspace")
	}
	return u, nil
}

func (s *Server) listJoinableWorkspaces(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireJoinRequester(r)
	if err != nil {
		return err
	}
	items, total, err := s.Store.JoinableWorkspaces(r.Context(), u.ID, r.URL.Query().Get("search"))
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"items": items, "total": total})
}

func (s *Server) createJoinRequests(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireJoinRequester(r)
	if err != nil {
		return err
	}
	var in struct {
		WorkspaceIDs []int `json:"workspaceIds"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if len(in.WorkspaceIDs) == 0 || len(in.WorkspaceIDs) > 20 {
		return badRequest("Ask to join 1 to 20 workspaces")
	}
	unique := []int{}
	seen := map[int]bool{}
	for _, id := range in.WorkspaceIDs {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	targets, err := s.Store.JoinTargets(r.Context(), u.ID, unique)
	if err != nil {
		return err
	}
	if len(targets) != len(unique) {
		return statusErr(http.StatusConflict, "You cannot ask to join one of these workspaces")
	}
	filed, err := s.Store.CreateJoinRequests(r.Context(), u.ID, unique)
	if err != nil {
		return err
	}
	for _, request := range filed {
		id := request["id"].(int)
		workspaceID := request["workspaceId"].(int)
		recipients := s.Store.JoinRequestResponders(r.Context(), workspaceID)
		if err := s.Store.NotifyJoinRequest(r.Context(), workspaceID, id, u.ID, recipients); err != nil {
			return err
		}
	}
	return s.ok(w, filed)
}

// resolveJoinRequest loads a request the signed-in person answers.
func (s *Server) resolveJoinRequest(r *http.Request) (*store.User, map[string]any, error) {
	u, err := s.requireUser(r)
	if err != nil {
		return nil, nil, err
	}
	id, err := pathInt(r, "joinRequestId")
	if err != nil {
		return nil, nil, notFound("Request not found")
	}
	item, err := s.Store.JoinRequestByID(r.Context(), id)
	if err != nil {
		return nil, nil, notFound("Request not found")
	}
	workspaceID, _ := item["workspaceId"].(int)
	requester, _ := item["requester"].(map[string]any)
	requesterID, _ := requester["id"].(string)
	if requesterID == u.ID || !s.Store.AnswersJoinRequests(r.Context(), workspaceID, u.ID) {
		return nil, nil, notFound("Request not found")
	}
	return u, item, nil
}

func (s *Server) getJoinRequest(w http.ResponseWriter, r *http.Request) error {
	_, item, err := s.resolveJoinRequest(r)
	if err != nil {
		return err
	}
	return s.ok(w, item)
}

func (s *Server) acceptJoinRequest(w http.ResponseWriter, r *http.Request) error {
	u, _, err := s.resolveJoinRequest(r)
	if err != nil {
		return err
	}
	id, _ := pathInt(r, "joinRequestId")
	var in struct {
		ProjectID int  `json:"projectId"`
		RoleID    *int `json:"roleId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.ProjectID <= 0 {
		return badRequest("Pick a project")
	}
	item, err := s.Store.AcceptJoinRequest(r.Context(), id, u.ID, in.ProjectID, in.RoleID)
	if err != nil {
		switch err.Error() {
		case "answered":
			return statusErr(http.StatusConflict, "This request has already been answered")
		case "project":
			return badRequest("Pick an open project of this workspace")
		case "role":
			return badRequest("The project's team has no such role")
		case "member":
			return statusErr(http.StatusConflict, "This person is already in the project")
		}
		return err
	}
	return s.ok(w, item)
}

func (s *Server) declineJoinRequest(w http.ResponseWriter, r *http.Request) error {
	u, _, err := s.resolveJoinRequest(r)
	if err != nil {
		return err
	}
	id, _ := pathInt(r, "joinRequestId")
	item, err := s.Store.DeclineJoinRequest(r.Context(), id, u.ID)
	if err != nil {
		return statusErr(http.StatusConflict, "This request has already been answered")
	}
	return s.ok(w, item)
}

func (s *Server) reopenJoinRequest(w http.ResponseWriter, r *http.Request) error {
	if _, _, err := s.resolveJoinRequest(r); err != nil {
		return err
	}
	id, _ := pathInt(r, "joinRequestId")
	item, err := s.Store.ReopenJoinRequest(r.Context(), id)
	if err != nil {
		return statusErr(http.StatusConflict, "Only a declined request can be reopened")
	}
	return s.ok(w, item)
}

func (s *Server) workspaceJoinRequests(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID) && !s.Store.AnswersJoinRequests(r.Context(), ws.ID, u.ID) {
		return notFound("Workspace not found")
	}
	items, err := s.Store.WorkspaceJoinRequests(r.Context(), ws.ID)
	if err != nil {
		return err
	}
	return s.ok(w, items)
}

func (s *Server) listJoinRequests(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	items, err := s.Store.JoinRequestsForResponder(r.Context(), u.ID)
	if err != nil {
		return err
	}
	return s.ok(w, items)
}
