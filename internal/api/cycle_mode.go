package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/store"
)

func (s *Server) webGetCycleMode(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	teamCycles := s.Store.TeamRunsTeamCycles(r.Context(), t.ID)
	finishing, deleting, moving, _ := s.Store.CycleModePreview(r.Context(), t.ID, !teamCycles)
	return s.ok(w, map[string]any{"teamCycles": teamCycles, "finishing": finishing, "deleting": deleting, "moving": moving})
}

func (s *Server) webSetCycleMode(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, t) {
		return forbidden("Only team managers can change cycle mode")
	}
	var in struct {
		TeamCycles bool `json:"teamCycles"`
		FirstCycle *struct {
			Name      string `json:"name"`
			Goal      string `json:"goal"`
			StartDate string `json:"startDate"`
			EndDate   string `json:"endDate"`
		} `json:"firstCycle"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	current := s.Store.TeamRunsTeamCycles(r.Context(), t.ID)
	if current == in.TeamCycles {
		return s.ok(w, map[string]any{"teamCycles": in.TeamCycles, "cycle": nil, "moved": 0})
	}
	if in.TeamCycles && in.FirstCycle == nil {
		return badRequest("Set up the first team cycle to switch")
	}
	start := time.Now()
	end := start.AddDate(0, 0, 14)
	if in.FirstCycle != nil {
		if in.FirstCycle.StartDate != "" {
			start = parseDate(in.FirstCycle.StartDate)
		}
		if in.FirstCycle.EndDate != "" {
			end = parseDate(in.FirstCycle.EndDate)
		}
	}
	if end.Before(start) {
		return badRequest("The cycle ends before it starts")
	}
	if in.TeamCycles && webCycleStatus(start, end, nil) == "completed" {
		return badRequest("The first team cycle must not have ended")
	}
	running, upcoming, _ := s.Store.CyclesLeavingMode(r.Context(), t.ID, in.TeamCycles)
	for _, c := range running {
		_ = s.Store.FinishCycle(r.Context(), c.ID)
	}
	for _, c := range upcoming {
		_ = s.Store.DeleteCycle(r.Context(), c.ID)
	}
	if err := s.Store.SetTeamCycles(r.Context(), t.ID, in.TeamCycles); err != nil {
		return err
	}
	var opened *store.Cycle
	if in.TeamCycles {
		name := strings.TrimSpace(in.FirstCycle.Name)
		if name == "" {
			name = "Cycle " + start.Format("Jan 2")
		}
		opened = &store.Cycle{TeamID: &t.ID, Name: name, Goal: in.FirstCycle.Goal, StartDate: start, EndDate: end}
		if err := s.Store.CreateCycle(r.Context(), opened); err != nil {
			return err
		}
	}
	moved := 0
	for _, c := range running {
		var target *int
		if opened != nil {
			target = &opened.ID
		}
		if n, err := s.Store.TransferCycleIssues(r.Context(), c.ID, target); err == nil {
			moved += n
		}
	}
	var cycleOut any
	if opened != nil {
		full, _ := s.Store.CycleByID(r.Context(), opened.ID)
		cycleOut = s.cycleResponseMap(r.Context(), full)
	}
	return s.ok(w, map[string]any{"teamCycles": in.TeamCycles, "cycle": cycleOut, "moved": moved})
}

func (s *Server) webCreateTeamCycle(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, t) {
		return forbidden("Only team managers can create cycles")
	}
	if !s.Store.TeamRunsTeamCycles(r.Context(), t.ID) {
		return statusErr(http.StatusConflict, "The team plans in cycles of each project")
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
	if end.Before(start) {
		return badRequest("The cycle ends before it starts")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "Cycle " + start.Format("Jan 2")
	}
	teamID := t.ID
	c := &store.Cycle{TeamID: &teamID, Name: name, Goal: in.Goal, StartDate: start, EndDate: end}
	if err := s.Store.CreateCycle(r.Context(), c); err != nil {
		return err
	}
	full, err := s.Store.CycleByID(r.Context(), c.ID)
	if err != nil {
		return err
	}
	return s.created(w, s.cycleResponseMap(r.Context(), full))
}

func (s *Server) webTeamCycleVelocity(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	if _, _, err := s.team(r, id); err != nil {
		return err
	}
	cycles, _ := s.Store.TeamCycles(r.Context(), id, true)
	finished := []store.Cycle{}
	for _, c := range cycles {
		if c.CompletedAt != nil {
			finished = append(finished, c)
		}
	}
	count := queryInt(r, "count", 7)
	if len(finished) > count {
		finished = finished[len(finished)-count:]
	}
	items := []map[string]any{}
	for _, c := range finished {
		issues, _ := s.Store.CycleIssues(r.Context(), c.ID)
		done := cycleIssueList(issues, func(x store.IssueWithMeta) bool { return x.StateType == "completed" })
		items = append(items, map[string]any{
			"id": c.ID, "name": c.Name, "startDate": c.StartDate, "endDate": c.EndDate,
			"completedAt": c.CompletedAt, "planned": cycleMeasure(issues),
			"added": map[string]any{"issues": 0, "points": 0.0}, "completed": cycleMeasure(done),
			"movedOn": map[string]any{"issues": 0, "points": 0.0},
		})
	}
	return s.ok(w, map[string]any{"cycles": items})
}
