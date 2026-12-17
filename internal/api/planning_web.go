package api

import (
	"context"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/store"
)

func (s *Server) registerPlanningWeb(mux *http.ServeMux) {
	// Workspace cycle lists used by Home and the Cycles section.
	mux.HandleFunc("GET /workspaces/{workspaceId}/cycles", s.h(s.webWorkspaceCycles))
	mux.HandleFunc("GET /workspaces/{workspaceId}/cycles/groups", s.h(s.webWorkspaceCycleGroups))
	mux.HandleFunc("GET /workspaces/{workspaceId}/cycles/completed", s.h(s.webWorkspaceCompletedCycles))
	mux.HandleFunc("GET /workspaces/{workspaceId}/cycles/permissions", s.h(s.webCyclePermissions))

	// Team cycle mode and team cycles.
	mux.HandleFunc("GET /teams/{teamId}/cycle-mode", s.h(s.webGetCycleMode))
	mux.HandleFunc("PUT /teams/{teamId}/cycle-mode", s.h(s.webSetCycleMode))
	mux.HandleFunc("PATCH /teams/{teamId}/cycle-mode", s.h(s.webSetCycleMode))
	mux.HandleFunc("POST /teams/{teamId}/cycles", s.h(s.webCreateTeamCycle))
	mux.HandleFunc("GET /teams/{teamId}/cycles/velocity", s.h(s.webTeamCycleVelocity))

	// Cycle extras the Home and cycle pages read.
	mux.HandleFunc("GET /projects/{projectRef}/cycles/groups", s.h(s.webProjectCycleGroups))
	mux.HandleFunc("GET /cycles/{cycleId}/capacity", s.h(s.webCycleCapacity))
	mux.HandleFunc("GET /workspaces/{workspaceId}/cycles/velocity", s.h(s.webWorkspaceCycleVelocity))

	// Initiative lists and options of a workspace.
	mux.HandleFunc("GET /projects/{projectRef}/initiatives/groups", s.h(s.webProjectInitiativeGroups))
	mux.HandleFunc("GET /workspaces/{workspaceId}/initiatives", s.h(s.webWorkspaceInitiatives))
	mux.HandleFunc("POST /workspaces/{workspaceId}/initiatives", s.h(s.webCreateWorkspaceInitiative))
	mux.HandleFunc("GET /workspaces/{workspaceId}/initiatives/groups", s.h(s.webWorkspaceInitiativeGroups))
	mux.HandleFunc("GET /workspaces/{workspaceId}/initiatives/awaiting", s.h(s.webAwaitingInitiatives))
	mux.HandleFunc("GET /workspaces/{workspaceId}/initiatives/permissions", s.h(s.webInitiativePermissions))
	mux.HandleFunc("GET /workspaces/{workspaceId}/initiatives/owners/options", s.h(s.webInitiativeOwnerOptions))
	mux.HandleFunc("GET /workspaces/{workspaceId}/initiatives/labels/options", s.h(s.webInitiativeLabelOptions))
	mux.HandleFunc("GET /workspaces/{workspaceId}/initiatives/linkable", s.h(s.webLinkableInitiatives))

	s.registerFavoritesWeb(mux)
	s.registerOrgAvatars(mux)
}

// ---------------- cycles ----------------

func (s *Server) cycleResponseMap(ctx context.Context, c *store.Cycle) map[string]any {
	total, completed, canceled, _ := s.Store.CycleProgress(ctx, c.ID)
	var projectID any
	if c.TeamID == nil {
		projectID = c.ProjectID
	}
	return map[string]any{
		"id": c.ID, "projectId": projectID, "teamId": c.TeamID,
		"name": c.Name, "goal": c.Goal,
		"startDate": c.StartDate.Format("2006-01-02"), "endDate": c.EndDate.Format("2006-01-02"), "completedAt": c.CompletedAt,
		"status":    webCycleStatus(c.StartDate, c.EndDate, c.CompletedAt),
		"createdAt": c.CreatedAt, "updatedAt": c.UpdatedAt,
		"progress": map[string]any{"completed": completed, "canceled": canceled, "total": total, "hidden": 0},
	}
}

func (s *Server) cycleOverCapacity(ctx context.Context, c *store.Cycle, siblings []store.Cycle) bool {
	if webCycleStatus(c.StartDate, c.EndDate, c.CompletedAt) != "upcoming" {
		return false
	}
	total, _, _, _ := s.Store.CycleProgress(ctx, c.ID)
	sum, n := 0, 0
	for i := range siblings {
		if siblings[i].CompletedAt == nil {
			continue
		}
		_, done, _, _ := s.Store.CycleProgress(ctx, siblings[i].ID)
		sum += done
		n++
		if n == 3 {
			break
		}
	}
	if n == 0 {
		return false
	}
	return total > sum/n
}

func (s *Server) cycleListMaps(ctx context.Context, cycles []store.Cycle) []map[string]any {
	out := []map[string]any{}
	for i := range cycles {
		m := s.cycleResponseMap(ctx, &cycles[i])
		m["overCapacity"] = s.cycleOverCapacity(ctx, &cycles[i], cycles)
		out = append(out, m)
	}
	return out
}

