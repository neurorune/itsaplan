package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

func (s *Server) registerAgents(mux *http.ServeMux) {
	// team agents
	mux.HandleFunc("GET /teams/{teamId}/ai-agents", s.h(s.listTeamAgents))
	mux.HandleFunc("GET /teams/{teamId}/ai-agents/tools", s.h(s.listBuiltinTools))
	mux.HandleFunc("POST /teams/{teamId}/ai-agents", s.h(s.createTeamAgent))
	mux.HandleFunc("GET /teams/{teamId}/ai-agents/{agentId}", s.h(s.getTeamAgent))
	mux.HandleFunc("PATCH /teams/{teamId}/ai-agents/{agentId}", s.h(s.updateTeamAgent))
	mux.HandleFunc("DELETE /teams/{teamId}/ai-agents/{agentId}", s.h(s.deleteTeamAgent))
	mux.HandleFunc("PUT /teams/{teamId}/ai-agents/{agentId}/projects", s.h(s.setAgentProjects))
	mux.HandleFunc("POST /teams/{teamId}/ai-agents/{agentId}/regenerate-key", s.h(s.regenerateAgentKey))
	mux.HandleFunc("GET /teams/{teamId}/ai-agents/{agentId}/runs", s.h(s.teamAgentRuns))
	mux.HandleFunc("GET /teams/{teamId}/ai-agents/{agentId}/traces", s.h(s.teamAgentTraces))
	mux.HandleFunc("GET /teams/{teamId}/ai-agents/{agentId}/traces/{traceId}", s.h(s.teamAgentTrace))
	mux.HandleFunc("GET /teams/{teamId}/ai-agents/{agentId}/invocation-secret", s.h(s.getInvocationSecret))
	mux.HandleFunc("POST /teams/{teamId}/ai-agents/{agentId}/invocation-secret", s.h(s.rotateInvocationSecret))
	mux.HandleFunc("POST /teams/{teamId}/ai-agents/{agentId}/invocation-test", s.h(s.testInvocation))
	mux.HandleFunc("GET /teams/{teamId}/ai-agents/{agentId}/skills", s.h(s.agentSkills))
	mux.HandleFunc("PUT /teams/{teamId}/ai-agents/{agentId}/skills", s.h(s.setAgentSkills))
	mux.HandleFunc("GET /teams/{teamId}/ai-agents/{agentId}/tool-configs", s.h(s.agentToolConfigs))
	mux.HandleFunc("PUT /teams/{teamId}/ai-agents/{agentId}/tool-configs", s.h(s.setAgentToolConfigs))
	mux.HandleFunc("GET /teams/{teamId}/agent-analytics", s.h(s.teamAgentAnalytics))

	// skills
	mux.HandleFunc("GET /teams/{teamId}/agent-skills", s.h(s.listSkills))
	mux.HandleFunc("GET /teams/{teamId}/agent-skills/options", s.h(s.listSkills))
	mux.HandleFunc("POST /teams/{teamId}/agent-skills", s.h(s.createSkill))
	mux.HandleFunc("GET /teams/{teamId}/agent-skills/{skillId}", s.h(s.getSkill))
	mux.HandleFunc("GET /teams/{teamId}/agent-skills/{skillId}/markdown", s.h(s.skillMarkdown))
	mux.HandleFunc("PATCH /teams/{teamId}/agent-skills/{skillId}", s.h(s.updateSkill))
	mux.HandleFunc("DELETE /teams/{teamId}/agent-skills/{skillId}", s.h(s.deleteSkill))

	// tools
	mux.HandleFunc("GET /teams/{teamId}/agent-tools", s.h(s.listTools))
	mux.HandleFunc("GET /teams/{teamId}/agent-tools/options", s.h(s.listTools))
	mux.HandleFunc("POST /teams/{teamId}/agent-tools", s.h(s.createTool))
	mux.HandleFunc("DELETE /teams/{teamId}/agent-tools/{agentToolId}", s.h(s.deleteTool))

	// integrations
	mux.HandleFunc("GET /teams/{teamId}/integrations/catalog", s.h(s.integrationCatalog))
	mux.HandleFunc("GET /teams/{teamId}/integrations/models/{provider}", s.h(s.providerModels))
	mux.HandleFunc("GET /teams/{teamId}/integrations/options", s.h(s.integrationOptions))
	mux.HandleFunc("GET /teams/{teamId}/integrations", s.h(s.listIntegrations))
	mux.HandleFunc("POST /teams/{teamId}/integrations", s.h(s.createIntegration))
	mux.HandleFunc("POST /teams/{teamId}/integrations/check", s.h(s.checkIntegration))
	mux.HandleFunc("PATCH /teams/{teamId}/integrations/{credentialId}", s.h(s.updateIntegration))
	mux.HandleFunc("DELETE /teams/{teamId}/integrations/{credentialId}", s.h(s.deleteIntegration))
	mux.HandleFunc("POST /teams/{teamId}/integrations/{credentialId}/check", s.h(s.checkIntegration))

	// project agents
	mux.HandleFunc("GET /projects/{projectRef}/ai-agents/options", s.h(s.projectAgentOptions))
	mux.HandleFunc("POST /projects/{projectRef}/ai-agents/{agentId}/run", s.h(s.runProjectAgent))
	mux.HandleFunc("POST /projects/{projectRef}/ai-agents/{agentId}/run/stream", s.h(s.runProjectAgent))
	mux.HandleFunc("GET /projects/{projectRef}/ai-agents/threads", s.h(s.projectThreads))
	mux.HandleFunc("GET /projects/{projectRef}/ai-agents/{agentId}/threads", s.h(s.agentThreads))
	mux.HandleFunc("PUT /projects/{projectRef}/ai-agents/{agentId}/threads/{threadId}/favorite", s.h(s.favoriteThread))
	mux.HandleFunc("DELETE /projects/{projectRef}/ai-agents/{agentId}/threads/{threadId}/favorite", s.h(s.unfavoriteThread))
	mux.HandleFunc("GET /projects/{projectRef}/ai-agents/{agentId}/threads/{threadId}/messages", s.h(s.threadMessages))
	mux.HandleFunc("PATCH /projects/{projectRef}/ai-agents/{agentId}/threads/{threadId}", s.h(s.updateThread))
	mux.HandleFunc("DELETE /projects/{projectRef}/ai-agents/{agentId}/threads/{threadId}", s.h(s.deleteThread))
	mux.HandleFunc("POST /projects/{projectRef}/ai-agents/{agentId}/chat", s.h(s.sendChat))
	mux.HandleFunc("GET /projects/{projectRef}/ai-agents/{agentId}/chat/{messageId}/events", s.h(s.chatEvents))
	mux.HandleFunc("GET /projects/{projectRef}/ai-agents/{agentId}/chat/{messageId}/stream", s.h(s.chatStream))
	mux.HandleFunc("POST /projects/{projectRef}/ai-agents/{agentId}/chat/{messageId}/cancel", s.h(s.cancelChat))

	// global agents
	mux.HandleFunc("GET /ai-agents", s.h(s.listGlobalAgents))
	mux.HandleFunc("GET /ai-agents/access", s.h(s.agentAccess))
	mux.HandleFunc("GET /ai-agents/threads", s.h(s.globalThreads))
	mux.HandleFunc("POST /ai-agents/{agentId}/run/stream", s.h(s.runGlobalAgent))
	mux.HandleFunc("PUT /ai-agents/{agentId}/threads/{threadId}/favorite", s.h(s.favoriteGlobalThread))
	mux.HandleFunc("DELETE /ai-agents/{agentId}/threads/{threadId}/favorite", s.h(s.unfavoriteGlobalThread))
	mux.HandleFunc("GET /ai-agents/{agentId}/threads/{threadId}/messages", s.h(s.globalThreadMessages))
	mux.HandleFunc("PATCH /ai-agents/{agentId}/threads/{threadId}", s.h(s.updateGlobalThread))
	mux.HandleFunc("DELETE /ai-agents/{agentId}/threads/{threadId}", s.h(s.deleteGlobalThread))
	mux.HandleFunc("POST /ai-agents/{agentId}/chat", s.h(s.sendGlobalChat))
	mux.HandleFunc("GET /ai-agents/{agentId}/chat/{messageId}/stream", s.h(s.chatStream))
	mux.HandleFunc("POST /ai-agents/{agentId}/chat/{messageId}/cancel", s.h(s.cancelChat))

	// runner + queue
	mux.HandleFunc("POST /agent-runs/claim", s.h(s.claimRun))
	mux.HandleFunc("POST /agent-runs/{runId}/heartbeat", s.h(s.heartbeatRun))
	mux.HandleFunc("POST /agent-runs/{runId}/events", s.h(s.runEvents))
	mux.HandleFunc("POST /agent-runs/{runId}/result", s.h(s.runResult))
	mux.HandleFunc("GET /agent-runs/queue", s.h(s.runQueue))
	mux.HandleFunc("GET /agent-runs/initiators/options", s.h(s.runInitiators))
	mux.HandleFunc("GET /agent-runs/projects/options", s.h(s.runProjectOptions))
	mux.HandleFunc("GET /agent-runs/{runId}", s.h(s.getRun))
	mux.HandleFunc("POST /agent-runs/{runId}/cancel", s.h(s.cancelRun))
	mux.HandleFunc("GET /agent-runs/{runId}/trace", s.h(s.runTrace))
	mux.HandleFunc("GET /agent-runs/{runId}/internal-trace", s.h(s.runTrace))

	// chat runner
	mux.HandleFunc("POST /agent-chats/claim", s.h(s.claimChat))
	mux.HandleFunc("POST /agent-chats/{messageId}/events", s.h(s.chatReportEvents))
	mux.HandleFunc("POST /agent-chats/{messageId}/heartbeat", s.h(s.chatHeartbeat))
	mux.HandleFunc("POST /agent-chats/{messageId}/result", s.h(s.chatResult))

	// schedules
	mux.HandleFunc("GET /projects/{projectRef}/agent-schedules", s.h(s.listSchedules))
	mux.HandleFunc("POST /projects/{projectRef}/agent-schedules", s.h(s.createSchedule))
	mux.HandleFunc("PATCH /projects/{projectRef}/agent-schedules/{scheduleId}", s.h(s.updateSchedule))
	mux.HandleFunc("DELETE /projects/{projectRef}/agent-schedules/{scheduleId}", s.h(s.deleteSchedule))
	mux.HandleFunc("POST /projects/{projectRef}/agent-schedules/{scheduleId}/run", s.h(s.runScheduleNow))
	mux.HandleFunc("POST /projects/{projectRef}/agent-schedules/{scheduleId}/runs/cancel", s.h(s.cancelScheduleRuns))
	mux.HandleFunc("POST /projects/{projectRef}/agent-schedules/{scheduleId}/runs/{runId}/cancel", s.h(s.cancelScheduleRun))
	mux.HandleFunc("GET /projects/{projectRef}/agent-schedules/{scheduleId}/runs", s.h(s.scheduleRuns))

	// model prices
	mux.HandleFunc("GET /workspaces/{workspaceId}/model-prices/used", s.h(s.modelPricesUsed))
	mux.HandleFunc("GET /workspaces/{workspaceId}/model-prices/catalog", s.h(s.modelPriceCatalog))
	mux.HandleFunc("PUT /workspaces/{workspaceId}/model-prices", s.h(s.setModelPrice))
	mux.HandleFunc("DELETE /workspaces/{workspaceId}/model-prices/{priceId}", s.h(s.deleteModelPrice))

	// project-scoped queues
	mux.HandleFunc("GET /projects/{projectRef}/agent-runs/queue", s.h(s.projectRunQueue))
	mux.HandleFunc("GET /projects/{projectRef}/agent-runs/initiators/options", s.h(s.runInitiators))
	mux.HandleFunc("GET /projects/{projectRef}/agent-runs/in-flight", s.h(s.projectInFlight))
	mux.HandleFunc("GET /teams/{teamId}/agent-runs/queue", s.h(s.teamRunQueue))
	mux.HandleFunc("GET /teams/{teamId}/agent-runs/initiators/options", s.h(s.runInitiators))
	mux.HandleFunc("GET /teams/{teamId}/agent-runs/projects/options", s.h(s.runProjectOptions))
	mux.HandleFunc("GET /teams/{teamId}/agent-runs/in-flight", s.h(s.teamInFlight))
	mux.HandleFunc("GET /workspaces/{workspaceId}/agent-runs/queue", s.h(s.workspaceRunQueue))
	mux.HandleFunc("GET /workspaces/{workspaceId}/agent-runs/initiators/options", s.h(s.runInitiators))
	mux.HandleFunc("GET /workspaces/{workspaceId}/agent-runs/projects/options", s.h(s.runProjectOptions))
	mux.HandleFunc("GET /workspaces/{workspaceId}/agent-runs/in-flight", s.h(s.workspaceInFlight))
	mux.HandleFunc("GET /workspaces/{workspaceId}/agent-analytics", s.h(s.workspaceAgentAnalytics))
}

