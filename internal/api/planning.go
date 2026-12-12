package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/store"
)

func (s *Server) registerPlanning(mux *http.ServeMux) {
	// cycles
	mux.HandleFunc("GET /projects/{projectRef}/cycles", s.h(s.listCycles))
	mux.HandleFunc("GET /projects/{projectRef}/cycles/options", s.h(s.cycleOptions))
	mux.HandleFunc("GET /projects/{projectRef}/cycles/completed", s.h(s.completedCycles))
	mux.HandleFunc("GET /projects/{projectRef}/cycles/velocity", s.h(s.cycleVelocity))
	mux.HandleFunc("POST /projects/{projectRef}/cycles", s.h(s.createCycle))
	mux.HandleFunc("GET /cycles", s.h(s.listAllCycles))
	mux.HandleFunc("GET /cycles/{cycleId}", s.h(s.getCycle))
	mux.HandleFunc("GET /cycles/{cycleId}/report", s.h(s.cycleReport))
	mux.HandleFunc("GET /cycles/{cycleId}/issues", s.h(s.cycleIssues))
	mux.HandleFunc("PATCH /cycles/{cycleId}", s.h(s.updateCycle))
	mux.HandleFunc("DELETE /cycles/{cycleId}", s.h(s.deleteCycle))
	mux.HandleFunc("POST /cycles/{cycleId}/finish", s.h(s.finishCycle))
	mux.HandleFunc("POST /cycles/{cycleId}/start-next", s.h(s.startNextCycle))
	mux.HandleFunc("POST /cycles/{cycleId}/transfer", s.h(s.transferCycle))

	// initiatives
	mux.HandleFunc("GET /projects/{projectRef}/initiatives", s.h(s.listInitiatives))
	mux.HandleFunc("GET /projects/{projectRef}/initiatives/favorites", s.h(s.favoriteInitiatives))
	mux.HandleFunc("GET /projects/{projectRef}/initiatives/options", s.h(s.initiativeOptions))
	mux.HandleFunc("GET /projects/{projectRef}/initiatives/counts", s.h(s.initiativeCounts))
	mux.HandleFunc("POST /projects/{projectRef}/initiatives", s.h(s.createInitiative))
	mux.HandleFunc("GET /initiatives/search", s.h(s.searchInitiatives))
	mux.HandleFunc("GET /initiatives/{initiativeId}", s.h(s.getInitiative))
	mux.HandleFunc("PATCH /initiatives/{initiativeId}", s.h(s.updateInitiativeHandler))
	mux.HandleFunc("DELETE /initiatives/{initiativeId}", s.h(s.deleteInitiativeHandler))
	mux.HandleFunc("PUT /initiatives/{initiativeId}/favorite", s.h(s.favoriteInitiative))
	mux.HandleFunc("DELETE /initiatives/{initiativeId}/favorite", s.h(s.unfavoriteInitiative))
	mux.HandleFunc("GET /initiatives/{initiativeId}/feed", s.h(s.initiativeFeed))
	mux.HandleFunc("POST /initiatives/{initiativeId}/comments", s.h(s.addInitiativeComment))
	mux.HandleFunc("GET /initiatives/{initiativeId}/report", s.h(s.initiativeReport))
	mux.HandleFunc("GET /initiatives/{initiativeId}/issues", s.h(s.initiativeIssues))
	mux.HandleFunc("GET /initiatives/{initiativeId}/attachments", s.h(s.listInitiativeAttachments))
	mux.HandleFunc("POST /initiatives/{initiativeId}/attachments", s.h(s.uploadInitiativeAttachment))
	mux.HandleFunc("GET /initiatives/{initiativeId}/images", s.h(s.initiativeImages))

	// views
	mux.HandleFunc("GET /projects/{projectRef}/views", s.h(s.listViews))
	mux.HandleFunc("POST /projects/{projectRef}/views", s.h(s.createView))
	mux.HandleFunc("PATCH /views/{viewId}", s.h(s.updateView))
	mux.HandleFunc("DELETE /views/{viewId}", s.h(s.deleteView))
	mux.HandleFunc("POST /views/{viewId}/share", s.h(s.shareView))
	mux.HandleFunc("GET /views/{viewId}/share", s.h(s.getSharedView))

	// custom fields
	mux.HandleFunc("GET /projects/{projectRef}/custom-fields", s.h(s.listCustomFields))
	mux.HandleFunc("POST /projects/{projectRef}/custom-fields", s.h(s.createCustomField))
	mux.HandleFunc("PATCH /projects/{projectRef}/custom-fields/{fieldId}", s.h(s.updateCustomField))
	mux.HandleFunc("DELETE /projects/{projectRef}/custom-fields/{fieldId}", s.h(s.deleteCustomField))

	// dashboards
	mux.HandleFunc("GET /projects/{projectRef}/dashboards", s.h(s.listDashboards))
	mux.HandleFunc("POST /projects/{projectRef}/dashboards", s.h(s.createDashboard))
	mux.HandleFunc("PUT /projects/{projectRef}/dashboards/reorder", s.h(s.reorderDashboards))
	mux.HandleFunc("PATCH /dashboards/{dashboardId}", s.h(s.updateDashboard))
	mux.HandleFunc("DELETE /dashboards/{dashboardId}", s.h(s.deleteDashboard))
	mux.HandleFunc("GET /dashboards/{dashboardId}", s.h(s.getDashboard))
}