// cycleMeasure is a count of issues as points.
func cycleMeasure(list []store.IssueWithMeta) map[string]any {
	points := 0.0
	for _, x := range list {
		if x.EstimatePoints != nil {
			points += *x.EstimatePoints
		}
	}
	return map[string]any{"issues": len(list), "points": points}
}

func cycleMeasureMinutes(list []store.IssueWithMeta) int {
	minutes := 0
	for _, x := range list {
		if x.EstimateMinutes != nil {
			minutes += *x.EstimateMinutes
		}
	}
	return minutes
}

func cycleIssueList(issues []store.IssueWithMeta, keep func(store.IssueWithMeta) bool) []store.IssueWithMeta {
	out := []store.IssueWithMeta{}
	for _, x := range issues {
		if keep(x) {
			out = append(out, x)
		}
	}
	return out
}

func (s *Server) cycleReportMap(r *http.Request, c *store.Cycle) map[string]any {
	issues, _ := s.Store.CycleIssues(r.Context(), c.ID)
	completed := cycleIssueList(issues, func(x store.IssueWithMeta) bool { return x.StateType == "completed" })
	started := cycleIssueList(issues, func(x store.IssueWithMeta) bool {
		return x.StateType != "backlog" && x.StateType != "canceled"
	})

	people := map[string]map[string]any{}
	peopleOrder := []string{}
	for _, x := range issues {
		key := ""
		if x.AssigneeUserID != nil {
			key = *x.AssigneeUserID
		}
		if _, ok := people[key]; !ok {
			var userID any
			if key != "" {
				userID = key
			}
			people[key] = map[string]any{"userId": userID, "total": map[string]any{"issues": 0, "points": 0.0},
				"completed": map[string]any{"issues": 0, "points": 0.0}}
			peopleOrder = append(peopleOrder, key)
		}
		addMeasure(people[key]["total"], x)
		if x.StateType == "completed" {
			addMeasure(people[key]["completed"], x)
		}
	}
	peopleOut := []map[string]any{}
	for _, key := range peopleOrder {
		peopleOut = append(peopleOut, people[key])
	}

	labels := map[int]map[string]any{}
	labelOrder := []int{}
	for _, x := range issues {
		for _, id := range x.LabelIDs {
			if _, ok := labels[id]; !ok {
				labels[id] = map[string]any{"labelId": id, "total": map[string]any{"issues": 0, "points": 0.0},
					"completed": map[string]any{"issues": 0, "points": 0.0}}
				labelOrder = append(labelOrder, id)
			}
			addMeasure(labels[id]["total"], x)
			if x.StateType == "completed" {
				addMeasure(labels[id]["completed"], x)
			}
		}
	}
	labelsOut := []map[string]any{}
	for _, id := range labelOrder {
		labelsOut = append(labelsOut, labels[id])
	}

	workload := []map[string]any{}
	loggedPeople := []map[string]any{}
	totalLogged, totalEstimate := 0, 0
	usual := s.usualPerPerson(r.Context(), s.previousCycles(r.Context(), c, 3))
	for _, key := range peopleOrder {
		var userID any
		if key != "" {
			userID = key
		}
		list := cycleIssueList(issues, func(x store.IssueWithMeta) bool {
			return (x.AssigneeUserID == nil && key == "") || (x.AssigneeUserID != nil && *x.AssigneeUserID == key)
		})
		points := 0.0
		for _, x := range list {
			if x.EstimatePoints != nil {
				points += *x.EstimatePoints
			}
		}
		var usualPoints, usualMinutes any
		if u, ok := usual[key]; ok {
			usualPoints, usualMinutes = round2(u["points"]), int(math.Round(u["minutes"]))
		}
		workload = append(workload, map[string]any{"userId": userID, "points": points,
			"estimateMinutes": cycleMeasureMinutes(list), "usualPoints": usualPoints, "usualEstimateMinutes": usualMinutes})
		logged, estimate := 0, 0
		for _, x := range list {
			logged += s.Store.IssueLoggedMinutes(r.Context(), x.ID)
			if x.EstimateMinutes != nil {
				estimate += *x.EstimateMinutes
			}
		}
		totalLogged += logged
		totalEstimate += estimate
		loggedPeople = append(loggedPeople, map[string]any{"userId": userID, "loggedMinutes": logged, "estimateMinutes": estimate})
	}

	added, moved := s.cycleReportIssueChanges(r.Context(), c)
	addedIssues, addedPoints := 0, 0.0
	for _, item := range added {
		addedIssues++
		if p, ok := item["points"].(float64); ok {
			addedPoints += p
		}
	}
	movedIssues, movedPoints := 0, 0.0
	for _, item := range moved {
		movedIssues++
		if p, ok := item["points"].(float64); ok {
			movedPoints += p
		}
	}
	scope := cycleMeasure(issues)
	scopeIssues, _ := scope["issues"].(int)
	scopePoints, _ := scope["points"].(float64)
	plannedIssues := scopeIssues - addedIssues
	if plannedIssues < 0 {
		plannedIssues = 0
	}
	plannedPoints := scopePoints - addedPoints
	if plannedPoints < 0 {
		plannedPoints = 0
	}

	return map[string]any{
		"cycleId": c.ID,
		"days":    s.cycleReportDays(r.Context(), c),
		"summary": map[string]any{
			"scope": scope, "planned": countMap(plannedIssues, plannedPoints),
			"added":   countMap(addedIssues, addedPoints),
			"started": cycleMeasure(started), "completed": cycleMeasure(completed),
			"movedOn": countMap(movedIssues, movedPoints),
		},
		"addedIssues": added, "movedIssues": moved,
		"people": peopleOut, "labels": labelsOut,
		"timeInColumns": s.cycleColumnTimes(r.Context(), c, issues),
		"waiting":       s.cycleWaitingIssues(r.Context(), c),
		"workload":      workload,
		"logged": map[string]any{
			"people": loggedPeople,
			"total":  map[string]any{"loggedMinutes": totalLogged, "estimateMinutes": totalEstimate},
		},
	}
}