// ---------------- agent CRUD ----------------

func (s *Server) teamAgent(r *http.Request) (*store.Agent, *store.Team, *store.Workspace, error) {
	teamID, err := pathInt(r, "teamId")
	if err != nil {
		return nil, nil, nil, err
	}
	team, ws, err := s.team(r, teamID)
	if err != nil {
		return nil, nil, nil, err
	}
	id, err := pathInt(r, "agentId")
	if err != nil {
		return nil, nil, nil, err
	}
	a, err := s.Store.AgentByID(r.Context(), id)
	if err != nil || a.TeamID != team.ID {
		return nil, nil, nil, notFound("Agent not found")
	}
	return a, team, ws, nil
}

func (s *Server) listTeamAgents(w http.ResponseWriter, r *http.Request) error {
	teamID, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	team, _, err := s.team(r, teamID)
	if err != nil {
		return err
	}
	agents, err := s.Store.Agents(r.Context(), team.ID)
	if err != nil {
		return err
	}
	out := make([]map[string]any, 0, len(agents))
	for _, a := range agents {
		projects, _ := s.Store.AgentProjects(r.Context(), a.ID)
		out = append(out, map[string]any{"agent": a, "projectIds": projects})
	}
	return s.ok(w, out)
}

func (s *Server) getTeamAgent(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	projects, _ := s.Store.AgentProjects(r.Context(), a.ID)
	return s.ok(w, map[string]any{"agent": a, "projectIds": projects})
}

type agentInput struct {
	Username         string   `json:"username"`
	Name             string   `json:"name"`
	Kind             string   `json:"kind"`
	Model            *string  `json:"model"`
	Instructions     string   `json:"instructions"`
	Tools            []string `json:"tools"`
	Temperature      *float64 `json:"temperature"`
	MaxSteps         *int     `json:"maxSteps"`
	RunTimeoutSec    *int     `json:"runTimeoutSec"`
	TriggerOnMention *bool    `json:"triggerOnMention"`
	TriggerOnAssign  *bool    `json:"triggerOnAssign"`
	ChatEnabled      *bool    `json:"chatEnabled"`
	DelegationDelay  *int     `json:"delegationDelaySec"`
	RunnerScope      string   `json:"runnerScope"`
	ProjectIDs       []int    `json:"projectIds"`
}