// ---------------- cycles ----------------

func (s *Server) listCycles(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	cycles, err := s.Store.Cycles(r.Context(), p.ID, queryBool(r, "includeCompleted"))
	if err != nil {
		return err
	}
	return s.ok(w, cycles)
}

func (s *Server) completedCycles(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	cycles, err := s.Store.Cycles(r.Context(), p.ID, true)
	if err != nil {
		return err
	}
	out := []store.Cycle{}
	for _, c := range cycles {
		if c.CompletedAt != nil {
			out = append(out, c)
		}
	}
	return s.ok(w, out)
}

func (s *Server) cycleOptions(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	cycles, _ := s.Store.Cycles(r.Context(), p.ID, false)
	type option struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}
	out := []option{}
	for _, c := range cycles {
		out = append(out, option{c.ID, c.Name})
	}
	return s.ok(w, out)
}

func (s *Server) cycleVelocity(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	v, err := s.Store.Velocity(r.Context(), p.ID, queryInt(r, "limit", 8))
	if err != nil {
		return err
	}
	return s.ok(w, v)
}

func parseDate(s string) time.Time {
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}
	return time.Now()
}

func (s *Server) createCycle(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in struct {
		Name      string `json:"name"`
		Goal      string `json:"goal"`
		StartDate string `json:"startDate"`
		EndDate   string `json:"endDate"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	start := time.Now()
	end := start.AddDate(0, 0, 14)
	if in.StartDate != "" {
		start = parseDate(in.StartDate)
	}
	if in.EndDate != "" {
		end = parseDate(in.EndDate)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "Cycle " + start.Format("Jan 2")
	}
	c := &store.Cycle{ProjectID: p.ID, Name: name, Goal: in.Goal, StartDate: start, EndDate: end}
	if err := s.Store.CreateCycle(r.Context(), c); err != nil {
		return err
	}
	full, err := s.Store.CycleByID(r.Context(), c.ID)
	if err != nil {
		return err
	}
	return s.created(w, full)
}

func (s *Server) resolveCycle(r *http.Request) (*store.Cycle, *store.Project, error) {
	id, err := pathInt(r, "cycleId")
	if err != nil {
		return nil, nil, badRequest("Invalid cycle")
	}
	c, err := s.Store.CycleByID(r.Context(), id)
	if err != nil {
		return nil, nil, notFound("Cycle not found")
	}
	p, _, _, err := s.projectByID(r, c.ProjectID)
	if err != nil {
		return nil, nil, notFound("Cycle not found")
	}
	return c, p, nil
}

func (s *Server) getCycle(w http.ResponseWriter, r *http.Request) error {
	c, _, err := s.resolveCycle(r)
	if err != nil {
		return err
	}
	issues, _ := s.Store.CycleIssues(r.Context(), c.ID)
	return s.ok(w, map[string]any{"cycle": c, "issues": issues})
}

func (s *Server) cycleIssues(w http.ResponseWriter, r *http.Request) error {
	c, _, err := s.resolveCycle(r)
	if err != nil {
		return err
	}
	issues, err := s.Store.CycleIssues(r.Context(), c.ID)
	if err != nil {
		return err
	}
	return s.ok(w, issues)
}

func (s *Server) cycleReport(w http.ResponseWriter, r *http.Request) error {
	c, p, err := s.resolveCycle(r)
	if err != nil {
		return err
	}
	issues, _ := s.Store.CycleIssues(r.Context(), c.ID)
	totalPoints, donePoints := 0.0, 0.0
	for _, x := range issues {
		pts := 1.0
		if x.EstimatePoints != nil {
			pts = *x.EstimatePoints
		}
		totalPoints += pts
		if x.StateType == "completed" {
			donePoints += pts
		}
	}
	all, _ := s.Store.Cycles(r.Context(), p.ID, true)
	var prev *store.Cycle
	for i := range all {
		if all[i].EndDate.Before(c.StartDate) && (prev == nil || all[i].EndDate.After(prev.EndDate)) {
			prev = &all[i]
		}
	}
	return s.ok(w, map[string]any{"cycle": c, "issues": issues, "points": map[string]any{"total": totalPoints, "completed": donePoints},
		"previous": prev})
}

func (s *Server) updateCycle(w http.ResponseWriter, r *http.Request) error {
	c, p, err := s.resolveCycle(r)
	if err != nil {
		return err
	}
	if !s.canManageProject(r, authUser(r), p) {
		return forbidden("Only project admins can change cycles")
	}
	var in struct {
		Name      *string `json:"name"`
		Goal      *string `json:"goal"`
		StartDate *string `json:"startDate"`
		EndDate   *string `json:"endDate"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		c.Name = strings.TrimSpace(*in.Name)
	}
	if in.Goal != nil {
		c.Goal = *in.Goal
	}
	if in.StartDate != nil && *in.StartDate != "" {
		c.StartDate = parseDate(*in.StartDate)
	}
	if in.EndDate != nil && *in.EndDate != "" {
		c.EndDate = parseDate(*in.EndDate)
	}
	if err := s.Store.UpdateCycle(r.Context(), c); err != nil {
		return err
	}
	return s.ok(w, c)
}