func addMeasure(v any, x store.IssueWithMeta) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	if n, ok := m["issues"].(int); ok {
		m["issues"] = n + 1
	}
	points := 0.0
	if x.EstimatePoints != nil {
		points = *x.EstimatePoints
	}
	if f, ok := m["points"].(float64); ok {
		m["points"] = f + points
	}
}

func (s *Server) webProjectCycleGroups(w http.ResponseWriter, r *http.Request) error {
	p, team, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var cycles []store.Cycle
	if team != nil {
		cycles, err = s.Store.ProjectAndTeamCycles(r.Context(), p.ID, team.ID, true)
	} else {
		cycles, err = s.Store.Cycles(r.Context(), p.ID, true)
	}
	if err != nil {
		return err
	}
	return s.ok(w, s.cycleGroups(r, cycles))
}

func (s *Server) cycleGroups(r *http.Request, cycles []store.Cycle) []map[string]any {
	key := r.URL.Query().Get("key")
	page := queryInt(r, "page", 1)
	pageSize := queryInt(r, "pageSize", 20)
	groups := []map[string]any{}
	for _, status := range []string{"active", "upcoming", "completed"} {
		if key != "" && key != status {
			continue
		}
		items := []map[string]any{}
		for i := range cycles {
			m := s.cycleResponseMap(r.Context(), &cycles[i])
			if m["status"] != status {
				continue
			}
			m["overCapacity"] = s.cycleOverCapacity(r.Context(), &cycles[i], cycles)
			m["movedOn"] = 0
			if status == "completed" {
				_, moved := s.cycleReportIssueChanges(r.Context(), &cycles[i])
				m["movedOn"] = len(moved)
			}
			items = append(items, m)
		}
		total := len(items)
		start := (page - 1) * pageSize
		if start > total {
			start = total
		}
		end := start + pageSize
		if end > total {
			end = total
		}
		groups = append(groups, map[string]any{"key": status, "items": items[start:end], "total": total})
	}
	return groups
}

func (s *Server) webWorkspaceCyclesFlat(r *http.Request, ws *store.Workspace) ([]map[string]any, []map[string]any, error) {
	u, err := s.requireUser(r)
	if err != nil {
		return nil, nil, err
	}
	all := s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID)
	teams, err := s.Store.Teams(r.Context(), ws.ID, u.ID, all)
	if err != nil {
		return nil, nil, err
	}
	projects, _ := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, all)
	teamByID := map[int]store.Team{}
	for _, t := range teams {
		teamByID[t.ID] = t
	}
	planned := r.URL.Query().Get("status") == "planned"
	filterIDs := map[int]bool{}
	if raw := r.URL.Query().Get("ids"); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
				filterIDs[n] = true
			}
		}
	}
	out := []map[string]any{}
	projectList := []map[string]any{}
	for _, p := range projects {
		if len(filterIDs) > 0 && !filterIDs[p.ID] {
			continue
		}
		projectList = append(projectList, map[string]any{
			"id": p.ID, "key": p.Key, "name": p.Name, "ref": p.Key,
		})
		cycles, err := s.Store.Cycles(r.Context(), p.ID, true)
		if err != nil {
			continue
		}
		team := teamByID[p.TeamID]
		for i := range cycles {
			c := cycles[i]
			status := webCycleStatus(c.StartDate, c.EndDate, c.CompletedAt)
			if planned && status == "completed" {
				continue
			}
			teamRef := team.Slug
			if teamRef == "" && team.ID != 0 {
				teamRef = strconv.Itoa(team.ID)
			}
			m := s.cycleResponseMap(r.Context(), &c)
			m["overCapacity"] = s.cycleOverCapacity(r.Context(), &c, cycles)
			m["teamName"], m["teamRef"] = team.Name, teamRef
			m["projectRef"], m["projectKey"], m["projectName"] = teamRef+"."+p.Key, p.Key, p.Name
			out = append(out, m)
		}
	}
	for _, t := range teams {
		if !s.Store.TeamRunsTeamCycles(r.Context(), t.ID) {
			continue
		}
		inFilter := len(filterIDs) == 0
		for _, p := range projects {
			if p.TeamID == t.ID && filterIDs[p.ID] {
				inFilter = true
			}
		}
		if !inFilter {
			continue
		}
		teamRef := t.Slug
		if teamRef == "" {
			teamRef = strconv.Itoa(t.ID)
		}
		cycles, _ := s.Store.TeamCycles(r.Context(), t.ID, true)
		for i := range cycles {
			c := cycles[i]
			status := webCycleStatus(c.StartDate, c.EndDate, c.CompletedAt)
			if planned && status == "completed" {
				continue
			}
			m := s.cycleResponseMap(r.Context(), &c)
			m["overCapacity"] = s.cycleOverCapacity(r.Context(), &c, cycles)
			m["teamName"], m["teamRef"] = t.Name, teamRef
			m["projectRef"], m["projectKey"], m["projectName"] = nil, nil, nil
			out = append(out, m)
		}
	}
	return out, projectList, nil
}