func (s *Server) createTeamAgent(w http.ResponseWriter, r *http.Request) error {
	teamID, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	team, _, err := s.team(r, teamID)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageTeam(r, u, team) {
		return forbidden("Only team admins can create agents")
	}
	var in agentInput
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	username := security.Slug(firstNonEmpty(in.Username, in.Name, "agent"))
	if username == "" {
		username = "agent"
	}
	base := username
	for i := 0; i < 50; i++ {
		if _, err := s.Store.UserByUsername(r.Context(), username); err != nil {
			break
		}
		username = base + strconv.Itoa(i+2)
	}
	email := username + "@agents.local"
	rawToken := "agent_" + security.Token(32)
	hash := security.HashToken(rawToken)
	randPass, _ := security.HashPassword(security.Token(18))
	a := &store.Agent{
		TeamID: team.ID, Username: username, Name: in.Name, Kind: firstNonEmpty(in.Kind, "internal"),
		Model: in.Model, Instructions: in.Instructions, Tools: in.Tools, Temperature: in.Temperature,
		MaxSteps: in.MaxSteps, RunTimeoutSec: in.RunTimeoutSec, ChatEnabled: true, RunnerScope: firstNonEmpty(in.RunnerScope, "workspace"),
		RunnerToken: &hash, DelegationDelay: 30,
	}
	if in.TriggerOnMention != nil {
		a.TriggerOnMention = *in.TriggerOnMention
	} else {
		a.TriggerOnMention = true
	}
	if in.TriggerOnAssign != nil {
		a.TriggerOnAssign = *in.TriggerOnAssign
	} else {
		a.TriggerOnAssign = true
	}
	if in.ChatEnabled != nil {
		a.ChatEnabled = *in.ChatEnabled
	}
	if in.DelegationDelay != nil {
		a.DelegationDelay = *in.DelegationDelay
	}
	userID := security.NewID()
	if err := s.Store.CreateAgent(r.Context(), a, u.ID, userID, email, randPass); err != nil {
		return err
	}
	if len(in.ProjectIDs) > 0 {
		_ = s.Store.SetAgentProjects(r.Context(), a.ID, in.ProjectIDs)
	}
	full, _ := s.Store.AgentByID(r.Context(), a.ID)
	return s.created(w, map[string]any{"agent": full, "runnerToken": rawToken})
}

func (s *Server) updateTeamAgent(w http.ResponseWriter, r *http.Request) error {
	a, team, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageTeam(r, u, team) {
		return forbidden("Only team admins can update agents")
	}
	var in agentInput
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Username != "" {
		a.Username = security.Slug(in.Username)
	}
	if in.Kind != "" {
		a.Kind = in.Kind
	}
	if in.Model != nil {
		a.Model = in.Model
	}
	a.Instructions = in.Instructions
	if in.Tools != nil {
		a.Tools = in.Tools
	}
	if in.Temperature != nil {
		a.Temperature = in.Temperature
	}
	if in.MaxSteps != nil {
		a.MaxSteps = in.MaxSteps
	}
	if in.RunTimeoutSec != nil {
		a.RunTimeoutSec = in.RunTimeoutSec
	}
	if in.TriggerOnMention != nil {
		a.TriggerOnMention = *in.TriggerOnMention
	}
	if in.TriggerOnAssign != nil {
		a.TriggerOnAssign = *in.TriggerOnAssign
	}
	if in.ChatEnabled != nil {
		a.ChatEnabled = *in.ChatEnabled
	}
	if in.DelegationDelay != nil {
		a.DelegationDelay = *in.DelegationDelay
	}
	if in.RunnerScope != "" {
		a.RunnerScope = in.RunnerScope
	}
	if err := s.Store.UpdateAgent(r.Context(), a); err != nil {
		return err
	}
	if in.ProjectIDs != nil {
		_ = s.Store.SetAgentProjects(r.Context(), a.ID, in.ProjectIDs)
	}
	full, _ := s.Store.AgentByID(r.Context(), a.ID)
	return s.ok(w, full)
}

func (s *Server) deleteTeamAgent(w http.ResponseWriter, r *http.Request) error {
	a, team, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageTeam(r, u, team) {
		return forbidden("Only team admins can delete agents")
	}
	if err := s.Store.DeleteAgent(r.Context(), a.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) setAgentProjects(w http.ResponseWriter, r *http.Request) error {
	a, team, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageTeam(r, u, team) {
		return forbidden("Only team admins can change agent projects")
	}
	var in struct {
		ProjectIDs []int `json:"projectIds"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	valid := []int{}
	for _, pid := range in.ProjectIDs {
		p, err := s.Store.ProjectByID(r.Context(), pid)
		if err == nil && p.TeamID == team.ID {
			valid = append(valid, pid)
		}
	}
	if err := s.Store.SetAgentProjects(r.Context(), a.ID, valid); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"projectIds": valid})
}

func (s *Server) regenerateAgentKey(w http.ResponseWriter, r *http.Request) error {
	a, team, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageTeam(r, u, team) {
		return forbidden("Only team admins can rotate keys")
	}
	raw := "agent_" + security.Token(32)
	if err := s.Store.SetAgentRunnerToken(r.Context(), a.ID, security.HashToken(raw)); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"runnerToken": raw})
}

func (s *Server) teamAgentRuns(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	runs, err := s.Store.Runs(r.Context(), 0, a.ID, r.URL.Query().Get("status"), queryInt(r, "limit", 100))
	if err != nil {
		return err
	}
	return s.ok(w, runs)
}

func (s *Server) teamAgentTraces(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	runs, _ := s.Store.Runs(r.Context(), 0, a.ID, "", 50)
	return s.ok(w, runs)
}

func (s *Server) teamAgentTrace(w http.ResponseWriter, r *http.Request) error {
	if _, _, _, err := s.teamAgent(r); err != nil {
		return err
	}
	return s.runTrace(w, r)
}

func (s *Server) teamAgentAnalytics(w http.ResponseWriter, r *http.Request) error {
	teamID, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	team, ws, err := s.team(r, teamID)
	if err != nil {
		return err
	}
	stats, _ := s.Store.AgentRunStats(r.Context(), team.ID)
	agents, _ := s.Store.Agents(r.Context(), team.ID)
	runs, _ := s.Store.AgentRunsForTeam(r.Context(), team.ID, 50)
	return s.ok(w, map[string]any{"stats": stats, "agents": agents, "runs": runs, "workspaceId": ws.ID})
}

func (s *Server) workspaceAgentAnalytics(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	teams, _ := s.Store.Teams(r.Context(), ws.ID, "", true)
	stats := map[string]int{}
	agents := []store.Agent{}
	runs := []store.AgentRun{}
	for _, t := range teams {
		st, _ := s.Store.AgentRunStats(r.Context(), t.ID)
		for k, v := range st {
			if n, ok := v.(int); ok {
				stats[k] += n
			}
		}
		as, _ := s.Store.Agents(r.Context(), t.ID)
		agents = append(agents, as...)
		rs, _ := s.Store.AgentRunsForTeam(r.Context(), t.ID, 20)
		runs = append(runs, rs...)
	}
	return s.ok(w, map[string]any{"stats": stats, "agents": agents, "runs": runs})
}

// ---------------- invocation ----------------

func (s *Server) getInvocationSecret(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	url, secret, err := s.Store.AgentInvocationSecret(r.Context(), a.ID)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"invocationUrl": url, "secret": decryptOrEmpty(s.Cipher, secret)})
}

func (s *Server) rotateInvocationSecret(w http.ResponseWriter, r *http.Request) error {
	a, team, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageTeam(r, u, team) {
		return forbidden("Only team admins can rotate secrets")
	}
	raw := "inv_" + security.Token(24)
	enc, err := s.Cipher.Encrypt(raw)
	if err != nil {
		return err
	}
	url, _, _ := s.Store.AgentInvocationSecret(r.Context(), a.ID)
	if err := s.Store.SetAgentInvocation(r.Context(), a.ID, url, enc); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"secret": raw})
}

func (s *Server) testInvocation(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	url, _, _ := s.Store.AgentInvocationSecret(r.Context(), a.ID)
	if url == "" {
		return badRequest("Set an invocation URL first")
	}
	body, _ := json.Marshal(map[string]any{"type": "test", "agentId": a.ID})
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return badRequest("Invocation failed: %v", err)
	}
	defer resp.Body.Close()
	return s.ok(w, map[string]any{"status": resp.StatusCode, "ok": resp.StatusCode < 300})
}

// ---------------- skills ----------------

func (s *Server) listSkills(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	team, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	skills, err := s.Store.Skills(r.Context(), team.ID)
	if err != nil {
		return err
	}
	return s.ok(w, skills)
}

func (s *Server) createSkill(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	team, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Source      string `json:"source"`
		SourceURL   string `json:"sourceUrl"`
		Files       any    `json:"files"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("Name the skill")
	}
	skillID, err := s.Store.CreateSkill(r.Context(), team.ID, in.Name, in.Description, firstNonEmpty(in.Source, "inline"), in.SourceURL, in.Files)
	if err != nil {
		return err
	}
	skill, _ := s.Store.SkillByID(r.Context(), skillID)
	return s.created(w, skill)
}

func (s *Server) getSkill(w http.ResponseWriter, r *http.Request) error {
	if _, _, err := s.team(r, mustInt(r.PathValue("teamId"))); err != nil {
		return err
	}
	id, err := pathInt(r, "skillId")
	if err != nil {
		return err
	}
	skill, err := s.Store.SkillByID(r.Context(), id)
	if err != nil {
		return notFound("Skill not found")
	}
	return s.ok(w, skill)
}

func (s *Server) skillMarkdown(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "skillId")
	if err != nil {
		return err
	}
	skill, err := s.Store.SkillByID(r.Context(), id)
	if err != nil {
		return notFound("Skill not found")
	}
	md := "# " + fmt.Sprint(skill["name"]) + "\n\n" + fmt.Sprint(skill["description"]) + "\n"
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	_, _ = w.Write([]byte(md))
	return nil
}