func (s *Server) deleteCycle(w http.ResponseWriter, r *http.Request) error {
	c, p, err := s.resolveCycle(r)
	if err != nil {
		return err
	}
	if !s.canManageProject(r, authUser(r), p) {
		return forbidden("Only project admins can delete cycles")
	}
	if err := s.Store.DeleteCycle(r.Context(), c.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) finishCycle(w http.ResponseWriter, r *http.Request) error {
	c, p, err := s.resolveCycle(r)
	if err != nil {
		return err
	}
	if !s.canManageProject(r, authUser(r), p) {
		return forbidden("Only project admins can finish cycles")
	}
	if err := s.Store.FinishCycle(r.Context(), c.ID); err != nil {
		return err
	}
	full, _ := s.Store.CycleByID(r.Context(), c.ID)
	return s.ok(w, full)
}

func (s *Server) startNextCycle(w http.ResponseWriter, r *http.Request) error {
	c, p, err := s.resolveCycle(r)
	if err != nil {
		return err
	}
	if !s.canManageProject(r, authUser(r), p) {
		return forbidden("Only project admins can start cycles")
	}
	days := int(c.EndDate.Sub(c.StartDate).Hours() / 24)
	if days <= 0 {
		days = 14
	}
	start := time.Now()
	if start.Before(c.EndDate) {
		start = c.EndDate
	}
	next := &store.Cycle{ProjectID: p.ID, Name: "Cycle " + start.Format("Jan 2"), Goal: c.Goal,
		StartDate: start, EndDate: start.AddDate(0, 0, days)}
	if err := s.Store.CreateCycle(r.Context(), next); err != nil {
		return err
	}
	full, _ := s.Store.CycleByID(r.Context(), next.ID)
	return s.created(w, full)
}

func (s *Server) transferCycle(w http.ResponseWriter, r *http.Request) error {
	c, p, err := s.resolveCycle(r)
	if err != nil {
		return err
	}
	if !s.canManageProject(r, authUser(r), p) {
		return forbidden("Only project admins can transfer issues")
	}
	var in struct {
		TargetCycleID *int `json:"targetCycleId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	n, err := s.Store.TransferCycleIssues(r.Context(), c.ID, in.TargetCycleID)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"moved": n})
}

func (s *Server) listAllCycles(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	projects, _ := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	out := []store.Cycle{}
	for _, p := range projects {
		cycles, _ := s.Store.Cycles(r.Context(), p.ID, false)
		out = append(out, cycles...)
	}
	return s.ok(w, out)
}

// ---------------- initiatives ----------------

func (s *Server) listInitiatives(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	list, err := s.Store.Initiatives(r.Context(), p.ID, r.URL.Query().Get("status"))
	if err != nil {
		return err
	}
	return s.ok(w, list)
}

func (s *Server) favoriteInitiatives(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	ids, err := s.Store.InitiativeFavoriteIDs(r.Context(), p.ID, u.ID)
	if err != nil {
		return err
	}
	out := []store.Initiative{}
	for _, id := range ids {
		if x, err := s.Store.InitiativeByID(r.Context(), id); err == nil {
			out = append(out, *x)
		}
	}
	return s.ok(w, out)
}

func (s *Server) initiativeOptions(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	list, _ := s.Store.Initiatives(r.Context(), p.ID, "")
	type option struct {
		ID     int    `json:"id"`
		Title  string `json:"title"`
		Status string `json:"status"`
	}
	out := []option{}
	for _, x := range list {
		out = append(out, option{x.ID, x.Title, x.Status})
	}
	return s.ok(w, out)
}

func (s *Server) initiativeCounts(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	counts, err := s.Store.InitiativeStatusCounts(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, counts)
}

type initiativeInput struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Status      string  `json:"status"`
	OwnerUserID *string `json:"ownerUserId"`
	Priority    *string `json:"priority"`
	StartDate   *string `json:"startDate"`
	TargetDate  *string `json:"targetDate"`
}

func (s *Server) createInitiative(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in initiativeInput
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Title) == "" {
		return badRequest("An initiative needs a title")
	}
	if in.Status == "" {
		in.Status = "planned"
	}
	x := &store.Initiative{ProjectID: p.ID, Title: strings.TrimSpace(in.Title), Description: in.Description,
		Status: in.Status, OwnerUserID: in.OwnerUserID, Priority: in.Priority,
		StartDate: parseTimePtr(in.StartDate), TargetDate: parseTimePtr(in.TargetDate)}
	if err := s.Store.CreateInitiative(r.Context(), x); err != nil {
		return err
	}
	full, err := s.Store.InitiativeByID(r.Context(), x.ID)
	if err != nil {
		return err
	}
	return s.created(w, full)
}

func (s *Server) resolveInitiative(r *http.Request) (*store.Initiative, *store.Project, error) {
	id, err := pathInt(r, "initiativeId")
	if err != nil {
		return nil, nil, badRequest("Invalid initiative")
	}
	x, err := s.Store.InitiativeByID(r.Context(), id)
	if err != nil {
		return nil, nil, notFound("Initiative not found")
	}
	p, _, _, err := s.projectByID(r, x.ProjectID)
	if err != nil {
		return nil, nil, notFound("Initiative not found")
	}
	return x, p, nil
}

func (s *Server) getInitiative(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveInitiative(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	issues, _ := s.Store.InitiativeIssues(r.Context(), x.ID)
	feed, _ := s.Store.InitiativeFeed(r.Context(), x.ID)
	atts, _ := s.Store.InitiativeAttachments(r.Context(), x.ID)
	favorites, _ := s.Store.InitiativeFavoriteIDs(r.Context(), x.ProjectID, u.ID)
	fav := false
	for _, id := range favorites {
		if id == x.ID {
			fav = true
		}
	}
	return s.ok(w, map[string]any{"initiative": x, "issues": issues, "feed": feed, "attachments": atts, "favorite": fav})
}

func (s *Server) updateInitiativeHandler(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveInitiative(r)
	if err != nil {
		return err
	}
	var in initiativeInput
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Title) != "" {
		x.Title = strings.TrimSpace(in.Title)
	}
	if in.Description != "" {
		x.Description = in.Description
	}
	if in.Status != "" {
		x.Status = in.Status
	}
	if in.OwnerUserID != nil {
		x.OwnerUserID = in.OwnerUserID
	}
	if in.Priority != nil {
		x.Priority = in.Priority
	}
	if in.StartDate != nil {
		x.StartDate = parseTimePtr(in.StartDate)
	}
	if in.TargetDate != nil {
		x.TargetDate = parseTimePtr(in.TargetDate)
	}
	if err := s.Store.UpdateInitiative(r.Context(), x); err != nil {
		return err
	}
	full, _ := s.Store.InitiativeByID(r.Context(), x.ID)
	return s.ok(w, full)
}

func (s *Server) deleteInitiativeHandler(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveInitiative(r)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteInitiative(r.Context(), x.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) favoriteInitiative(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveInitiative(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	fav, err := s.Store.ToggleInitiativeFavorite(r.Context(), x.ID, u.ID)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"favorite": fav})
}

func (s *Server) unfavoriteInitiative(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveInitiative(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	fav, err := s.Store.ToggleInitiativeFavorite(r.Context(), x.ID, u.ID)
	if err != nil {
		return err
	}
	if fav {
		fav, _ = s.Store.ToggleInitiativeFavorite(r.Context(), x.ID, u.ID)
	}
	return s.ok(w, map[string]any{"favorite": fav})
}

func (s *Server) initiativeFeed(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveInitiative(r)
	if err != nil {
		return err
	}
	feed, err := s.Store.InitiativeFeed(r.Context(), x.ID)
	if err != nil {
		return err
	}
	return s.ok(w, feed)
}

func (s *Server) addInitiativeComment(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveInitiative(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in struct {
		Body string `json:"body"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Body) == "" {
		return badRequest("Write something first")
	}
	a, err := s.Store.AddComment(r.Context(), nil, &x.ID, u, in.Body, nil)
	if err != nil {
		return err
	}
	return s.created(w, a)
}

func (s *Server) initiativeReport(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveInitiative(r)
	if err != nil {
		return err
	}
	issues, _ := s.Store.InitiativeIssues(r.Context(), x.ID)
	byState := map[string]int{}
	points, donePoints := 0.0, 0.0
	for _, i := range issues {
		byState[i.StateType]++
		pts := 1.0
		if i.EstimatePoints != nil {
			pts = *i.EstimatePoints
		}
		points += pts
		if i.StateType == "completed" {
			donePoints += pts
		}
	}
	return s.ok(w, map[string]any{"initiative": x, "issues": issues, "byState": byState,
		"points": map[string]any{"total": points, "completed": donePoints}})
}

func (s *Server) initiativeIssues(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveInitiative(r)
	if err != nil {
		return err
	}
	issues, err := s.Store.InitiativeIssues(r.Context(), x.ID)
	if err != nil {
		return err
	}
	return s.ok(w, issues)
}

func (s *Server) searchInitiatives(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	projects, _ := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	out := []store.Initiative{}
	for _, p := range projects {
		list, _ := s.Store.Initiatives(r.Context(), p.ID, "")
		for _, x := range list {
			if q == "" || strings.Contains(strings.ToLower(x.Title), q) {
				out = append(out, x)
			}
		}
	}
	return s.ok(w, out)
}

func (s *Server) listInitiativeAttachments(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveInitiative(r)
	if err != nil {
		return err
	}
	atts, err := s.Store.InitiativeAttachments(r.Context(), x.ID)
	if err != nil {
		return err
	}
	return s.ok(w, atts)
}

func (s *Server) uploadInitiativeAttachment(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveInitiative(r)
	if err != nil {
		return err
	}
	if err := r.ParseMultipartForm(maxAttachment); err != nil {
		return badRequest("Upload a file up to 25 MB")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return badRequest("Choose a file")
	}
	defer file.Close()
	key, size, err := s.Storage.Save(file, header.Filename)
	if err != nil {
		return err
	}
	ct := header.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	att, err := s.Store.CreateInitiativeAttachment(r.Context(), x.ID, key, header.Filename, ct, size)
	if err != nil {
		return err
	}
	return s.created(w, att)
}

func (s *Server) initiativeImages(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveInitiative(r)
	if err != nil {
		return err
	}
	atts, _ := s.Store.InitiativeAttachments(r.Context(), x.ID)
	out := []store.Attachment{}
	for _, a := range atts {
		if strings.HasPrefix(a.ContentType, "image/") {
			out = append(out, a)
		}
	}
	return s.ok(w, out)
}

// ---------------- views ----------------

func (s *Server) listViews(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	views, err := s.Store.Views(r.Context(), p.ID, u.ID)
	if err != nil {
		return err
	}
	return s.ok(w, views)
}

func (s *Server) createView(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in store.View
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("Name your view")
	}
	in.ProjectID = p.ID
	in.OwnerUserID = &u.ID
	if err := s.Store.CreateView(r.Context(), &in); err != nil {
		return err
	}
	return s.created(w, in)
}