func (s *Server) webWorkspaceCycles(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	out, _, err := s.webWorkspaceCyclesFlat(r, ws)
	if err != nil {
		return err
	}
	return s.ok(w, out)
}

func (s *Server) webWorkspaceCycleGroups(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	all, _, err := s.webWorkspaceCyclesFlat(r, ws)
	if err != nil {
		return err
	}
	key := r.URL.Query().Get("key")
	page := queryInt(r, "page", 1)
	pageSize := queryInt(r, "pageSize", 20)
	groups := []map[string]any{}
	for _, st := range []string{"active", "upcoming", "completed"} {
		if key != "" && key != st {
			continue
		}
		items := []map[string]any{}
		for _, c := range all {
			if c["status"] != st {
				continue
			}
			c["movedOn"] = 0
			items = append(items, c)
		}
		total := len(items)
		start := (page - 1) * pageSize
		if start > total {
			start = total
		}
		end := start + pageSize
		if end > total {
			end = total
		}
		groups = append(groups, map[string]any{"key": st, "items": items[start:end], "total": total})
	}
	return s.ok(w, groups)
}

func (s *Server) webWorkspaceCompletedCycles(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	all, _, err := s.webWorkspaceCyclesFlat(r, ws)
	if err != nil {
		return err
	}
	filtered := []map[string]any{}
	for _, c := range all {
		if c["status"] == "completed" {
			filtered = append(filtered, c)
		}
	}
	page := queryInt(r, "page", 1)
	pageSize := queryInt(r, "pageSize", 20)
	total := len(filtered)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return s.ok(w, webPage(filtered[start:end], total, page, pageSize))
}

func (s *Server) webCyclePermissions(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	all := s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID)
	teams, _ := s.Store.Teams(r.Context(), ws.ID, u.ID, all)
	projects, _ := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, all)
	teamIDs := []int{}
	for _, t := range teams {
		teamIDs = append(teamIDs, t.ID)
	}
	projectIDs := []int{}
	for _, p := range projects {
		projectIDs = append(projectIDs, p.ID)
	}
	return s.ok(w, map[string]any{
		"createTeams": teamIDs, "editTeams": teamIDs, "deleteTeams": teamIDs,
		"createProjects": projectIDs, "editProjects": projectIDs, "deleteProjects": projectIDs,
	})
}

func (s *Server) webCycleCapacity(w http.ResponseWriter, r *http.Request) error {
	c, _, err := s.resolveCycle(r)
	if err != nil {
		return err
	}
	issues, _ := s.Store.CycleIssues(r.Context(), c.ID)
	planned := map[string]any{"issues": len(issues), "points": 0.0, "minutes": cycleMeasureMinutes(issues)}
	points := 0.0
	for _, x := range issues {
		if x.EstimatePoints != nil {
			points += *x.EstimatePoints
		}
	}
	planned["points"] = points

	previous := s.previousCycles(r.Context(), c, 3)
	usualPeople := s.usualPerPerson(r.Context(), previous)
	var usual map[string]any
	if len(previous) > 0 {
		sumIssues, sumPoints, sumMinutes := 0, 0.0, 0
		for _, prev := range previous {
			list, _ := s.Store.CycleIssues(r.Context(), prev.ID)
			done := cycleIssueList(list, func(x store.IssueWithMeta) bool { return x.StateType == "completed" })
			sumIssues += len(done)
			sumMinutes += cycleMeasureMinutes(done)
			for _, x := range done {
				if x.EstimatePoints != nil {
					sumPoints += *x.EstimatePoints
				}
			}
		}
		n := float64(len(previous))
		usual = map[string]any{"issues": int(float64(sumIssues) / n), "points": sumPoints / n, "minutes": int(float64(sumMinutes) / n)}
	}

	people := map[string]map[string]any{}
	order := []string{}
	for _, x := range issues {
		key := ""
		if x.AssigneeUserID != nil {
			key = *x.AssigneeUserID
		}
		if _, ok := people[key]; !ok {
			var userID any
			if key != "" {
				userID = key
			}
			people[key] = map[string]any{"userId": userID,
				"planned": map[string]any{"issues": 0, "points": 0.0, "minutes": 0}, "usual": nil}
			order = append(order, key)
		}
		addMeasure(people[key]["planned"], x)
		if x.EstimateMinutes != nil {
			m := people[key]["planned"].(map[string]any)
			m["minutes"] = m["minutes"].(int) + *x.EstimateMinutes
		}
	}
	peopleOut := []map[string]any{}
	for _, key := range order {
		if u, ok := usualPeople[key]; ok {
			people[key]["usual"] = map[string]any{
				"issues": int(math.Round(u["issues"])), "points": round2(u["points"]), "minutes": int(math.Round(u["minutes"])),
			}
		}
		peopleOut = append(peopleOut, people[key])
	}
	return s.ok(w, map[string]any{"cycles": len(previous), "planned": planned, "usual": usual, "people": peopleOut})
}