func (s *Server) updateSkill(w http.ResponseWriter, r *http.Request) error {
	if _, _, err := s.team(r, mustInt(r.PathValue("teamId"))); err != nil {
		return err
	}
	id, err := pathInt(r, "skillId")
	if err != nil {
		return err
	}
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Source      string `json:"source"`
		SourceURL   string `json:"sourceUrl"`
		Files       any    `json:"files"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.UpdateSkill(r.Context(), id, in.Name, in.Description, in.Source, in.SourceURL, in.Files); err != nil {
		return err
	}
	skill, _ := s.Store.SkillByID(r.Context(), id)
	return s.ok(w, skill)
}

func (s *Server) deleteSkill(w http.ResponseWriter, r *http.Request) error {
	if _, _, err := s.team(r, mustInt(r.PathValue("teamId"))); err != nil {
		return err
	}
	id, err := pathInt(r, "skillId")
	if err != nil {
		return err
	}
	if err := s.Store.DeleteSkill(r.Context(), id); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) agentSkills(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	skills, _ := s.Store.Skills(r.Context(), a.TeamID)
	enabled := []any{}
	for _, sk := range skills {
		enabled = append(enabled, sk)
	}
	return s.ok(w, map[string]any{"enabled": enabled, "skills": skills})
}

func (s *Server) setAgentSkills(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	var in struct {
		SkillIDs []int `json:"skillIds"`
	}
	_ = decodeJSON(r, &in)
	return s.ok(w, map[string]any{"skillIds": in.SkillIDs, "agentId": a.ID})
}

// ---------------- tools ----------------

func (s *Server) listTools(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	team, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	tools, err := s.Store.Tools(r.Context(), team.ID)
	if err != nil {
		return err
	}
	return s.ok(w, tools)
}

func (s *Server) listBuiltinTools(w http.ResponseWriter, r *http.Request) error {
	names := []string{"create_issue", "update_issue", "add_comment", "search_issues", "read_document", "write_document", "list_projects"}
	return s.ok(w, names)
}

func (s *Server) createTool(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	team, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	var in struct {
		Key    string `json:"key"`
		Tool   string `json:"toolKey"`
		Config any    `json:"config"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	key := firstNonEmpty(in.Key, in.Tool)
	if key == "" {
		return badRequest("Choose a tool")
	}
	toolID, err := s.Store.CreateTool(r.Context(), team.ID, key, in.Config)
	if err != nil {
		return err
	}
	return s.created(w, map[string]any{"id": toolID, "toolKey": key})
}

func (s *Server) deleteTool(w http.ResponseWriter, r *http.Request) error {
	if _, _, err := s.team(r, mustInt(r.PathValue("teamId"))); err != nil {
		return err
	}
	id, err := pathInt(r, "agentToolId")
	if err != nil {
		return err
	}
	if err := s.Store.DeleteTool(r.Context(), id); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) agentToolConfigs(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	tools, _ := s.Store.Tools(r.Context(), a.TeamID)
	return s.ok(w, tools)
}

func (s *Server) setAgentToolConfigs(w http.ResponseWriter, r *http.Request) error {
	if _, _, _, err := s.teamAgent(r); err != nil {
		return err
	}
	var in struct {
		ToolIDs []int `json:"toolIds"`
	}
	_ = decodeJSON(r, &in)
	return s.ok(w, map[string]any{"toolIds": in.ToolIDs})
}

// ---------------- integrations ----------------

func (s *Server) integrationCatalog(w http.ResponseWriter, r *http.Request) error {
	catalog := []map[string]any{
		{"provider": "openai", "name": "OpenAI", "kind": "llm"},
		{"provider": "anthropic", "name": "Anthropic", "kind": "llm"},
		{"provider": "google", "name": "Google Gemini", "kind": "llm"},
		{"provider": "openrouter", "name": "OpenRouter", "kind": "llm"},
		{"provider": "github", "name": "GitHub", "kind": "code"},
	}
	return s.ok(w, catalog)
}

func (s *Server) providerModels(w http.ResponseWriter, r *http.Request) error {
	models := map[string][]string{
		"openai":     {"gpt-5.2", "gpt-5-mini", "gpt-4.1", "o4-mini"},
		"anthropic":  {"claude-sonnet-4-5", "claude-opus-4-1", "claude-haiku-4-5"},
		"google":     {"gemini-3-pro", "gemini-2.5-flash", "gemini-2.5-pro"},
		"openrouter": {"openai/gpt-5.2", "anthropic/claude-sonnet-4.5", "google/gemini-3-pro"},
		"github":     {},
	}
	return s.ok(w, models[r.PathValue("provider")])
}

func (s *Server) integrationOptions(w http.ResponseWriter, r *http.Request) error {
	return s.integrationCatalog(w, r)
}

func (s *Server) listIntegrations(w http.ResponseWriter, r *http.Request) error {
	team, ws, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	_ = team
	items, err := s.Store.IntegrationCredentials(r.Context(), ws.ID)
	if err != nil {
		return err
	}
	return s.ok(w, items)
}