func (s *Server) resolveView(r *http.Request) (*store.View, error) {
	id, err := pathInt(r, "viewId")
	if err != nil {
		return nil, badRequest("Invalid view")
	}
	v, err := s.Store.ViewByID(r.Context(), id)
	if err != nil {
		return nil, notFound("View not found")
	}
	if _, _, _, err := s.projectByID(r, v.ProjectID); err != nil {
		return nil, notFound("View not found")
	}
	return v, nil
}

func (s *Server) updateView(w http.ResponseWriter, r *http.Request) error {
	v, err := s.resolveView(r)
	if err != nil {
		return err
	}
	var in struct {
		Name      *string        `json:"name"`
		Icon      *string        `json:"icon"`
		Filters   map[string]any `json:"filters"`
		Display   map[string]any `json:"display"`
		Position  *float64       `json:"position"`
		IsPrivate *bool          `json:"isPrivate"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		v.Name = strings.TrimSpace(*in.Name)
	}
	if in.Icon != nil {
		v.Icon = in.Icon
	}
	if in.Filters != nil {
		v.Filters = in.Filters
	}
	if in.Display != nil {
		v.Display = in.Display
	}
	if in.Position != nil {
		v.Position = *in.Position
	}
	if in.IsPrivate != nil {
		v.IsPrivate = *in.IsPrivate
	}
	if err := s.Store.UpdateView(r.Context(), v); err != nil {
		return err
	}
	return s.ok(w, v)
}

func (s *Server) deleteView(w http.ResponseWriter, r *http.Request) error {
	v, err := s.resolveView(r)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteView(r.Context(), v.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) shareView(w http.ResponseWriter, r *http.Request) error {
	v, err := s.resolveView(r)
	if err != nil {
		return err
	}
	token := randomToken(24)
	if err := s.Store.ShareView(r.Context(), v.ID, &token); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"token": token, "url": "/share/view/" + token})
}

func (s *Server) getSharedView(w http.ResponseWriter, r *http.Request) error {
	v, err := s.resolveView(r)
	if err != nil {
		return err
	}
	return s.ok(w, v)
}

// ---------------- custom fields ----------------

func (s *Server) listCustomFields(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	fields, err := s.Store.CustomFields(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, fields)
}

func (s *Server) createCustomField(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in store.CustomField
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("Field name is required")
	}
	in.ProjectID = p.ID
	if in.FieldType == "" {
		in.FieldType = "text"
	}
	if err := s.Store.CreateCustomField(r.Context(), &in); err != nil {
		return err
	}
	fields, _ := s.Store.CustomFields(r.Context(), p.ID)
	return s.created(w, fields)
}

func (s *Server) updateCustomField(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "fieldId")
	if err != nil {
		return err
	}
	fields, _ := s.Store.CustomFields(r.Context(), p.ID)
	var found *store.CustomField
	for i := range fields {
		if fields[i].ID == id {
			found = &fields[i]
		}
	}
	if found == nil {
		return notFound("Field not found")
	}
	var in store.CustomField
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) != "" {
		found.Name = strings.TrimSpace(in.Name)
	}
	if in.FieldType != "" {
		found.FieldType = in.FieldType
	}
	found.ShowInBody = in.ShowInBody
	if in.Options != nil {
		found.Options = in.Options
	}
	if err := s.Store.UpdateCustomField(r.Context(), found); err != nil {
		return err
	}
	out, _ := s.Store.CustomFields(r.Context(), p.ID)
	return s.ok(w, out)
}

func (s *Server) deleteCustomField(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "fieldId")
	if err != nil {
		return err
	}
	fields, _ := s.Store.CustomFields(r.Context(), p.ID)
	ok := false
	for _, f := range fields {
		if f.ID == id {
			ok = true
		}
	}
	if !ok {
		return notFound("Field not found")
	}
	if err := s.Store.DeleteCustomField(r.Context(), id); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

// ---------------- dashboards ----------------

func (s *Server) listDashboards(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	dashboards, err := s.Store.Dashboards(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, dashboards)
}

func (s *Server) createDashboard(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in store.Dashboard
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = "Dashboard"
	}
	in.ProjectID = p.ID
	if err := s.Store.CreateDashboard(r.Context(), &in); err != nil {
		return err
	}
	return s.created(w, in)
}

func (s *Server) resolveDashboard(r *http.Request) (*store.Dashboard, error) {
	id, err := pathInt(r, "dashboardId")
	if err != nil {
		return nil, badRequest("Invalid dashboard")
	}
	d, err := s.Store.DashboardByID(r.Context(), id)
	if err != nil {
		return nil, notFound("Dashboard not found")
	}
	if _, _, _, err := s.projectByID(r, d.ProjectID); err != nil {
		return nil, notFound("Dashboard not found")
	}
	return d, nil
}

func (s *Server) getDashboard(w http.ResponseWriter, r *http.Request) error {
	d, err := s.resolveDashboard(r)
	if err != nil {
		return err
	}
	stats, _ := s.Store.DashboardStats(r.Context(), d.ProjectID)
	return s.ok(w, map[string]any{"dashboard": d, "data": stats})
}

func (s *Server) updateDashboard(w http.ResponseWriter, r *http.Request) error {
	d, err := s.resolveDashboard(r)
	if err != nil {
		return err
	}
	var in struct {
		Name     *string          `json:"name"`
		Icon     *string          `json:"icon"`
		Layout   []map[string]any `json:"layout"`
		Position *float64         `json:"position"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		d.Name = strings.TrimSpace(*in.Name)
	}
	if in.Icon != nil {
		d.Icon = in.Icon
	}
	if in.Layout != nil {
		d.Layout = in.Layout
	}
	if in.Position != nil {
		d.Position = *in.Position
	}
	if err := s.Store.UpdateDashboard(r.Context(), d); err != nil {
		return err
	}
	return s.ok(w, d)
}

func (s *Server) deleteDashboard(w http.ResponseWriter, r *http.Request) error {
	d, err := s.resolveDashboard(r)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteDashboard(r.Context(), d.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) reorderDashboards(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in struct {
		IDs []int `json:"ids"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.ReorderDashboards(r.Context(), p.ID, in.IDs); err != nil {
		return err
	}
	dashboards, _ := s.Store.Dashboards(r.Context(), p.ID)
	return s.ok(w, dashboards)
}

var _ = strconv.Itoa