func (s *Server) cycleVelocityMap(r *http.Request, p *store.Project, limit int) map[string]any {
	if limit <= 0 {
		limit = 7
	}
	cycles, _ := s.Store.Cycles(r.Context(), p.ID, true)
	if team, err := s.Store.TeamByID(r.Context(), p.TeamID); err == nil {
		if teamCycles, err := s.Store.TeamCycles(r.Context(), team.ID, true); err == nil {
			cycles = append(cycles, teamCycles...)
		}
	}
	finished := []store.Cycle{}
	for _, c := range cycles {
		if c.CompletedAt != nil {
			finished = append(finished, c)
		}
	}
	sort.SliceStable(finished, func(i, j int) bool {
		if !finished[i].StartDate.Equal(finished[j].StartDate) {
			return finished[i].StartDate.Before(finished[j].StartDate)
		}
		return finished[i].ID < finished[j].ID
	})
	if len(finished) > limit {
		finished = finished[len(finished)-limit:]
	}
	items := []map[string]any{}
	for i := range finished {
		c := finished[i]
		issues, _ := s.Store.CycleIssues(r.Context(), c.ID)
		done := cycleIssueList(issues, func(x store.IssueWithMeta) bool { return x.StateType == "completed" })
		items = append(items, map[string]any{
			"id": c.ID, "name": c.Name, "startDate": c.StartDate, "endDate": c.EndDate,
			"completedAt": c.CompletedAt, "planned": cycleMeasure(issues),
			"added": map[string]any{"issues": 0, "points": 0.0}, "completed": cycleMeasure(done),
			"movedOn": map[string]any{"issues": 0, "points": 0.0},
		})
	}
	return map[string]any{"cycles": items}
}

func (s *Server) webWorkspaceCycleVelocity(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	all := s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID)
	projects, _ := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, all)
	count := queryInt(r, "count", 6)
	owners := []map[string]any{}
	for _, p := range projects {
		team, _ := s.Store.TeamByID(r.Context(), p.TeamID)
		ref := teamRefOf(team)
		owners = append(owners, map[string]any{
			"projectId": p.ID, "teamId": nil, "teamName": teamName(team), "teamRef": ref,
			"projectRef": ref + "." + p.Key, "projectKey": p.Key, "projectName": p.Name,
			"cycles": s.cycleVelocityMap(r, &p, count)["cycles"],
		})
	}
	return s.ok(w, map[string]any{"owners": owners})
}

func teamName(t *store.Team) string {
	if t == nil {
		return ""
	}
	return t.Name
}

// ---------------- initiatives ----------------

func (s *Server) initiativeResponseMap(r *http.Request, x *store.Initiative, u *store.User) map[string]any {
	p, team, ws, _ := s.projectByID(r, x.ProjectID)
	teamID := x.TeamID
	if teamID == nil && team != nil {
		id := team.ID
		teamID = &id
	}
	var teamObj any
	if team != nil {
		teamObj = map[string]any{"id": team.ID, "name": team.Name, "ref": teamRefOf(team), "image": nil}
	}
	issues, _ := s.Store.InitiativeIssues(r.Context(), x.ID)
	progress := map[string]int{"completed": 0, "canceled": 0, "total": len(issues)}
	projects := []map[string]any{}
	seen := map[int]bool{}
	for _, issue := range issues {
		switch issue.StateType {
		case "completed":
			progress["completed"]++
		case "canceled":
			progress["canceled"]++
		}
		if !seen[issue.ProjectID] {
			seen[issue.ProjectID] = true
			if ip, err := s.Store.ProjectByID(r.Context(), issue.ProjectID); err == nil {
				it, _ := s.Store.TeamByID(r.Context(), ip.TeamID)
				projects = append(projects, map[string]any{
					"id": ip.ID, "key": ip.Key, "ref": teamRefOf(it) + "." + ip.Key, "name": ip.Name,
				})
			}
		}
	}
	labels, _ := s.Store.InitiativeLabels(r.Context(), x.ID)
	labelIDs := []int{}
	labelMaps := []map[string]any{}
	for _, l := range labels {
		labelIDs = append(labelIDs, l.ID)
		labelMaps = append(labelMaps, map[string]any{"id": l.ID, "name": l.Name, "color": l.Color})
	}
	var owner any
	if x.OwnerUserID != nil {
		if ou, err := s.Store.UserByID(r.Context(), *x.OwnerUserID); err == nil {
			owner = map[string]any{"id": ou.ID, "name": ou.Name, "image": store.AvatarImage(ou.ID, ou.Image)}
		}
	}
	favorite := false
	if ids, err := s.Store.InitiativeFavoriteIDs(r.Context(), x.ProjectID, u.ID); err == nil {
		for _, id := range ids {
			if id == x.ID {
				favorite = true
			}
		}
	}
	var workspaceID any
	if ws != nil {
		workspaceID = ws.ID
	}
	editable := p != nil && s.canManageProject(r, u, p)
	return map[string]any{
		"id": x.ID, "workspaceId": workspaceID, "teamId": teamID, "team": teamObj,
		"projects": projects, "title": x.Title, "description": x.Description, "status": x.Status,
		"ownerUserId": x.OwnerUserID, "owner": owner, "priority": x.Priority,
		"startDate": dateOrNil(x.StartDate), "targetDate": dateOrNil(x.TargetDate), "position": x.Position,
		"createdAt": x.CreatedAt, "updatedAt": x.UpdatedAt,
		"labelIds": labelIDs, "labels": labelMaps, "progress": progress,
		"health": initiativeHealth(x, progress), "favorite": favorite,
		"editable": editable, "deletable": editable,
	}
}