func (s *Server) createIntegration(w http.ResponseWriter, r *http.Request) error {
	team, ws, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageTeam(r, u, team) {
		return forbidden("Only team admins can add integrations")
	}
	var in struct {
		Provider string `json:"provider"`
		Name     string `json:"name"`
		Secret   string `json:"secret"`
		APIKey   string `json:"apiKey"`
		Config   any    `json:"config"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Provider == "" {
		return badRequest("Choose a provider")
	}
	secret := firstNonEmpty(in.Secret, in.APIKey)
	enc, err := s.Cipher.Encrypt(secret)
	if err != nil {
		return err
	}
	id, err := s.Store.CreateIntegrationCredential(r.Context(), ws.ID, in.Provider, in.Name, enc, in.Config)
	if err != nil {
		return err
	}
	return s.created(w, map[string]any{"id": id, "provider": in.Provider})
}

func (s *Server) updateIntegration(w http.ResponseWriter, r *http.Request) error {
	team, ws, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageTeam(r, u, team) {
		return forbidden("Only team admins can change integrations")
	}
	id, err := pathInt(r, "credentialId")
	if err != nil {
		return err
	}
	owner, _ := s.Store.IntegrationCredentialWorkspace(r.Context(), id)
	if owner != ws.ID {
		return notFound("Credential not found")
	}
	var in struct {
		Name   string `json:"name"`
		Secret string `json:"secret"`
		APIKey string `json:"apiKey"`
		Config any    `json:"config"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	secret := ""
	if in.Secret != "" || in.APIKey != "" {
		secret, _ = s.Cipher.Encrypt(firstNonEmpty(in.Secret, in.APIKey))
	}
	if err := s.Store.UpdateIntegrationCredential(r.Context(), id, in.Name, secret, in.Config); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) deleteIntegration(w http.ResponseWriter, r *http.Request) error {
	team, ws, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageTeam(r, u, team) {
		return forbidden("Only team admins can remove integrations")
	}
	id, err := pathInt(r, "credentialId")
	if err != nil {
		return err
	}
	if err := s.Store.DeleteIntegrationCredential(r.Context(), id, ws.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) checkIntegration(w http.ResponseWriter, r *http.Request) error {
	if _, _, err := s.team(r, mustInt(r.PathValue("teamId"))); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

// ---------------- project agents ----------------

func (s *Server) agentForTeam(r *http.Request, agentID int, team *store.Team) (*store.Agent, error) {
	a, err := s.Store.AgentByID(r.Context(), agentID)
	if err != nil || a.TeamID != team.ID {
		return nil, notFound("Agent not found")
	}
	return a, nil
}

func (s *Server) projectAgentOptions(w http.ResponseWriter, r *http.Request) error {
	p, team, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	agents, _ := s.Store.Agents(r.Context(), team.ID)
	out := []map[string]any{}
	for _, a := range agents {
		projects, _ := s.Store.AgentProjects(r.Context(), a.ID)
		ok := len(projects) == 0
		for _, pid := range projects {
			if pid == p.ID {
				ok = true
			}
		}
		if ok {
			out = append(out, map[string]any{"agent": a})
		}
	}
	return s.ok(w, out)
}

func (s *Server) runProjectAgent(w http.ResponseWriter, r *http.Request) error {
	p, team, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	agentID, err := pathInt(r, "agentId")
	if err != nil {
		return err
	}
	a, err := s.agentForTeam(r, agentID, team)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in struct {
		Prompt  string `json:"prompt"`
		IssueID *int   `json:"issueId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	var issueID *int
	if in.IssueID != nil {
		if x, err := s.Store.IssueByID(r.Context(), *in.IssueID); err == nil && x.ProjectID == p.ID {
			issueID = &x.ID
		}
	}
	prompt := strings.TrimSpace(in.Prompt)
	if prompt == "" {
		prompt = fmt.Sprintf("Work on project %s", p.Name)
		if issueID != nil {
			if x, err := s.Store.IssueByID(r.Context(), *issueID); err == nil {
				prompt = "Work on " + x.Key + ": " + x.Title
			}
		}
	}
	run := &store.AgentRun{AgentID: a.ID, ProjectID: p.ID, IssueID: issueID, Trigger: "manual", Prompt: prompt, RequestedBy: &u.ID}
	if err := s.Store.EnqueueRun(r.Context(), run); err != nil {
		return err
	}
	return s.created(w, map[string]any{"run": run, "status": "queued"})
}

func (s *Server) runGlobalAgent(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.globalAgent(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	p, err := s.firstTeamProject(r, a.TeamID)
	if err != nil {
		return badRequest("This agent's team has no projects yet")
	}
	var in struct {
		Prompt string `json:"prompt"`
	}
	_ = decodeJSON(r, &in)
	prompt := strings.TrimSpace(in.Prompt)
	if prompt == "" {
		prompt = "Help me plan my work"
	}
	run := &store.AgentRun{AgentID: a.ID, ProjectID: p.ID, Trigger: "manual", Prompt: prompt, RequestedBy: &u.ID}
	if err := s.Store.EnqueueRun(r.Context(), run); err != nil {
		return err
	}
	return s.created(w, map[string]any{"run": run, "status": "queued"})
}

func (s *Server) firstTeamProject(r *http.Request, teamID int) (*store.Project, error) {
	projects, err := s.Store.TeamProjects(r.Context(), teamID)
	if err != nil || len(projects) == 0 {
		return nil, notFound("No project")
	}
	return &projects[0], nil
}

func (s *Server) globalAgent(r *http.Request) (*store.Agent, *store.Team, *store.Workspace, error) {
	id, err := pathInt(r, "agentId")
	if err != nil {
		return nil, nil, nil, err
	}
	a, err := s.Store.AgentByID(r.Context(), id)
	if err != nil {
		return nil, nil, nil, notFound("Agent not found")
	}
	team, ws, err := s.team(r, a.TeamID)
	if err != nil {
		return nil, nil, nil, notFound("Agent not found")
	}
	return a, team, ws, nil
}

// ---------------- threads + chat ----------------

func (s *Server) agentThreads(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	return s.listThreads(w, r, a)
}

func (s *Server) listThreads(w http.ResponseWriter, r *http.Request, a *store.Agent) error {
	u, _ := s.requireUser(r)
	threads, _ := s.Store.ChatThreads(r.Context(), a.ID, u.ID)
	favs, _ := s.Store.ChatFavoriteIDs(r.Context(), u.ID)
	set := map[string]bool{}
	for _, f := range favs {
		set[f] = true
	}
	out := []map[string]any{}
	for _, t := range threads {
		out = append(out, map[string]any{"thread": t, "favorite": set[t.ID]})
	}
	return s.ok(w, out)
}

func (s *Server) projectThreads(w http.ResponseWriter, r *http.Request) error {
	p, team, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	agents, _ := s.Store.Agents(r.Context(), team.ID)
	favs, _ := s.Store.ChatFavoriteIDs(r.Context(), u.ID)
	set := map[string]bool{}
	for _, f := range favs {
		set[f] = true
	}
	out := []map[string]any{}
	for _, a := range agents {
		projects, _ := s.Store.AgentProjects(r.Context(), a.ID)
		ok := len(projects) == 0
		for _, pid := range projects {
			if pid == p.ID {
				ok = true
			}
		}
		if !ok {
			continue
		}
		threads, _ := s.Store.ChatThreads(r.Context(), a.ID, u.ID)
		for _, t := range threads {
			out = append(out, map[string]any{"thread": t, "agent": a, "favorite": set[t.ID]})
		}
	}
	return s.ok(w, out)
}

func (s *Server) globalThreads(w http.ResponseWriter, r *http.Request) error {
	u, _ := s.requireUser(r)
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	teams, _ := s.Store.Teams(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	out := []map[string]any{}
	for _, t := range teams {
		agents, _ := s.Store.Agents(r.Context(), t.ID)
		for _, a := range agents {
			threads, _ := s.Store.ChatThreads(r.Context(), a.ID, u.ID)
			for _, th := range threads {
				out = append(out, map[string]any{"thread": th, "agent": a})
			}
		}
	}
	return s.ok(w, out)
}

func (s *Server) chatThreadFor(r *http.Request, a *store.Agent) (*store.ChatThread, error) {
	u, _ := s.requireUser(r)
	id := r.PathValue("threadId")
	th, err := s.Store.ChatThreadByID(r.Context(), id)
	if err != nil || th.AgentID != a.ID || th.UserID != u.ID {
		return nil, notFound("Thread not found")
	}
	return th, nil
}

func (s *Server) threadMessages(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	return s.messagesFor(w, r, a)
}

func (s *Server) messagesFor(w http.ResponseWriter, r *http.Request, a *store.Agent) error {
	th, err := s.chatThreadFor(r, a)
	if err != nil {
		return err
	}
	msgs, err := s.Store.ChatMessages(r.Context(), th.ID)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"thread": th, "messages": msgs})
}

func (s *Server) updateThread(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	th, err := s.chatThreadFor(r, a)
	if err != nil {
		return err
	}
	var in struct {
		Title string `json:"title"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.RenameChatThread(r.Context(), th.ID, in.Title); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) deleteThread(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	th, err := s.chatThreadFor(r, a)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteChatThread(r.Context(), th.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) favoriteThread(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	return s.toggleThreadFav(w, r, a, true)
}

func (s *Server) unfavoriteThread(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	return s.toggleThreadFav(w, r, a, false)
}

func (s *Server) toggleThreadFav(w http.ResponseWriter, r *http.Request, a *store.Agent, on bool) error {
	th, err := s.chatThreadFor(r, a)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	favs, _ := s.Store.ChatFavoriteIDs(r.Context(), u.ID)
	exists := false
	for _, f := range favs {
		if f == th.ID {
			exists = true
		}
	}
	if on != exists {
		if _, err := s.Store.ToggleChatFavorite(r.Context(), th.ID, u.ID); err != nil {
			return err
		}
	}
	return s.ok(w, map[string]any{"favorite": on})
}

func (s *Server) sendChat(w http.ResponseWriter, r *http.Request) error {
	a, team, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	return s.chatSend(w, r, a, team, p)
}

func (s *Server) sendGlobalChat(w http.ResponseWriter, r *http.Request) error {
	a, team, _, err := s.globalAgent(r)
	if err != nil {
		return err
	}
	p, err := s.firstTeamProject(r, team.ID)
	if err != nil {
		return badRequest("This agent's team has no projects yet")
	}
	return s.chatSend(w, r, a, team, p)
}

func (s *Server) chatSend(w http.ResponseWriter, r *http.Request, a *store.Agent, team *store.Team, p *store.Project) error {
	u, _ := s.requireUser(r)
	var in struct {
		Message  string `json:"message"`
		Content  string `json:"content"`
		ThreadID string `json:"threadId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	body := strings.TrimSpace(firstNonEmpty(in.Message, in.Content))
	if body == "" {
		return badRequest("Write a message first")
	}
	var th *store.ChatThread
	if in.ThreadID != "" {
		th, _ = s.Store.ChatThreadByID(r.Context(), in.ThreadID)
		if th != nil && (th.AgentID != a.ID || th.UserID != u.ID) {
			return notFound("Thread not found")
		}
	}
	if th == nil {
		title := body
		if len(title) > 60 {
			title = title[:60]
		}
		th = &store.ChatThread{ID: security.NewID(), AgentID: a.ID, UserID: u.ID, Title: &title}
		if err := s.Store.CreateChatThread(r.Context(), th); err != nil {
			return err
		}
	}
	userMsg := &store.ChatMessage{ThreadID: th.ID, AgentID: a.ID, Role: "user", Content: body, Status: "sent"}
	if err := s.Store.AddChatMessage(r.Context(), userMsg); err != nil {
		return err
	}
	reply := &store.ChatMessage{ThreadID: th.ID, AgentID: a.ID, Role: "assistant", Content: "", Status: "queued"}
	if err := s.Store.AddChatMessage(r.Context(), reply); err != nil {
		return err
	}
	run := &store.AgentRun{AgentID: a.ID, ProjectID: p.ID, Trigger: "chat", Prompt: body, ThreadID: th.ID, RequestedBy: &u.ID}
	if err := s.Store.EnqueueRun(r.Context(), run); err != nil {
		return err
	}
	return s.created(w, map[string]any{"thread": th, "threadId": th.ID, "message": reply, "userMessage": userMsg, "runId": run.ID})
}

func (s *Server) chatEvents(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, []any{})
}

func (s *Server) chatStream(w http.ResponseWriter, r *http.Request) error {
	if _, _, _, err := s.globalAgent(r); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"events": []any{}, "status": "done"})
}

func (s *Server) cancelChat(w http.ResponseWriter, r *http.Request) error {
	if _, _, _, err := s.globalAgent(r); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) favoriteGlobalThread(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.globalAgent(r)
	if err != nil {
		return err
	}
	return s.toggleThreadFav(w, r, a, true)
}

func (s *Server) unfavoriteGlobalThread(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.globalAgent(r)
	if err != nil {
		return err
	}
	return s.toggleThreadFav(w, r, a, false)
}

func (s *Server) globalThreadMessages(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.globalAgent(r)
	if err != nil {
		return err
	}
	return s.messagesFor(w, r, a)
}

func (s *Server) updateGlobalThread(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.globalAgent(r)
	if err != nil {
		return err
	}
	th, err := s.chatThreadFor(r, a)
	if err != nil {
		return err
	}
	var in struct {
		Title string `json:"title"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": s.Store.RenameChatThread(r.Context(), th.ID, in.Title) == nil})
}

func (s *Server) deleteGlobalThread(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.globalAgent(r)
	if err != nil {
		return err
	}
	th, err := s.chatThreadFor(r, a)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": s.Store.DeleteChatThread(r.Context(), th.ID) == nil})
}

func (s *Server) listGlobalAgents(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	teams, _ := s.Store.Teams(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	out := []store.Agent{}
	for _, t := range teams {
		agents, _ := s.Store.Agents(r.Context(), t.ID)
		for _, a := range agents {
			if a.ChatEnabled {
				out = append(out, a)
			}
		}
	}
	return s.ok(w, out)
}

func (s *Server) agentAccess(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"chat": true, "run": true, "create": false})
}

// ---------------- runner ----------------

func (s *Server) runnerAgent(r *http.Request) (*store.Agent, error) {
	token := r.Header.Get("X-Agent-Token")
	if token == "" {
		token = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	if token == "" {
		token = r.URL.Query().Get("token")
	}
	if token == "" {
		return nil, forbidden("Runner token required")
	}
	a, err := s.Store.AgentByRunnerToken(r.Context(), security.HashToken(token))
	if err != nil {
		return nil, forbidden("Invalid runner token")
	}
	s.Store.TouchAgent(r.Context(), a.ID)
	return a, nil
}

func (s *Server) claimRun(w http.ResponseWriter, r *http.Request) error {
	a, err := s.runnerAgent(r)
	if err != nil {
		return err
	}
	var in struct {
		LeaseSec int `json:"leaseSec"`
	}
	_ = decodeJSON(r, &in)
	lease := 900 * time.Second
	if in.LeaseSec > 0 {
		lease = time.Duration(in.LeaseSec) * time.Second
	}
	scope := a.ID
	if a.RunnerScope == "team" {
		scope = 0
	}
	run, err := s.Store.ClaimRunForTeam(context.Background(), fmt.Sprintf("agent-%d", a.ID), lease, a.TeamID, scope)
	if err != nil {
		if store.IsNotFound(err) {
			return s.ok(w, map[string]any{"run": nil})
		}
		return s.ok(w, map[string]any{"run": nil})
	}
	return s.ok(w, map[string]any{"run": run, "agent": a})
}

func (s *Server) runnerRun(r *http.Request, a *store.Agent) (*store.AgentRun, error) {
	id, err := pathInt(r, "runId")
	if err != nil {
		return nil, err
	}
	run, err := s.Store.RunByID(r.Context(), id)
	if err != nil {
		return nil, notFound("Run not found")
	}
	agent, err := s.Store.AgentByID(r.Context(), run.AgentID)
	if err != nil || agent.TeamID != a.TeamID {
		return nil, notFound("Run not found")
	}
	return run, nil
}

func (s *Server) heartbeatRun(w http.ResponseWriter, r *http.Request) error {
	a, err := s.runnerAgent(r)
	if err != nil {
		return err
	}
	run, err := s.runnerRun(r, a)
	if err != nil {
		return err
	}
	_ = s.Store.HeartbeatRun(r.Context(), run.ID, 900*time.Second)
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) runEvents(w http.ResponseWriter, r *http.Request) error {
	a, err := s.runnerAgent(r)
	if err != nil {
		return err
	}
	run, err := s.runnerRun(r, a)
	if err != nil {
		return err
	}
	var in struct {
		Events     map[string]any `json:"events"`
		EventsList []any          `json:"eventsList"`
		Attempt    int            `json:"attempt"`
		NextOffset int            `json:"nextOffset"`
		Truncated  bool           `json:"truncated"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	payload := in.Events
	if payload == nil {
		payload = map[string]any{"events": in.EventsList}
	}
	if in.Attempt <= 0 {
		in.Attempt = run.Attempts
	}
	if err := s.Store.AppendRunTrace(r.Context(), run.ID, in.Attempt, payload, in.NextOffset, in.Truncated); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) runResult(w http.ResponseWriter, r *http.Request) error {
	a, err := s.runnerAgent(r)
	if err != nil {
		return err
	}
	run, err := s.runnerRun(r, a)
	if err != nil {
		return err
	}
	var in struct {
		Status       string `json:"status"`
		Output       string `json:"output"`
		InputTokens  int    `json:"inputTokens"`
		OutputTokens int    `json:"outputTokens"`
		Error        string `json:"error"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	status := firstNonEmpty(in.Status, "succeeded")
	if in.Error != "" && (status == "succeeded" || status == "") {
		status = "failed"
	}
	if err := s.Store.FinishRun(r.Context(), run.ID, status, in.Output, in.InputTokens, in.OutputTokens, in.Error); err != nil {
		return err
	}
	if run.Trigger == "chat" && in.Output != "" {
		_ = s.Store.FinishChatMessage(r.Context(), run.ThreadID, in.Output)
	}
	_ = s.Store.AppendRunTrace(r.Context(), run.ID, run.Attempts, map[string]any{
		"status": status, "output": in.Output, "inputTokens": in.InputTokens, "outputTokens": in.OutputTokens,
	}, 0, false)
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) getRun(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "runId")
	if err != nil {
		return err
	}
	run, err := s.Store.RunByID(r.Context(), id)
	if err != nil {
		return notFound("Run not found")
	}
	if _, _, _, err := s.projectByID(r, run.ProjectID); err != nil {
		return notFound("Run not found")
	}
	return s.ok(w, run)
}

func (s *Server) cancelRun(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "runId")
	if err != nil {
		return err
	}
	run, err := s.Store.RunByID(r.Context(), id)
	if err != nil {
		return notFound("Run not found")
	}
	u, _ := s.requireUser(r)
	if _, _, _, err := s.projectByID(r, run.ProjectID); err != nil {
		return notFound("Run not found")
	}
	if err := s.Store.CancelRun(r.Context(), id, u.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) runTrace(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "runId")
	if err != nil {
		return err
	}
	run, err := s.Store.RunByID(r.Context(), id)
	if err != nil {
		return notFound("Run not found")
	}
	trace, err := s.Store.RunTrace(r.Context(), id, run.Attempts)
	if err != nil {
		trace, _ = s.Store.RunTrace(r.Context(), id, 1)
	}
	if trace == nil {
		trace = map[string]any{}
	}
	return s.ok(w, map[string]any{"run": run, "trace": trace})
}

func (s *Server) runQueue(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireUser(r); err != nil {
		return err
	}
	runs, err := s.Store.AgentRunQueue(r.Context(), 0, queryInt(r, "limit", 100))
	if err != nil {
		return err
	}
	return s.ok(w, runs)
}

func (s *Server) projectRunQueue(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	runs, err := s.Store.AgentRunQueue(r.Context(), p.ID, queryInt(r, "limit", 100))
	if err != nil {
		return err
	}
	return s.ok(w, runs)
}

func (s *Server) teamRunQueue(w http.ResponseWriter, r *http.Request) error {
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	all, err := s.Store.AgentRunQueue(r.Context(), 0, 300)
	if err != nil {
		return err
	}
	out := []store.AgentRun{}
	for _, run := range all {
		a, err := s.Store.AgentByID(r.Context(), run.AgentID)
		if err == nil && a.TeamID == team.ID {
			out = append(out, run)
		}
	}
	return s.ok(w, out)
}

func (s *Server) workspaceRunQueue(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	teams, _ := s.Store.Teams(r.Context(), ws.ID, "", true)
	ids := map[int]bool{}
	for _, t := range teams {
		ids[t.ID] = true
	}
	all, _ := s.Store.AgentRunQueue(r.Context(), 0, 300)
	out := []store.AgentRun{}
	for _, run := range all {
		a, err := s.Store.AgentByID(r.Context(), run.AgentID)
		if err == nil && ids[a.TeamID] {
			out = append(out, run)
		}
	}
	return s.ok(w, out)
}

func (s *Server) runInitiators(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, []any{})
}

func (s *Server) runProjectOptions(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	projects, _ := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	type option struct {
		ID   int    `json:"id"`
		Key  string `json:"key"`
		Name string `json:"name"`
	}
	out := []option{}
	for _, p := range projects {
		out = append(out, option{p.ID, p.Key, p.Name})
	}
	return s.ok(w, out)
}

func (s *Server) projectInFlight(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	n, _ := s.Store.ProjectActiveRunCount(r.Context(), p.ID)
	return s.ok(w, map[string]any{"inFlight": n})
}

func (s *Server) teamInFlight(w http.ResponseWriter, r *http.Request) error {
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	all, _ := s.Store.AgentRunQueue(r.Context(), 0, 500)
	n := 0
	for _, run := range all {
		a, err := s.Store.AgentByID(r.Context(), run.AgentID)
		if err == nil && a.TeamID == team.ID && run.Status == "running" {
			n++
		}
	}
	return s.ok(w, map[string]any{"inFlight": n})
}

func (s *Server) workspaceInFlight(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.pathWorkspace(r); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"inFlight": 0})
}

// ---------------- chat runner ----------------

func (s *Server) claimChat(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.runnerAgent(r); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"message": nil})
}

func (s *Server) chatReportEvents(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.runnerAgent(r); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) chatHeartbeat(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.runnerAgent(r); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) chatResult(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.runnerAgent(r); err != nil {
		return err
	}
	id, err := pathInt(r, "messageId")
	if err != nil {
		return err
	}
	var in struct {
		Content string `json:"content"`
		Status  string `json:"status"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.SetChatMessageStatus(r.Context(), id, firstNonEmpty(in.Status, "sent"), in.Content); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

// ---------------- schedules ----------------

func (s *Server) scheduleProject(r *http.Request) (*store.Project, *store.Team, error) {
	p, team, _, err := s.project(r, r.PathValue("projectRef"))
	return p, team, err
}

func (s *Server) listSchedules(w http.ResponseWriter, r *http.Request) error {
	p, _, err := s.scheduleProject(r)
	if err != nil {
		return err
	}
	schedules, err := s.Store.Schedules(r.Context(), p.ID, 0)
	if err != nil {
		return err
	}
	return s.ok(w, schedules)
}

func (s *Server) createSchedule(w http.ResponseWriter, r *http.Request) error {
	p, team, err := s.scheduleProject(r)
	if err != nil {
		return err
	}
	var in store.AgentSchedule
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if _, err := s.agentForTeam(r, in.AgentID, team); err != nil {
		return badRequest("Choose an agent")
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = "Scheduled run"
	}
	if in.Type == "" {
		in.Type = "cron"
	}
	if in.Timezone == "" {
		in.Timezone = "UTC"
	}
	if in.Status == "" {
		in.Status = "active"
	}
	in.ProjectID = p.ID
	if in.Type == "delay" && in.DelaySec > 0 {
		next := time.Now().Add(time.Duration(in.DelaySec) * time.Second)
		in.NextRunAt = &next
	}
	if err := s.Store.CreateSchedule(r.Context(), &in); err != nil {
		return err
	}
	schedules, _ := s.Store.Schedules(r.Context(), p.ID, 0)
	for _, sc := range schedules {
		if sc.ID == in.ID {
			return s.created(w, sc)
		}
	}
	return s.created(w, in)
}

func (s *Server) resolveSchedule(r *http.Request) (*store.AgentSchedule, *store.Project, error) {
	p, _, err := s.scheduleProject(r)
	if err != nil {
		return nil, nil, err
	}
	id, err := pathInt(r, "scheduleId")
	if err != nil {
		return nil, nil, err
	}
	schedules, _ := s.Store.Schedules(r.Context(), p.ID, 0)
	for i := range schedules {
		if schedules[i].ID == id {
			return &schedules[i], p, nil
		}
	}
	return nil, nil, notFound("Schedule not found")
}

func (s *Server) updateSchedule(w http.ResponseWriter, r *http.Request) error {
	sc, _, err := s.resolveSchedule(r)
	if err != nil {
		return err
	}
	var in struct {
		Name      *string        `json:"name"`
		Prompt    *string        `json:"prompt"`
		Type      *string        `json:"type"`
		Cron      *string        `json:"cron"`
		Timezone  *string        `json:"timezone"`
		Status    *string        `json:"status"`
		ColumnID  *int           `json:"columnId"`
		DelaySec  *int           `json:"delaySec"`
		Options   map[string]any `json:"options"`
		AgentID   *int           `json:"agentId"`
		NextRunAt *time.Time     `json:"nextRunAt"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Name != nil && *in.Name != "" {
		sc.Name = *in.Name
	}
	if in.Prompt != nil {
		sc.Prompt = *in.Prompt
	}
	if in.Type != nil {
		sc.Type = *in.Type
	}
	if in.Cron != nil {
		sc.Cron = in.Cron
	}
	if in.Timezone != nil {
		sc.Timezone = *in.Timezone
	}
	if in.Status != nil {
		sc.Status = *in.Status
	}
	if in.ColumnID != nil {
		sc.ColumnID = in.ColumnID
	}
	if in.DelaySec != nil {
		sc.DelaySec = *in.DelaySec
	}
	if in.Options != nil {
		sc.Options = in.Options
	}
	if in.AgentID != nil {
		sc.AgentID = *in.AgentID
	}
	if in.NextRunAt != nil {
		sc.NextRunAt = in.NextRunAt
	}
	if err := s.Store.UpdateSchedule(r.Context(), sc); err != nil {
		return err
	}
	return s.ok(w, sc)
}

func (s *Server) deleteSchedule(w http.ResponseWriter, r *http.Request) error {
	sc, _, err := s.resolveSchedule(r)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteSchedule(r.Context(), sc.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) runScheduleNow(w http.ResponseWriter, r *http.Request) error {
	sc, p, err := s.resolveSchedule(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	run := &store.AgentRun{AgentID: sc.AgentID, ProjectID: p.ID, ScheduleID: &sc.ID, Trigger: "schedule",
		Prompt: sc.Prompt, RequestedBy: &u.ID}
	if err := s.Store.EnqueueRun(r.Context(), run); err != nil {
		return err
	}
	_ = s.Store.MarkScheduleRun(r.Context(), sc.ID, sc.NextRunAt)
	return s.created(w, run)
}

func (s *Server) cancelScheduleRuns(w http.ResponseWriter, r *http.Request) error {
	sc, _, err := s.resolveSchedule(r)
	if err != nil {
		return err
	}
	n, err := s.Store.CancelScheduleRuns(r.Context(), sc.ID)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"canceled": n})
}

func (s *Server) cancelScheduleRun(w http.ResponseWriter, r *http.Request) error {
	if _, _, err := s.resolveSchedule(r); err != nil {
		return err
	}
	id, err := pathInt(r, "runId")
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if err := s.Store.CancelRun(r.Context(), id, u.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) scheduleRuns(w http.ResponseWriter, r *http.Request) error {
	sc, _, err := s.resolveSchedule(r)
	if err != nil {
		return err
	}
	runs, err := s.Store.ScheduleRuns(r.Context(), sc.ID, queryInt(r, "limit", 100))
	if err != nil {
		return err
	}
	return s.ok(w, runs)
}

// ---------------- model prices ----------------

func (s *Server) pathWorkspace(r *http.Request) (*store.Workspace, error) {
	id, err := pathInt(r, "workspaceId")
	if err != nil {
		return nil, err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return nil, err
	}
	ws, err := s.Store.WorkspaceByID(r.Context(), id)
	if err != nil {
		return nil, notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return nil, notFound("Workspace not found")
	}
	return ws, nil
}

func (s *Server) modelPricesUsed(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.pathWorkspace(r); err != nil {
		return err
	}
	prices, _ := s.Store.ModelPrices(r.Context())
	return s.ok(w, prices)
}

func (s *Server) modelPriceCatalog(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.pathWorkspace(r); err != nil {
		return err
	}
	prices, _ := s.Store.ModelPrices(r.Context())
	return s.ok(w, prices)
}

func (s *Server) setModelPrice(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.pathWorkspace(r); err != nil {
		return err
	}
	var in struct {
		Model string  `json:"model"`
		Input float64 `json:"inputPerMtok"`
		In    float64 `json:"input"`
		Out   float64 `json:"outputPerMtok"`
		Out2  float64 `json:"output"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Model == "" {
		return badRequest("Choose a model")
	}
	input := in.Input
	if input == 0 {
		input = in.In
	}
	output := in.Out
	if output == 0 {
		output = in.Out2
	}
	if err := s.Store.SetModelPrice(r.Context(), in.Model, input, output); err != nil {
		return err
	}
	prices, _ := s.Store.ModelPrices(r.Context())
	return s.ok(w, prices)
}

func (s *Server) deleteModelPrice(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.pathWorkspace(r); err != nil {
		return err
	}
	id, err := pathInt(r, "priceId")
	if err != nil {
		return err
	}
	if err := s.Store.DeleteModelPrice(r.Context(), id); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func decryptOrEmpty(c *security.Cipher, enc string) string {
	plain, err := c.Decrypt(enc)
	if err != nil {
		return ""
	}
	return plain
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