func initiativeHealth(x *store.Initiative, progress map[string]int) any {
	if x.TargetDate == nil || progress["total"] == 0 {
		return nil
	}
	span := x.TargetDate.Sub(x.CreatedAt).Hours()
	if span <= 0 {
		return "at_risk"
	}
	expected := time.Since(x.CreatedAt).Hours() / span
	ratio := float64(progress["completed"]) / float64(progress["total"])
	switch {
	case ratio+0.15 < expected:
		return "off_track"
	case ratio < expected:
		return "at_risk"
	default:
		return "on_track"
	}
}

func (s *Server) initiativeListMaps(r *http.Request, u *store.User, list []store.Initiative) []map[string]any {
	out := []map[string]any{}
	for i := range list {
		out = append(out, s.initiativeResponseMap(r, &list[i], u))
	}
	return out
}

// initiativeFiltered applies the list filters the web app sends.
func initiativeFiltered(list []store.Initiative, r *http.Request) []store.Initiative {
	q := r.URL.Query()
	csv := func(key string) map[string]bool {
		out := map[string]bool{}
		for _, part := range strings.Split(q.Get(key), ",") {
			if part = strings.TrimSpace(part); part != "" {
				out[part] = true
			}
		}
		return out
	}
	statuses, owners, priorities, teams := csv("status"), csv("owner"), csv("priority"), csv("team")
	search := strings.ToLower(strings.TrimSpace(q.Get("search")))
	out := []store.Initiative{}
	for _, x := range list {
		if len(statuses) > 0 && !statuses[x.Status] {
			continue
		}
		ownerKey := "none"
		if x.OwnerUserID != nil {
			ownerKey = *x.OwnerUserID
		}
		if len(owners) > 0 && !owners[ownerKey] {
			continue
		}
		priorityKey := "none"
		if x.Priority != nil {
			priorityKey = *x.Priority
		}
		if len(priorities) > 0 && !priorities[priorityKey] {
			continue
		}
		teamKey := "none"
		if x.TeamID != nil {
			teamKey = strconv.Itoa(*x.TeamID)
		}
		if len(teams) > 0 && !teams[teamKey] {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(x.Title), search) {
			continue
		}
		out = append(out, x)
	}
	switch q.Get("sort") {
	case "title":
		sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title) })
	case "priority":
		sort.SliceStable(out, func(i, j int) bool { return priorityRank(out[i].Priority) < priorityRank(out[j].Priority) })
	case "targetDate":
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].TargetDate == nil {
				return false
			}
			if out[j].TargetDate == nil {
				return true
			}
			return out[i].TargetDate.Before(*out[j].TargetDate)
		})
	case "startDate":
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].StartDate == nil {
				return false
			}
			if out[j].StartDate == nil {
				return true
			}
			return out[i].StartDate.Before(*out[j].StartDate)
		})
	case "createdAt":
		sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	case "updatedAt":
		sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt.Before(out[j].UpdatedAt) })
	}
	if strings.EqualFold(q.Get("dir"), "desc") {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out
}

func priorityRank(p *string) string {
	if p == nil {
		return "zzz"
	}
	return *p
}

func (s *Server) initiativeGroups(r *http.Request, u *store.User, list []store.Initiative) []map[string]any {
	grouping := r.URL.Query().Get("group")
	if grouping == "" {
		grouping = "status"
	}
	pageSize := queryInt(r, "pageSize", 20)
	order := []string{}
	items := map[string][]map[string]any{}
	for i := range list {
		x := list[i]
		key := "all"
		switch grouping {
		case "status":
			key = x.Status
		case "priority":
			key = "none"
			if x.Priority != nil {
				key = *x.Priority
			}
		case "owner":
			key = "none"
			if x.OwnerUserID != nil {
				key = *x.OwnerUserID
			}
		case "team":
			key = "none"
			if x.TeamID != nil {
				key = strconv.Itoa(*x.TeamID)
			}
		}
		if _, ok := items[key]; !ok {
			order = append(order, key)
		}
		items[key] = append(items[key], s.initiativeResponseMap(r, &list[i], u))
	}
	out := []map[string]any{}
	for _, key := range order {
		all := items[key]
		total := len(all)
		if pageSize > 0 && len(all) > pageSize {
			all = all[:pageSize]
		}
		out = append(out, map[string]any{"key": key, "items": all, "total": total})
	}
	return out
}

func (s *Server) webProjectInitiativeGroups(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	list, err := s.Store.Initiatives(r.Context(), p.ID, "")
	if err != nil {
		return err
	}
	list = initiativeFiltered(list, r)
	return s.ok(w, s.initiativeGroups(r, u, list))
}

func (s *Server) webWorkspaceInitiatives(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	list, err := s.Store.InitiativesForWorkspace(r.Context(), ws.ID)
	if err != nil {
		return err
	}
	list = initiativeFiltered(list, r)
	page := queryInt(r, "page", 1)
	pageSize := queryInt(r, "pageSize", 50)
	total := len(list)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return s.ok(w, webPage(s.initiativeListMaps(r, u, list[start:end]), total, page, pageSize))
}

func (s *Server) webCreateWorkspaceInitiative(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	var in struct {
		Title       string  `json:"title"`
		Description string  `json:"description"`
		Status      string  `json:"status"`
		OwnerUserID *string `json:"ownerUserId"`
		Priority    *string `json:"priority"`
		StartDate   *string `json:"startDate"`
		TargetDate  *string `json:"targetDate"`
		TeamID      *int    `json:"teamId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Title) == "" {
		return badRequest("An initiative needs a title")
	}
	projectID, err := s.Store.FirstProjectInWorkspace(r.Context(), ws.ID, in.TeamID)
	if err != nil {
		return badRequest("Create a project first")
	}
	if in.Status == "" {
		in.Status = "planned"
	}
	x := &store.Initiative{ProjectID: projectID, TeamID: in.TeamID, Title: strings.TrimSpace(in.Title),
		Description: in.Description, Status: in.Status, OwnerUserID: in.OwnerUserID, Priority: in.Priority,
		StartDate: parseTimePtr(in.StartDate), TargetDate: parseTimePtr(in.TargetDate)}
	if err := s.Store.CreateInitiative(r.Context(), x); err != nil {
		return err
	}
	full, err := s.Store.InitiativeByID(r.Context(), x.ID)
	if err != nil {
		return err
	}
	return s.created(w, s.initiativeResponseMap(r, full, u))
}

func (s *Server) webWorkspaceInitiativeGroups(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	list, err := s.Store.InitiativesForWorkspace(r.Context(), ws.ID)
	if err != nil {
		return err
	}
	list = initiativeFiltered(list, r)
	return s.ok(w, s.initiativeGroups(r, u, list))
}

func (s *Server) webAwaitingInitiatives(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	dueTo := r.URL.Query().Get("dueTo")
	var due time.Time
	if dueTo != "" {
		due = parseDate(dueTo)
	}
	list, err := s.Store.InitiativesForWorkspace(r.Context(), ws.ID)
	if err != nil {
		return err
	}
	out := []map[string]any{}
	for i := range list {
		x := list[i]
		if x.Status == "completed" || x.Status == "canceled" || x.TargetDate == nil {
			continue
		}
		if !due.IsZero() && x.TargetDate.After(due.Add(24*time.Hour)) {
			continue
		}
		m := s.initiativeResponseMap(r, &x, u)
		if m["health"] == "on_track" {
			continue
		}
		out = append(out, m)
	}
	return s.ok(w, out)
}

func (s *Server) webInitiativePermissions(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	all := s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID)
	teams, _ := s.Store.Teams(r.Context(), ws.ID, u.ID, all)
	createTeams := []int{}
	for _, t := range teams {
		if s.canManageTeam(r, u, &t) {
			createTeams = append(createTeams, t.ID)
		}
	}
	canWrite := len(createTeams) > 0 || all
	return s.ok(w, map[string]any{"read": true, "create": canWrite, "edit": canWrite,
		"delete": canWrite, "createTeams": createTeams})
}

func (s *Server) webInitiativeOwnerOptions(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	teams, _ := s.Store.Teams(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	seen := map[string]bool{}
	out := []map[string]any{}
	for _, t := range teams {
		members, _ := s.Store.TeamMembers(r.Context(), t.ID)
		for _, m := range members {
			if m.IsAgent || seen[m.ID] {
				continue
			}
			if search != "" && !strings.Contains(strings.ToLower(m.Name), search) {
				continue
			}
			seen[m.ID] = true
			out = append(out, map[string]any{"userId": m.ID, "name": m.Name, "image": store.AvatarImage(m.ID, m.Image)})
		}
	}
	return s.ok(w, out)
}

func (s *Server) webInitiativeLabelOptions(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	projects, _ := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	if raw := r.URL.Query().Get("teamId"); raw != "" {
		if teamID, err := strconv.Atoi(raw); err == nil {
			filtered := []store.Project{}
			for _, p := range projects {
				if p.TeamID == teamID {
					filtered = append(filtered, p)
				}
			}
			projects = filtered
		}
	}
	labels := []store.Label{}
	groups := []store.LabelGroup{}
	for _, p := range projects {
		l, _ := s.Store.Labels(r.Context(), p.ID)
		g, _ := s.Store.LabelGroups(r.Context(), p.ID)
		labels = append(labels, l...)
		groups = append(groups, g...)
	}
	if labels == nil {
		labels = []store.Label{}
	}
	if groups == nil {
		groups = []store.LabelGroup{}
	}
	return s.ok(w, map[string]any{"labels": labels, "groups": groups})
}

func (s *Server) webLinkableInitiatives(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	search := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))
	list, err := s.Store.InitiativesForWorkspace(r.Context(), ws.ID)
	if err != nil {
		return err
	}
	out := []map[string]any{}
	for i := range list {
		x := list[i]
		if x.Status == "completed" || x.Status == "canceled" {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(x.Title), search) {
			continue
		}
		var teamObj any
		teamID := x.TeamID
		if teamID == nil {
			if p, err := s.Store.ProjectByID(r.Context(), x.ProjectID); err == nil {
				id := p.TeamID
				teamID = &id
			}
		}
		if teamID != nil {
			if t, err := s.Store.TeamByID(r.Context(), *teamID); err == nil {
				teamObj = map[string]any{"id": t.ID, "name": t.Name, "ref": teamRefOf(t), "image": nil}
			}
		}
		out = append(out, map[string]any{"id": x.ID, "title": x.Title, "status": x.Status, "team": teamObj})
		if search == "" && len(out) == 5 {
			break
		}
	}
	return s.ok(w, out)
}

func (s *Server) initiativeReportMap(r *http.Request, x *store.Initiative) map[string]any {
	issues, _ := s.Store.InitiativeIssues(r.Context(), x.ID)
	completed := cycleIssueList(issues, func(i store.IssueWithMeta) bool { return i.StateType == "completed" })

	type person struct {
		userID     any
		points     float64
		minutes    int
		logged     int
		total      int
		done       int
		donePoints float64
	}
	people := map[string]*person{}
	order := []string{}
	for _, issue := range issues {
		key := ""
		if issue.AssigneeUserID != nil {
			key = *issue.AssigneeUserID
		}
		p, ok := people[key]
		if !ok {
			p = &person{}
			if key != "" {
				p.userID = key
			}
			people[key] = p
			order = append(order, key)
		}
		pts := 0.0
		if issue.EstimatePoints != nil {
			pts = *issue.EstimatePoints
		}
		est := 0
		if issue.EstimateMinutes != nil {
			est = *issue.EstimateMinutes
		}
		p.total++
		p.points += pts
		p.minutes += est
		p.logged += s.Store.IssueLoggedMinutes(r.Context(), issue.ID)
		if issue.StateType == "completed" {
			p.done++
			p.donePoints += pts
		}
	}
	peopleOut := []map[string]any{}
	workload := []map[string]any{}
	loggedPeople := []map[string]any{}
	totalLogged, totalEstimate := 0, 0
	for _, key := range order {
		p := people[key]
		peopleOut = append(peopleOut, map[string]any{
			"userId": p.userID, "total": map[string]any{"issues": p.total, "points": p.points},
			"completed": map[string]any{"issues": p.done, "points": p.donePoints},
		})
		workload = append(workload, map[string]any{
			"userId": p.userID, "points": p.points, "estimateMinutes": p.minutes,
			"usualPoints": nil, "usualEstimateMinutes": nil,
		})
		loggedPeople = append(loggedPeople, map[string]any{
			"userId": p.userID, "loggedMinutes": p.logged, "estimateMinutes": p.minutes,
		})
		totalLogged += p.logged
		totalEstimate += p.minutes
	}

	labels := map[int]map[string]any{}
	labelOrder := []int{}
	for _, issue := range issues {
		for _, id := range issue.LabelIDs {
			if _, ok := labels[id]; !ok {
				labels[id] = map[string]any{"labelId": id,
					"total":     map[string]any{"issues": 0, "points": 0.0},
					"completed": map[string]any{"issues": 0, "points": 0.0}}
				labelOrder = append(labelOrder, id)
			}
			addMeasure(labels[id]["total"], issue)
			if issue.StateType == "completed" {
				addMeasure(labels[id]["completed"], issue)
			}
		}
	}
	labelsOut := []map[string]any{}
	for _, id := range labelOrder {
		labelsOut = append(labelsOut, labels[id])
	}

	scope := cycleMeasure(issues)
	target := dateOrNil(x.TargetDate)
	return map[string]any{
		"initiativeId": x.ID,
		"summary":      map[string]any{"scope": scope, "completed": cycleMeasure(completed)},
		"burnup":       s.initiativeBurnup(r.Context(), x, target),
		"people":       peopleOut, "labels": labelsOut,
		"timeInColumns": map[string]any{"cycleTimeDays": nil, "columns": []any{}},
		"waiting":       []any{},
		"workload":      workload,
		"logged": map[string]any{
			"people": loggedPeople,
			"total":  map[string]any{"loggedMinutes": totalLogged, "estimateMinutes": totalEstimate},
		},
	}
}

func dateOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02")
}
