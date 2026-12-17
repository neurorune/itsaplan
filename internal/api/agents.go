package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/robfig/cron/v3"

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
	mux.HandleFunc("POST /teams/{teamId}/ai-agents/{agentId}/avatar", s.h(s.uploadAgentAvatar))
	mux.HandleFunc("DELETE /teams/{teamId}/ai-agents/{agentId}/avatar", s.h(s.deleteAgentAvatar))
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
	mux.HandleFunc("GET /teams/{teamId}/agent-tools/options", s.h(s.listToolOptions))
	mux.HandleFunc("POST /teams/{teamId}/agent-tools", s.h(s.createTool))
	mux.HandleFunc("GET /teams/{teamId}/agent-tools/{agentToolId}", s.h(s.getTool))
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
	mux.HandleFunc("GET /workspaces/{workspaceId}/ai-agents", s.h(s.listWorkspaceAgents))
	mux.HandleFunc("GET /workspaces/{workspaceId}/ai-agents/providers/options", s.h(s.workspaceAgentProviders))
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
	mux.HandleFunc("GET /agent-schedules/types/options", s.h(s.scheduleTypes))
	mux.HandleFunc("GET /projects/{projectRef}/agent-schedules", s.h(s.listSchedules))
	mux.HandleFunc("GET /projects/{projectRef}/agent-schedules/agents/options", s.h(s.projectScheduleAgents))
	mux.HandleFunc("POST /projects/{projectRef}/agent-schedules", s.h(s.createSchedule))
	mux.HandleFunc("PATCH /projects/{projectRef}/agent-schedules/{scheduleId}", s.h(s.updateSchedule))
	mux.HandleFunc("DELETE /projects/{projectRef}/agent-schedules/{scheduleId}", s.h(s.deleteSchedule))
	mux.HandleFunc("POST /projects/{projectRef}/agent-schedules/{scheduleId}/run", s.h(s.runScheduleNow))
	mux.HandleFunc("POST /projects/{projectRef}/agent-schedules/{scheduleId}/runs/cancel", s.h(s.cancelScheduleRuns))
	mux.HandleFunc("POST /projects/{projectRef}/agent-schedules/{scheduleId}/runs/{runId}/cancel", s.h(s.cancelScheduleRun))
	mux.HandleFunc("GET /projects/{projectRef}/agent-schedules/{scheduleId}/runs", s.h(s.scheduleRuns))
	mux.HandleFunc("GET /workspaces/{workspaceId}/agent-schedules", s.h(s.workspaceSchedules))
	mux.HandleFunc("GET /workspaces/{workspaceId}/agent-schedules/agents/options", s.h(s.workspaceScheduleAgents))
	mux.HandleFunc("GET /workspaces/{workspaceId}/agent-schedules/projects/options", s.h(s.workspaceScheduleProjects))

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

// agentDTO shapes an agent as the upstream AiAgent the web UI reads: the bot user
// and its configuration flat, its projects as full project refs, and the fields
// this port has no column for defaulted. The team agent routes never return the
// bare store row, so the UI always finds `kind`, `projects` and `image`.
func (s *Server) agentDTO(r *http.Request, a *store.Agent, projectIDs []int, canManage bool) map[string]any {
	ctx := r.Context()
	projects := []map[string]any{}
	for _, pid := range projectIDs {
		p, err := s.Store.ProjectByID(ctx, pid)
		if err != nil {
			continue
		}
		ref := p.Key
		if team, err := s.Store.TeamByID(ctx, p.TeamID); err == nil && team != nil {
			slug := team.Slug
			if slug == "" {
				slug = strconv.Itoa(team.ID)
			}
			ref = slug + "." + p.Key
		}
		projects = append(projects, map[string]any{"id": p.ID, "key": p.Key, "ref": ref, "name": p.Name})
	}
	tools := a.Tools
	if tools == nil {
		tools = []string{}
	}
	var ownerName any
	if a.OwnerUserID != nil {
		if u, err := s.Store.UserByID(ctx, *a.OwnerUserID); err == nil {
			ownerName = u.Name
		}
	}
	// The web knows two runner scopes; the port's column also says "workspace",
	// which behaves as a team scope.
	scope := a.RunnerScope
	if scope != "owner" {
		scope = "team"
	}
	return map[string]any{
		"id": a.ID, "teamId": a.TeamID, "projects": projects, "userId": a.UserID,
		"name": a.Name, "username": a.Username, "image": a.Image, "kind": a.Kind,
		"modelCredentialId": nil, "model": a.Model, "instructions": a.Instructions, "tools": tools,
		"temperature": a.Temperature, "reasoningEffort": nil, "maxSteps": a.MaxSteps,
		"runTimeoutSec": a.RunTimeoutSec, "memoryEnabled": false, "memoryLastMessages": nil,
		"triggerOnMention": a.TriggerOnMention, "triggerOnAssign": a.TriggerOnAssign,
		"chatEnabled": a.ChatEnabled, "fieldTriggers": []any{}, "delegationDelaySec": a.DelegationDelay,
		"ownerUserId": a.OwnerUserID, "ownerName": ownerName, "runnerScope": scope,
		"lastSeenAt": a.LastSeenAt, "invocationUrl": nil, "createdAt": a.CreatedAt,
		"apiKeyStart": nil, "modelProvider": nil, "actionCount": 0, "skillCount": 0,
		"toolCount": len(tools), "canManage": canManage,
	}
}

// uploadAgentAvatar stores an image for the agent's bot user: the avatar is the
// user's image, so every place that shows the agent shows it too.
func (s *Server) uploadAgentAvatar(w http.ResponseWriter, r *http.Request) error {
	a, team, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, team) && (a.OwnerUserID == nil || *a.OwnerUserID != u.ID) {
		return forbidden("Only team admins can change agent avatars")
	}
	bot, err := s.Store.UserByID(r.Context(), a.UserID)
	if err != nil {
		return notFound("Agent not found")
	}
	return s.saveAvatar(w, r, bot)
}

func (s *Server) deleteAgentAvatar(w http.ResponseWriter, r *http.Request) error {
	a, team, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, team) && (a.OwnerUserID == nil || *a.OwnerUserID != u.ID) {
		return forbidden("Only team admins can change agent avatars")
	}
	bot, err := s.Store.UserByID(r.Context(), a.UserID)
	if err != nil {
		return notFound("Agent not found")
	}
	if err := s.clearAvatar(r, bot); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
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
	u, _ := s.requireUser(r)
	canManage := u != nil && s.canManageTeam(r, u, team)
	out := make([]map[string]any, 0, len(agents))
	for i := range agents {
		a := &agents[i]
		projects, _ := s.Store.AgentProjects(r.Context(), a.ID)
		out = append(out, s.agentDTO(r, a, projects, canManage))
	}
	return s.ok(w, out)
}

func (s *Server) getTeamAgent(w http.ResponseWriter, r *http.Request) error {
	a, team, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	projects, _ := s.Store.AgentProjects(r.Context(), a.ID)
	u, _ := s.requireUser(r)
	return s.ok(w, s.agentDTO(r, a, projects, u != nil && s.canManageTeam(r, u, team)))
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
	projects, _ := s.Store.AgentProjects(r.Context(), a.ID)
	return s.created(w, map[string]any{"agent": s.agentDTO(r, full, projects, true), "apiKey": rawToken})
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
	projects, _ := s.Store.AgentProjects(r.Context(), a.ID)
	return s.ok(w, s.agentDTO(r, full, projects, true))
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
	return s.ok(w, map[string]any{"apiKey": raw})
}

func (s *Server) teamAgentRuns(w http.ResponseWriter, r *http.Request) error {
	a, team, ws, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	teamProjects, _ := s.Store.TeamProjects(ctx, team.ID)
	projectIDs := []int{}
	if s.canManageTeam(r, u, team) || s.Store.IsWorkspaceManager(ctx, ws.ID, u.ID) || u.Role == "admin" {
		for _, p := range teamProjects {
			projectIDs = append(projectIDs, p.ID)
		}
	} else {
		teamSet := map[int]bool{}
		for _, p := range teamProjects {
			teamSet[p.ID] = true
		}
		accessible, _ := s.Store.AccessibleProjects(ctx, u.ID, false)
		for _, p := range accessible {
			if teamSet[p.ID] {
				projectIDs = append(projectIDs, p.ID)
			}
		}
	}
	before := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("before")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return badRequest("Invalid before")
		}
		before = n
	}
	limit := queryInt(r, "limit", 25)
	if limit < 1 {
		limit = 25
	}
	if limit > 50 {
		limit = 50
	}
	items := []map[string]any{}
	if len(projectIDs) > 0 {
		allowed := map[int]bool{}
		for _, id := range projectIDs {
			allowed[id] = true
		}
		runs, err := s.Store.Runs(ctx, 0, a.ID, "", 1000000)
		if err != nil {
			return err
		}
		matching := []store.AgentRun{}
		for _, run := range runs {
			if !allowed[run.ProjectID] || run.Trigger == "chat" {
				continue
			}
			if before > 0 && run.ID >= before {
				continue
			}
			matching = append(matching, run)
		}
		hasMore := len(matching) > limit
		page := matching
		if hasMore {
			page = matching[:limit]
		}
		for _, run := range page {
			items = append(items, s.agentRunHistoryDTO(run))
		}
		var nextCursor any
		if hasMore && len(page) > 0 {
			nextCursor = page[len(page)-1].ID
		}
		return s.ok(w, map[string]any{"items": items, "nextCursor": nextCursor})
	}
	return s.ok(w, map[string]any{"items": items, "nextCursor": nil})
}

func (s *Server) agentRunHistoryDTO(run store.AgentRun) map[string]any {
	nextAt := run.NextAttemptAt
	if nextAt.IsZero() {
		nextAt = run.CreatedAt
	}
	resp := map[string]any{
		"id":              run.ID,
		"status":          agentRunStatus(run.Status),
		"executionState":  agentRunExecutionState(run.Status),
		"trigger":         run.Trigger,
		"issueId":         run.IssueID,
		"issueIdentifier": run.IssueKey,
		"issueTitle":      run.IssueTitle,
		"documentId":      run.DocumentID,
		"documentTitle":   run.DocumentTitle,
		"prompt":          run.Prompt,
		"attempts":        run.Attempts,
		"lastError":       run.LastError,
		"output":          run.Output,
		"receivedAt":      nil,
		"nextAttemptAt":   nextAt,
		"createdAt":       run.CreatedAt,
	}
	if run.InputTokens != nil || run.OutputTokens != nil {
		in, out := 0, 0
		if run.InputTokens != nil {
			in = *run.InputTokens
		}
		if run.OutputTokens != nil {
			out = *run.OutputTokens
		}
		resp["contextTokens"] = in + out
	}
	return resp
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
	return s.ok(w, s.agentAnalyticsPayload(r, ws.ID, []store.Team{*team}))
}

func (s *Server) workspaceAgentAnalytics(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	teams, err := s.Store.Teams(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	if err != nil {
		return err
	}
	return s.ok(w, s.agentAnalyticsPayload(r, ws.ID, teams))
}

type agentUsageBucket struct {
	InputTokens  int
	OutputTokens int
	Runs         int
	Errors       int
}

func (b *agentUsageBucket) add(row store.AgentUsageRow) {
	b.InputTokens += row.InputTokens
	b.OutputTokens += row.OutputTokens
	b.Runs += row.Runs
	b.Errors += row.Errors
}

func (b agentUsageBucket) json() map[string]any {
	return map[string]any{
		"cost": 0, "inputTokens": b.InputTokens, "outputTokens": b.OutputTokens,
		"runs": b.Runs, "errors": b.Errors,
	}
}

// agentAnalyticsPayload matches the shape the web analytics pages consume:
// totals/previous, per-day tokens, per-team/agent/project breakdowns and the
// projects the viewer can read.
func (s *Server) agentAnalyticsPayload(r *http.Request, workspaceID int, teams []store.Team) map[string]any {
	ctx := r.Context()
	days := 30
	if raw := r.URL.Query().Get("days"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 365 {
			days = n
		}
	}
	now := time.Now().UTC()
	since := now.AddDate(0, 0, -days)
	previousSince := since.AddDate(0, 0, -days)

	projectFilter := map[int]bool{}
	if raw := r.URL.Query().Get("projectIds"); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
				projectFilter[n] = true
			}
		}
	}

	teamIDs := make([]int, 0, len(teams))
	teamSet := map[int]bool{}
	teamNames := map[int]string{}
	for _, t := range teams {
		teamIDs = append(teamIDs, t.ID)
		teamSet[t.ID] = true
		teamNames[t.ID] = t.Name
	}
	agentNames := map[int]string{}
	for _, t := range teams {
		agents, _ := s.Store.Agents(ctx, t.ID)
		for _, a := range agents {
			agentNames[a.ID] = a.Name
		}
	}
	u, _ := s.requireUser(r)
	projects, _ := s.Store.ProjectsForUser(ctx, workspaceID, u.ID, s.Store.IsWorkspaceManager(ctx, workspaceID, u.ID))
	projectNames := map[int]string{}
	readable := []map[string]any{}
	for _, p := range projects {
		if !teamSet[p.TeamID] {
			continue
		}
		projectNames[p.ID] = p.Name
		readable = append(readable, map[string]any{"projectId": p.ID, "name": p.Name})
	}

	current, _ := s.Store.AgentUsage(ctx, teamIDs, since, now)
	previous, _ := s.Store.AgentUsage(ctx, teamIDs, previousSince, since)
	keep := func(row store.AgentUsageRow) bool {
		return len(projectFilter) == 0 || projectFilter[row.ProjectID]
	}
	totals := &agentUsageBucket{}
	previousTotals := &agentUsageBucket{}
	dayBuckets := map[string]*agentUsageBucket{}
	teamBuckets := map[int]*agentUsageBucket{}
	agentBuckets := map[int]*agentUsageBucket{}
	projectBuckets := map[int]*agentUsageBucket{}
	for _, row := range current {
		if !keep(row) {
			continue
		}
		totals.add(row)
		if dayBuckets[row.Day] == nil {
			dayBuckets[row.Day] = &agentUsageBucket{}
		}
		dayBuckets[row.Day].add(row)
		if teamBuckets[row.TeamID] == nil {
			teamBuckets[row.TeamID] = &agentUsageBucket{}
		}
		teamBuckets[row.TeamID].add(row)
		if agentBuckets[row.AgentID] == nil {
			agentBuckets[row.AgentID] = &agentUsageBucket{}
		}
		agentBuckets[row.AgentID].add(row)
		if projectBuckets[row.ProjectID] == nil {
			projectBuckets[row.ProjectID] = &agentUsageBucket{}
		}
		projectBuckets[row.ProjectID].add(row)
	}
	for _, row := range previous {
		if keep(row) {
			previousTotals.add(row)
		}
	}

	dayKeys := make([]string, 0, len(dayBuckets))
	for day := range dayBuckets {
		dayKeys = append(dayKeys, day)
	}
	sort.Strings(dayKeys)
	tokensPerDay := make([]map[string]any, 0, len(dayKeys))
	for _, day := range dayKeys {
		b := dayBuckets[day]
		tokensPerDay = append(tokensPerDay, map[string]any{
			"day": day, "inputTokens": b.InputTokens, "outputTokens": b.OutputTokens, "cost": 0,
		})
	}

	intKeys := func(m map[int]*agentUsageBucket) []int {
		keys := make([]int, 0, len(m))
		for id := range m {
			keys = append(keys, id)
		}
		sort.Ints(keys)
		return keys
	}
	teamRows := []map[string]any{}
	for _, id := range intKeys(teamBuckets) {
		row := teamBuckets[id].json()
		row["teamId"], row["name"] = id, teamNames[id]
		teamRows = append(teamRows, row)
	}
	agentRows := []map[string]any{}
	for _, id := range intKeys(agentBuckets) {
		row := agentBuckets[id].json()
		row["agentId"], row["name"] = id, agentNames[id]
		agentRows = append(agentRows, row)
	}
	projectRows := []map[string]any{}
	for _, id := range intKeys(projectBuckets) {
		row := projectBuckets[id].json()
		row["projectId"], row["name"] = id, projectNames[id]
		projectRows = append(projectRows, row)
	}

	return map[string]any{
		"days":             days,
		"readableProjects": readable,
		"totals":           totals.json(),
		"previous":         previousTotals.json(),
		"models":           []any{},
		"tokensPerDay":     tokensPerDay,
		"teams":            teamRows,
		"agents":           agentRows,
		"projects":         projectRows,
	}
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
	a, team, _, err := s.teamAgent(r)
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, team) {
		return forbidden("Only team admins can test an agent invocation")
	}
	rawURL, encSecret, _ := s.Store.AgentInvocationSecret(r.Context(), a.ID)
	if rawURL == "" {
		return badRequest("Set an invocation URL first")
	}
	// The URL is configured outside the public API, but it is still fetched
	// from this server: apply the SSRF policy and pin the connection, as every
	// other outbound fetch does.
	opts := security.OutboundOptions{AllowHTTP: true, AllowedHosts: s.Cfg.SSRFAllowedHosts}
	target, _, err := security.ValidateOutboundURL(r.Context(), rawURL, opts)
	if err != nil {
		return badRequest("That URL is not allowed")
	}
	body, _ := json.Marshal(map[string]any{"type": "test", "agentId": a.ID})
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(body))
	if err != nil {
		return badRequest("Invocation failed: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "itsaplan-agents/1")
	req.Header.Set(security.EventHeader, "ping")
	if secret := decryptOrEmpty(s.Cipher, encSecret); secret != "" {
		req.Header.Set(security.SignatureHeader, security.SignPayload(secret, time.Now().Unix(), body))
	}
	client := &http.Client{
		Timeout:   15 * time.Second,
		Transport: &http.Transport{DialContext: security.NewSafeDialer(s.Cfg.SSRFAllowedHosts, false)},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			_, _, err := security.ValidateOutboundURL(req.Context(), req.URL.String(), opts)
			return err
		},
	}
	resp, err := client.Do(req)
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
	teamID := mustInt(r.PathValue("teamId"))
	if _, _, err := s.team(r, teamID); err != nil {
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
	if tid, ok := skill["teamId"].(int); !ok || tid != teamID {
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
	teamID := mustInt(r.PathValue("teamId"))
	if _, _, err := s.team(r, teamID); err != nil {
		return err
	}
	if tid, ok := skill["teamId"].(int); !ok || tid != teamID {
		return notFound("Skill not found")
	}
	md := "# " + fmt.Sprint(skill["name"]) + "\n\n" + fmt.Sprint(skill["description"]) + "\n"
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	_, _ = w.Write([]byte(md))
	return nil
}

func (s *Server) updateSkill(w http.ResponseWriter, r *http.Request) error {
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, team) {
		return forbidden("Only team admins can change skills")
	}
	id, err := pathInt(r, "skillId")
	if err != nil {
		return err
	}
	existing, err := s.Store.SkillByID(r.Context(), id)
	if err != nil {
		return notFound("Skill not found")
	}
	if tid, ok := existing["teamId"].(int); !ok || tid != team.ID {
		return notFound("Skill not found")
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
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, team) {
		return forbidden("Only team admins can change skills")
	}
	id, err := pathInt(r, "skillId")
	if err != nil {
		return err
	}
	existing, err := s.Store.SkillByID(r.Context(), id)
	if err != nil {
		return notFound("Skill not found")
	}
	if tid, ok := existing["teamId"].(int); !ok || tid != team.ID {
		return notFound("Skill not found")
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
	if tools == nil {
		tools = []map[string]any{}
	}
	for _, t := range tools {
		if _, ok := t["label"]; !ok {
			t["label"] = t["toolKey"]
		}
	}
	page := queryInt(r, "page", 1)
	pageSize := queryInt(r, "pageSize", 25)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 25
	}
	total := len(tools)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return s.ok(w, map[string]any{"items": tools[start:end], "total": total, "page": page, "pageSize": pageSize})
}

func (s *Server) listToolOptions(w http.ResponseWriter, r *http.Request) error {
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
	if tools == nil {
		tools = []map[string]any{}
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

func (s *Server) getTool(w http.ResponseWriter, r *http.Request) error {
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "agentToolId")
	if err != nil {
		return err
	}
	tools, err := s.Store.Tools(r.Context(), team.ID)
	if err != nil {
		return err
	}
	for _, t := range tools {
		if tid, ok := t["id"].(int); ok && tid == id {
			return s.ok(w, t)
		}
	}
	return notFound("Tool not found")
}

func (s *Server) deleteTool(w http.ResponseWriter, r *http.Request) error {
	team, _, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "agentToolId")
	if err != nil {
		return err
	}
	tools, _ := s.Store.Tools(r.Context(), team.ID)
	owned := false
	for _, t := range tools {
		if tid, ok := t["id"].(int); ok && tid == id {
			owned = true
		}
	}
	if !owned {
		return notFound("Tool not found")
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
		{"provider": "openai", "name": "OpenAI", "kind": "llm", "key": "openai", "label": "OpenAI", "tools": []any{}},
		{"provider": "anthropic", "name": "Anthropic", "kind": "llm", "key": "anthropic", "label": "Anthropic", "tools": []any{}},
		{"provider": "google", "name": "Google Gemini", "kind": "llm", "key": "google", "label": "Google Gemini", "tools": []any{}},
		{"provider": "openrouter", "name": "OpenRouter", "kind": "llm", "key": "openrouter", "label": "OpenRouter", "tools": []any{}},
		{"provider": "github", "name": "GitHub", "kind": "code", "key": "github", "label": "GitHub", "tools": []any{}},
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
			out = append(out, map[string]any{
				"id": a.ID, "name": a.Name, "image": store.AvatarImage(a.UserID, a.Image), "kind": a.Kind, "model": a.Model,
			})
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
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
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
	out := []map[string]any{}
	for _, t := range teams {
		agents, _ := s.Store.Agents(r.Context(), t.ID)
		for i := range agents {
			a := &agents[i]
			if !a.ChatEnabled {
				continue
			}
			projects, _ := s.Store.AgentProjects(r.Context(), a.ID)
			dto := s.agentDTO(r, a, projects, false)
			dto["teamName"] = t.Name
			dto["workspaceId"] = ws.ID
			dto["workspaceName"] = ws.Name
			out = append(out, dto)
		}
	}
	return s.ok(w, out)
}

func (s *Server) agentAccess(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	teams, _ := s.Store.Teams(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	createTeamIDs := []int{}
	for i := range teams {
		if s.canManageTeam(r, u, &teams[i]) {
			createTeamIDs = append(createTeamIDs, teams[i].ID)
		}
	}
	return s.ok(w, map[string]any{"chat": true, "createTeamIds": createTeamIDs})
}

// listWorkspaceAgents is the workspace-wide agent list behind Home's Agents page:
// every team's agents the caller may read, narrowed by the team/project picks and
// the kinds and search the page sends.
func (s *Server) listWorkspaceAgents(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	teams, _ := s.Store.Teams(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	q := r.URL.Query()
	teamFilter := csvSet(q.Get("teamIds"))
	projectFilter := csvSet(q.Get("projectIds"))
	kinds := csvSet(q.Get("kind"))
	search := strings.ToLower(strings.TrimSpace(q.Get("search")))
	items := []map[string]any{}
	for _, t := range teams {
		if len(teamFilter) > 0 && !teamFilter[strconv.Itoa(t.ID)] {
			continue
		}
		agents, _ := s.Store.Agents(r.Context(), t.ID)
		for i := range agents {
			a := &agents[i]
			if len(kinds) > 0 && !kinds[a.Kind] {
				continue
			}
			if search != "" && !strings.Contains(strings.ToLower(a.Name), search) &&
				!strings.Contains(strings.ToLower(a.Username), search) {
				continue
			}
			projects, _ := s.Store.AgentProjects(r.Context(), a.ID)
			if len(projectFilter) > 0 {
				found := false
				for _, pid := range projects {
					if projectFilter[strconv.Itoa(pid)] {
						found = true
					}
				}
				if !found {
					continue
				}
			}
			dto := s.agentDTO(r, a, projects, false)
			dto["teamName"] = t.Name
			dto["workspaceId"] = ws.ID
			dto["workspaceName"] = ws.Name
			items = append(items, dto)
		}
	}
	page := queryInt(r, "page", 1)
	if page < 1 {
		page = 1
	}
	pageSize := queryInt(r, "pageSize", 20)
	if pageSize < 1 {
		pageSize = 20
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
	return s.ok(w, webPage(items[start:end], total, page, pageSize))
}

// workspaceAgentProviders lists the model providers an agent could run on. This
// port has no integration credentials of its own, so the picker is empty.
func (s *Server) workspaceAgentProviders(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, []any{})
}

// ---------------- runner ----------------

func (s *Server) runnerAgent(r *http.Request) (*store.Agent, error) {
	// The runner token is a credential: header only, never a query string, so
	// it cannot end up in proxy logs or a Referer.
	token := r.Header.Get("X-Agent-Token")
	if token == "" {
		token = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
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
		return err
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
		return err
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
	if _, _, _, err := s.projectByID(r, run.ProjectID); err != nil {
		return err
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

func agentRunExecutionState(status string) string {
	switch status {
	case "queued":
		return "queued"
	case "running":
		return "running"
	case "completed", "succeeded", "success":
		return "success"
	case "canceled", "cancelled":
		return "canceled"
	default:
		return status
	}
}

func agentRunStatus(status string) string {
	switch status {
	case "queued", "running":
		return "pending"
	case "completed", "succeeded", "success":
		return "success"
	case "canceled", "cancelled":
		return "canceled"
	default:
		return status
	}
}

func parsePositiveIDList(raw string) (map[int]bool, bool) {
	out := map[int]bool{}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out, true
	}
	for _, part := range strings.Split(raw, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || n <= 0 {
			return nil, false
		}
		out[n] = true
	}
	return out, true
}

func projectIDsOf(projects []store.Project) []int {
	ids := make([]int, 0, len(projects))
	for _, p := range projects {
		ids = append(ids, p.ID)
	}
	return ids
}

func (s *Server) teamRunsAllowed(r *http.Request, u *store.User, team *store.Team) bool {
	if u == nil || team == nil {
		return false
	}
	if u.Role == "admin" || s.Store.IsWorkspaceManager(r.Context(), team.WorkspaceID, u.ID) {
		return true
	}
	role := s.Store.TeamRole(r.Context(), team.ID, u.ID)
	return role == "owner" || role == "admin" || role == "manager"
}

func (s *Server) workspaceRunsAllowed(r *http.Request, u *store.User, ws *store.Workspace) bool {
	if u == nil || ws == nil {
		return false
	}
	return u.Role == "admin" || s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID)
}

// runScopeProjects resolves the projects in scope for a runner-queue route.
func (s *Server) runScopeProjects(r *http.Request) (*store.User, []store.Project, bool, error) {
	u, err := s.requireUser(r)
	if err != nil {
		return nil, nil, false, err
	}
	ctx := r.Context()
	if ref := r.PathValue("projectRef"); ref != "" {
		p, _, _, err := s.project(r, ref)
		if err != nil {
			return nil, nil, false, err
		}
		return u, []store.Project{*p}, true, nil
	}
	if raw := r.PathValue("teamId"); raw != "" {
		id, err := strconv.Atoi(raw)
		if err != nil || id <= 0 {
			return nil, nil, false, badRequest("Invalid teamId")
		}
		team, _, err := s.team(r, id)
		if err != nil {
			return nil, nil, false, err
		}
		if !s.teamRunsAllowed(r, u, team) {
			return nil, nil, false, forbidden("Only whoever runs the team or its workspace reads its runs")
		}
		projects, err := s.Store.TeamProjects(ctx, team.ID)
		if err != nil {
			return nil, nil, false, err
		}
		return u, projects, true, nil
	}
	if r.PathValue("workspaceId") != "" {
		ws, err := s.pathWorkspace(r)
		if err != nil {
			return nil, nil, false, err
		}
		if !s.workspaceRunsAllowed(r, u, ws) {
			return nil, nil, false, notFound("Workspace not found")
		}
		all := s.Store.IsWorkspaceManager(ctx, ws.ID, u.ID) || u.Role == "admin"
		projects, err := s.Store.ProjectsForUser(ctx, ws.ID, u.ID, all)
		if err != nil {
			return nil, nil, false, err
		}
		return u, projects, true, nil
	}
	projects, err := s.Store.AccessibleProjects(ctx, u.ID, u.Role == "admin")
	if err != nil {
		return nil, nil, false, err
	}
	return u, projects, false, nil
}

func filterProjectsByQuery(r *http.Request, projects []store.Project) ([]store.Project, bool) {
	raw := r.URL.Query().Get("projectIds")
	if strings.TrimSpace(raw) == "" {
		return projects, true
	}
	wanted, ok := parsePositiveIDList(raw)
	if !ok {
		return nil, false
	}
	out := make([]store.Project, 0, len(projects))
	for _, p := range projects {
		if wanted[p.ID] {
			out = append(out, p)
		}
	}
	return out, true
}

func runMatchesQuery(run store.AgentRun, term string) bool {
	term = strings.ToLower(strings.TrimSpace(term))
	if term == "" {
		return true
	}
	if strings.HasPrefix(term, "@") {
		term = strings.TrimPrefix(term, "@")
	}
	parts := []string{run.AgentUsername}
	if run.IssueTitle != nil {
		parts = append(parts, *run.IssueTitle)
	}
	if run.IssueKey != nil {
		parts = append(parts, *run.IssueKey)
	}
	if run.ScheduleName != nil {
		parts = append(parts, *run.ScheduleName)
	}
	return strings.Contains(strings.ToLower(strings.Join(parts, " ")), term)
}

func (s *Server) canReadRunSteps(ctx context.Context, u *store.User, projectID int) bool {
	if u == nil {
		return false
	}
	p, err := s.Store.ProjectByID(ctx, projectID)
	if err != nil {
		return false
	}
	if team, err := s.Store.TeamByID(ctx, p.TeamID); err == nil {
		if s.Store.IsWorkspaceManager(ctx, team.WorkspaceID, u.ID) {
			return true
		}
		role := s.Store.TeamRole(ctx, team.ID, u.ID)
		if role == "admin" || role == "owner" {
			return true
		}
	}
	role := s.Store.ProjectRole(ctx, projectID, u.ID)
	return role == "admin" || role == "owner"
}

func (s *Server) runnerQueueRunDTO(r *http.Request, u *store.User, run store.AgentRun, userCache map[string]*store.User, canReadCache map[int]bool, agentCache map[int]*store.Agent) map[string]any {
	ctx := r.Context()
	kind := run.AgentKind
	if kind == "" {
		kind = "internal"
	}
	nextAt := run.NextAttemptAt
	if nextAt.IsZero() {
		nextAt = run.CreatedAt
	}
	projectRef := run.ProjectKey
	if run.TeamRef != "" {
		projectRef = run.TeamRef + "." + run.ProjectKey
	}
	getUser := func(id string) *store.User {
		if v, ok := userCache[id]; ok {
			return v
		}
		v, _ := s.Store.UserByID(ctx, id)
		userCache[id] = v
		return v
	}
	var initiator any
	if run.RequestedBy != nil && *run.RequestedBy != "" {
		if person := getUser(*run.RequestedBy); person != nil {
			initiator = map[string]any{"id": person.ID, "name": person.Name, "image": store.AvatarImage(person.ID, person.Image)}
		}
	}
	var startedBy any
	if run.StartedByUserID != nil && *run.StartedByUserID != "" {
		if person := getUser(*run.StartedByUserID); person != nil {
			var agentUsername any
			if a, err := s.Store.AgentByUserID(ctx, person.ID); err == nil && a != nil {
				agentUsername = a.Username
			}
			startedBy = map[string]any{"name": person.Name, "image": store.AvatarImage(person.ID, person.Image), "agentUsername": agentUsername}
		}
	}
	var parentRun any
	if run.ParentRunID != nil {
		if pr, err := s.Store.RunByID(ctx, *run.ParentRunID); err == nil && pr != nil {
			ref := pr.ProjectKey
			if pr.TeamRef != "" {
				ref = pr.TeamRef + "." + pr.ProjectKey
			}
			parentRun = map[string]any{"id": pr.ID, "projectRef": ref}
		}
	}
	var rootRun any
	if run.RootRunID != nil {
		if rr, err := s.Store.RunByID(ctx, *run.RootRunID); err == nil && rr != nil {
			ref := rr.ProjectKey
			if rr.TeamRef != "" {
				ref = rr.TeamRef + "." + rr.ProjectKey
			}
			var rootInitiator any
			if rr.RequestedBy != nil && *rr.RequestedBy != "" {
				if person := getUser(*rr.RequestedBy); person != nil {
					rootInitiator = map[string]any{"name": person.Name, "image": store.AvatarImage(person.ID, person.Image)}
				}
			}
			rootRun = map[string]any{
				"id": rr.ID, "projectRef": ref, "scheduleName": rr.ScheduleName, "initiator": rootInitiator,
			}
		}
	}
	var document any
	if run.DocumentID != nil {
		title := ""
		if run.DocumentTitle != nil {
			title = *run.DocumentTitle
		}
		document = map[string]any{"id": *run.DocumentID, "title": title}
	}
	var runnerState any
	if kind == "external" {
		a, ok := agentCache[run.AgentID]
		if !ok {
			a, _ = s.Store.AgentByID(ctx, run.AgentID)
			agentCache[run.AgentID] = a
		}
		if a != nil {
			if url, _, err := s.Store.AgentInvocationSecret(ctx, run.AgentID); err == nil && url != "" {
				runnerState = "push"
			} else if a.LastSeenAt == nil {
				runnerState = "never"
			} else if time.Since(*a.LastSeenAt) <= 90*time.Second {
				runnerState = "online"
			} else {
				runnerState = "offline"
			}
		}
	}
	canRead := false
	if run.RequestedBy != nil && u != nil && *run.RequestedBy == u.ID {
		canRead = true
	} else if v, ok := canReadCache[run.ProjectID]; ok {
		canRead = v
	} else {
		canRead = s.canReadRunSteps(ctx, u, run.ProjectID)
		canReadCache[run.ProjectID] = canRead
	}
	resp := map[string]any{
		"id":             run.ID,
		"agentId":        run.AgentID,
		"username":       run.AgentUsername,
		"agentImage":     run.AgentImage,
		"kind":           kind,
		"status":         agentRunStatus(run.Status),
		"executionState": agentRunExecutionState(run.Status),
		"trigger":        run.Trigger,
		"prompt":         run.Prompt,
		"output":         run.Output,
		"attempts":       run.Attempts,
		"lastError":      run.LastError,
		"inputTokens":    run.InputTokens,
		"outputTokens":   run.OutputTokens,
		"createdAt":      run.CreatedAt,
		"startedAt":      run.StartedAt,
		"receivedAt":     nil,
		"finishedAt":     run.FinishedAt,
		"nextAttemptAt":  nextAt,
		"runnerState":    runnerState,
		"issueId":        run.IssueID,
		"sequenceNumber": run.IssueSequence,
		"issueTitle":     run.IssueTitle,
		"scheduleId":     run.ScheduleID,
		"scheduleName":   run.ScheduleName,
		"projectRef":     projectRef,
		"document":       document,
		"initiator":      initiator,
		"startedBy":      startedBy,
		"parentRun":      parentRun,
		"rootRun":        rootRun,
		"canceledBy":     nil,
		"canReadSteps":   canRead,
	}
	if run.InputTokens != nil || run.OutputTokens != nil {
		in, out := 0, 0
		if run.InputTokens != nil {
			in = *run.InputTokens
		}
		if run.OutputTokens != nil {
			out = *run.OutputTokens
		}
		resp["contextTokens"] = in + out
	}
	return resp
}

func (s *Server) runnerQueuePage(w http.ResponseWriter, r *http.Request, u *store.User, projects []store.Project) error {
	projects, ok := filterProjectsByQuery(r, projects)
	if !ok {
		return badRequest("Invalid projectIds")
	}
	ids := projectIDsOf(projects)
	runs, err := s.Store.RunsForProjects(r.Context(), ids)
	if err != nil {
		return err
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	runID := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("runId")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			return badRequest("Invalid runId")
		}
		runID = n
	}
	state := r.URL.Query().Get("state")
	initiators := csvSet(r.URL.Query().Get("initiatorIds"))
	queued, running, failed := 0, 0, 0
	matching := []store.AgentRun{}
	for _, run := range runs {
		if runID > 0 && run.ID != runID {
			continue
		}
		if len(initiators) > 0 && (run.RequestedBy == nil || !initiators[*run.RequestedBy]) {
			continue
		}
		if !runMatchesQuery(run, q) {
			continue
		}
		switch run.Status {
		case "queued":
			queued++
		case "running":
			running++
		case "failed":
			failed++
		}
		if state == "failed" && run.Status != "failed" {
			continue
		}
		if state == "active" && run.Status != "queued" && run.Status != "running" {
			continue
		}
		matching = append(matching, run)
	}
	sort.SliceStable(matching, func(i, j int) bool {
		rank := func(s string) int {
			switch s {
			case "running":
				return 0
			case "queued":
				return 1
			default:
				return 2
			}
		}
		ri, rj := rank(matching[i].Status), rank(matching[j].Status)
		if ri != rj {
			return ri < rj
		}
		if matching[i].Status == "queued" && matching[j].Status == "queued" {
			if !matching[i].NextAttemptAt.Equal(matching[j].NextAttemptAt) {
				return matching[i].NextAttemptAt.Before(matching[j].NextAttemptAt)
			}
		}
		if !matching[i].CreatedAt.Equal(matching[j].CreatedAt) {
			return matching[i].CreatedAt.After(matching[j].CreatedAt)
		}
		return matching[i].ID > matching[j].ID
	})
	page := queryInt(r, "page", 1)
	if page < 1 {
		page = 1
	}
	pageSize := queryInt(r, "pageSize", 25)
	if pageSize < 1 {
		pageSize = 25
	}
	if pageSize > 100 {
		pageSize = 100
	}
	total := len(matching)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	items := make([]map[string]any, 0, end-start)
	userCache := map[string]*store.User{}
	canReadCache := map[int]bool{}
	agentCache := map[int]*store.Agent{}
	for _, run := range matching[start:end] {
		items = append(items, s.runnerQueueRunDTO(r, u, run, userCache, canReadCache, agentCache))
	}
	return s.ok(w, map[string]any{
		"items": items, "total": total, "page": page, "pageSize": pageSize,
		"queued": queued, "running": running, "failed": failed,
	})
}

func (s *Server) runQueue(w http.ResponseWriter, r *http.Request) error {
	u, projects, _, err := s.runScopeProjects(r)
	if err != nil {
		return err
	}
	return s.runnerQueuePage(w, r, u, projects)
}

func (s *Server) projectRunQueue(w http.ResponseWriter, r *http.Request) error {
	u, projects, _, err := s.runScopeProjects(r)
	if err != nil {
		return err
	}
	return s.runnerQueuePage(w, r, u, projects)
}

func (s *Server) teamRunQueue(w http.ResponseWriter, r *http.Request) error {
	u, projects, _, err := s.runScopeProjects(r)
	if err != nil {
		return err
	}
	return s.runnerQueuePage(w, r, u, projects)
}

func (s *Server) workspaceRunQueue(w http.ResponseWriter, r *http.Request) error {
	u, projects, _, err := s.runScopeProjects(r)
	if err != nil {
		return err
	}
	return s.runnerQueuePage(w, r, u, projects)
}

func (s *Server) runInitiators(w http.ResponseWriter, r *http.Request) error {
	_, projects, members, err := s.runScopeProjects(r)
	if err != nil {
		return err
	}
	projects, ok := filterProjectsByQuery(r, projects)
	if !ok {
		return badRequest("Invalid projectIds")
	}
	ids := projectIDsOf(projects)
	runs, err := s.Store.RunsForProjects(r.Context(), ids)
	if err != nil {
		return err
	}
	people := map[string]*store.User{}
	if members {
		for _, p := range projects {
			mems, _ := s.Store.ProjectMembers(r.Context(), p.ID)
			for _, m := range mems {
				if !m.User.IsAgent {
					u := m.User
					people[u.ID] = &u
				}
			}
		}
	}
	for _, run := range runs {
		if run.RequestedBy == nil || *run.RequestedBy == "" {
			continue
		}
		if _, done := people[*run.RequestedBy]; done {
			continue
		}
		if person, err := s.Store.UserByID(r.Context(), *run.RequestedBy); err == nil && !person.IsAgent {
			people[person.ID] = person
		}
	}
	list := make([]*store.User, 0, len(people))
	for _, person := range people {
		list = append(list, person)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Name != list[j].Name {
			return list[i].Name < list[j].Name
		}
		return list[i].ID < list[j].ID
	})
	out := make([]map[string]any, 0, len(list))
	for _, person := range list {
		out = append(out, map[string]any{"id": person.ID, "name": person.Name, "image": store.AvatarImage(person.ID, person.Image)})
	}
	return s.ok(w, out)
}

func (s *Server) runProjectOptions(w http.ResponseWriter, r *http.Request) error {
	_, projects, _, err := s.runScopeProjects(r)
	if err != nil {
		return err
	}
	sort.SliceStable(projects, func(i, j int) bool {
		if projects[i].Name != projects[j].Name {
			return projects[i].Name < projects[j].Name
		}
		return projects[i].ID < projects[j].ID
	})
	teamCache := map[int]*store.Team{}
	out := []map[string]any{}
	for _, p := range projects {
		team, ok := teamCache[p.TeamID]
		if !ok {
			team, _ = s.Store.TeamByID(r.Context(), p.TeamID)
			teamCache[p.TeamID] = team
		}
		ref := p.Key
		if team != nil {
			slug := team.Slug
			if slug == "" {
				slug = strconv.Itoa(team.ID)
			}
			ref = slug + "." + p.Key
		}
		out = append(out, map[string]any{"id": p.ID, "name": p.Name, "ref": ref})
	}
	return s.ok(w, out)
}

func (s *Server) workspaceRunsInFlight(r *http.Request, ws *store.Workspace) (int, int, error) {
	projects, err := s.Store.ProjectsForUser(r.Context(), ws.ID, "", true)
	if err != nil {
		return 0, 0, err
	}
	runs, err := s.Store.RunsForProjects(r.Context(), projectIDsOf(projects))
	if err != nil {
		return 0, 0, err
	}
	running := 0
	for _, run := range runs {
		if run.Status == "running" {
			running++
		}
	}
	limit := ws.MaxConcurrentRuns
	if limit < 0 {
		limit = 0
	}
	return running, limit, nil
}

func (s *Server) projectInFlight(w http.ResponseWriter, r *http.Request) error {
	p, _, ws, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	_ = p
	running, limit, err := s.workspaceRunsInFlight(r, ws)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"running": running, "limit": limit})
}

func (s *Server) teamInFlight(w http.ResponseWriter, r *http.Request) error {
	team, ws, err := s.team(r, mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.teamRunsAllowed(r, u, team) {
		return forbidden("Only whoever runs the team or its workspace reads its runs")
	}
	running, limit, err := s.workspaceRunsInFlight(r, ws)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"running": running, "limit": limit})
}

func (s *Server) workspaceInFlight(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.workspaceRunsAllowed(r, u, ws) {
		return notFound("Workspace not found")
	}
	running, limit, err := s.workspaceRunsInFlight(r, ws)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"running": running, "limit": limit})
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

func (s *Server) scheduleTypes(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireUser(r); err != nil {
		return err
	}
	return s.ok(w, []string{"cron", "status"})
}

func (s *Server) scheduleProject(r *http.Request) (*store.Project, *store.Team, error) {
	p, team, _, err := s.project(r, r.PathValue("projectRef"))
	return p, team, err
}

// scheduleWorkspace projects resolves a workspace and the projects in it whose
// schedules the caller may read, narrowed by the optional projectIds query.
func (s *Server) scheduleWorkspace(r *http.Request) (*store.Workspace, []store.Project, error) {
	u, err := s.requireUser(r)
	if err != nil {
		return nil, nil, err
	}
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return nil, nil, err
	}
	all := s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID) || u.Role == "admin"
	projects, err := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, all)
	if err != nil {
		return nil, nil, err
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("projectIds")); raw != "" {
		wanted := map[int]bool{}
		for _, part := range strings.Split(raw, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && n > 0 {
				wanted[n] = true
			}
		}
		filtered := make([]store.Project, 0, len(projects))
		for _, p := range projects {
			if wanted[p.ID] {
				filtered = append(filtered, p)
			}
		}
		projects = filtered
	}
	return ws, projects, nil
}

func csvSet(v string) map[string]bool {
	out := map[string]bool{}
	for _, part := range strings.Split(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out[part] = true
		}
	}
	return out
}

func (s *Server) scheduleResponse(r *http.Request, sc store.AgentSchedule) map[string]any {
	actorID := ""
	if u, err := s.requireUser(r); err == nil {
		actorID = u.ID
	}
	canTrigger := sc.AgentKind == "internal" || sc.AgentRunnerScope != "owner" ||
		sc.AgentOwnerUserID == nil || *sc.AgentOwnerUserID == actorID
	options := sc.Options
	if options == nil {
		options = map[string]any{}
	}
	return map[string]any{
		"id":            sc.ID,
		"projectId":     sc.ProjectID,
		"agentId":       sc.AgentID,
		"agentName":     sc.AgentName,
		"agentImage":    sc.AgentImage,
		"name":          sc.Name,
		"type":          sc.Type,
		"prompt":        sc.Prompt,
		"cron":          sc.Cron,
		"timezone":      sc.Timezone,
		"columnId":      sc.ColumnID,
		"delaySec":      sc.DelaySec,
		"options":       options,
		"status":        sc.Status,
		"nextRunAt":     sc.NextRunAt,
		"lastRunAt":     sc.LastRunAt,
		"lastRunStatus": sc.LastRunStatus,
		"pendingRuns":   sc.PendingRuns,
		"canTrigger":    canTrigger,
		"supported":     (sc.Type == "cron" || sc.Type == "status") && len(options) == 0,
		"createdAt":     sc.CreatedAt,
		"updatedAt":     sc.UpdatedAt,
	}
}

func (s *Server) schedulePage(r *http.Request, schedules []store.AgentSchedule) map[string]any {
	q := r.URL.Query()
	search := strings.ToLower(strings.TrimSpace(q.Get("search")))
	types := csvSet(q.Get("type"))
	agents := csvSet(q.Get("agentId"))
	statuses := csvSet(q.Get("status"))
	filtered := make([]store.AgentSchedule, 0, len(schedules))
	for _, sc := range schedules {
		if search != "" && !strings.Contains(strings.ToLower(sc.Name), search) && !strings.Contains(strings.ToLower(sc.Prompt), search) {
			continue
		}
		if len(types) > 0 && !types[sc.Type] {
			continue
		}
		if len(agents) > 0 && !agents[strconv.Itoa(sc.AgentID)] {
			continue
		}
		if len(statuses) > 0 && !statuses[sc.Status] {
			continue
		}
		filtered = append(filtered, sc)
	}
	sort.SliceStable(filtered, func(i, j int) bool { return filtered[i].ID > filtered[j].ID })
	page := queryInt(r, "page", 1)
	if page < 1 {
		page = 1
	}
	pageSize := queryInt(r, "pageSize", 25)
	if pageSize < 1 {
		pageSize = 25
	}
	if pageSize > 100 {
		pageSize = 100
	}
	total := len(filtered)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	items := make([]map[string]any, 0, end-start)
	for _, sc := range filtered[start:end] {
		items = append(items, s.scheduleResponse(r, sc))
	}
	return map[string]any{"items": items, "total": total, "page": page, "pageSize": pageSize}
}

func (s *Server) scheduleAgentOptions(ctx context.Context, schedules []store.AgentSchedule) []map[string]any {
	seen := map[int]bool{}
	options := []map[string]any{}
	for _, sc := range schedules {
		if seen[sc.AgentID] {
			continue
		}
		seen[sc.AgentID] = true
		a, err := s.Store.AgentByID(ctx, sc.AgentID)
		if err != nil {
			continue
		}
		options = append(options, map[string]any{"id": a.ID, "name": a.Name, "image": store.AvatarImage(a.UserID, a.Image)})
	}
	sort.Slice(options, func(i, j int) bool {
		ni, _ := options[i]["name"].(string)
		nj, _ := options[j]["name"].(string)
		if ni != nj {
			return ni < nj
		}
		return options[i]["id"].(int) < options[j]["id"].(int)
	})
	return options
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
	return s.ok(w, s.schedulePage(r, schedules))
}

func (s *Server) projectScheduleAgents(w http.ResponseWriter, r *http.Request) error {
	p, _, err := s.scheduleProject(r)
	if err != nil {
		return err
	}
	schedules, err := s.Store.Schedules(r.Context(), p.ID, 0)
	if err != nil {
		return err
	}
	return s.ok(w, s.scheduleAgentOptions(r.Context(), schedules))
}

func (s *Server) scheduleWorkspaceSchedules(r *http.Request) ([]store.AgentSchedule, error) {
	_, projects, err := s.scheduleWorkspace(r)
	if err != nil {
		return nil, err
	}
	out := []store.AgentSchedule{}
	for _, p := range projects {
		schedules, err := s.Store.Schedules(r.Context(), p.ID, 0)
		if err != nil {
			return nil, err
		}
		out = append(out, schedules...)
	}
	return out, nil
}

func (s *Server) workspaceSchedules(w http.ResponseWriter, r *http.Request) error {
	schedules, err := s.scheduleWorkspaceSchedules(r)
	if err != nil {
		return err
	}
	return s.ok(w, s.schedulePage(r, schedules))
}

func (s *Server) workspaceScheduleAgents(w http.ResponseWriter, r *http.Request) error {
	schedules, err := s.scheduleWorkspaceSchedules(r)
	if err != nil {
		return err
	}
	return s.ok(w, s.scheduleAgentOptions(r.Context(), schedules))
}

func (s *Server) workspaceScheduleProjects(w http.ResponseWriter, r *http.Request) error {
	_, projects, err := s.scheduleWorkspace(r)
	if err != nil {
		return err
	}
	out := []map[string]any{}
	for _, p := range projects {
		cols, _ := s.Store.Columns(r.Context(), p.ID)
		columns := make([]map[string]any, 0, len(cols))
		for _, c := range cols {
			columns = append(columns, map[string]any{"id": c.ID, "name": c.Name})
		}
		out = append(out, map[string]any{
			"id":      p.ID,
			"columns": columns,
			"can":     map[string]bool{"create": true, "edit": true, "delete": true},
		})
	}
	return s.ok(w, out)
}

func scheduleTypeValid(t string) bool { return t == "cron" || t == "status" }

func scheduleStatusValid(s string) bool { return s == "active" || s == "paused" }

func scheduleNextCron(expr string) (time.Time, error) {
	parsed, err := cron.ParseStandard(expr)
	if err != nil {
		return time.Time{}, badRequest("Invalid cron expression")
	}
	next := parsed.Next(time.Now())
	if next.IsZero() {
		return time.Time{}, badRequest("Invalid cron expression")
	}
	return next, nil
}

func (s *Server) checkScheduleColumn(r *http.Request, p *store.Project, columnID int) error {
	col, err := s.Store.ColumnByID(r.Context(), columnID)
	if err != nil || col.ProjectID != p.ID {
		return badRequest("Select a column of this project")
	}
	return nil
}

func scheduleHasOptions(options map[string]any) bool {
	return len(options) > 0
}

func (s *Server) scheduleAgent(r *http.Request, p *store.Project, team *store.Team, agentID int) (*store.Agent, error) {
	a, err := s.agentForTeam(r, agentID, team)
	if err != nil {
		return nil, badRequest("Choose an agent")
	}
	projects, _ := s.Store.AgentProjects(r.Context(), a.ID)
	if len(projects) > 0 {
		found := false
		for _, id := range projects {
			if id == p.ID {
				found = true
				break
			}
		}
		if !found {
			return nil, badRequest("Choose an agent")
		}
	}
	if a.Kind == "external" && a.RunnerScope == "owner" && a.OwnerUserID != nil {
		if u, err := s.requireUser(r); err == nil && u.ID != *a.OwnerUserID {
			return nil, forbidden("This agent only takes tasks from its owner")
		}
	}
	return a, nil
}

func (s *Server) scheduleNameTaken(r *http.Request, projectID, agentID int, name string, exceptID int) bool {
	list, err := s.Store.Schedules(r.Context(), projectID, agentID)
	if err != nil {
		return false
	}
	for _, existing := range list {
		if existing.ID != exceptID && existing.Name == name {
			return true
		}
	}
	return false
}

func (s *Server) createSchedule(w http.ResponseWriter, r *http.Request) error {
	p, team, err := s.scheduleProject(r)
	if err != nil {
		return err
	}
	var in struct {
		AgentID  int            `json:"agentId"`
		Name     string         `json:"name"`
		Type     string         `json:"type"`
		Prompt   *string        `json:"prompt"`
		Cron     *string        `json:"cron"`
		ColumnID *int           `json:"columnId"`
		DelaySec *int           `json:"delaySec"`
		Options  map[string]any `json:"options"`
		Status   *string        `json:"status"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	typ := strings.TrimSpace(in.Type)
	if typ == "" {
		typ = "cron"
	}
	if !scheduleTypeValid(typ) {
		return badRequest("Unknown schedule type")
	}
	if scheduleHasOptions(in.Options) {
		return badRequest("This instance takes no schedule options")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return badRequest("Name is required")
	}
	if len(name) > 120 {
		return badRequest("Name is too long")
	}
	if _, err := s.scheduleAgent(r, p, team, in.AgentID); err != nil {
		return err
	}
	if s.scheduleNameTaken(r, p.ID, in.AgentID, name, 0) {
		return statusErr(http.StatusConflict, "A schedule for this agent with this name already exists.")
	}
	status := "active"
	if in.Status != nil {
		status = strings.TrimSpace(*in.Status)
		if !scheduleStatusValid(status) {
			return badRequest("Invalid schedule status")
		}
	}
	sc := store.AgentSchedule{
		AgentID: in.AgentID, ProjectID: p.ID, Name: name, Type: typ, Timezone: "UTC",
		Status: status, Options: map[string]any{},
	}
	switch typ {
	case "cron":
		if in.ColumnID != nil || in.DelaySec != nil {
			return badRequest("A cron schedule takes no column and no delay")
		}
		if in.Prompt == nil || strings.TrimSpace(*in.Prompt) == "" {
			return badRequest("Task is required")
		}
		if in.Cron == nil || strings.TrimSpace(*in.Cron) == "" {
			return badRequest("Cron is required")
		}
		prompt := strings.TrimSpace(*in.Prompt)
		if len(prompt) > 20000 {
			return badRequest("Task is too long")
		}
		cronExpr := strings.TrimSpace(*in.Cron)
		if len(cronExpr) > 120 {
			return badRequest("Cron is too long")
		}
		next, err := scheduleNextCron(cronExpr)
		if err != nil {
			return err
		}
		sc.Prompt = prompt
		sc.Cron = &cronExpr
		sc.NextRunAt = &next
	case "status":
		if in.Cron != nil {
			return badRequest("Only a cron schedule takes a cron")
		}
		if in.ColumnID == nil {
			return badRequest("Column is required")
		}
		if err := s.checkScheduleColumn(r, p, *in.ColumnID); err != nil {
			return err
		}
		sc.ColumnID = in.ColumnID
		if in.Prompt != nil {
			prompt := strings.TrimSpace(*in.Prompt)
			if len(prompt) > 20000 {
				return badRequest("Task is too long")
			}
			sc.Prompt = prompt
		}
		if in.DelaySec != nil {
			if *in.DelaySec < 0 || *in.DelaySec > 86400 {
				return badRequest("Invalid delay")
			}
			sc.DelaySec = *in.DelaySec
		}
	}
	if err := s.Store.CreateSchedule(r.Context(), &sc); err != nil {
		return err
	}
	schedules, _ := s.Store.Schedules(r.Context(), p.ID, 0)
	for _, created := range schedules {
		if created.ID == sc.ID {
			return s.created(w, s.scheduleResponse(r, created))
		}
	}
	return s.created(w, s.scheduleResponse(r, sc))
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
	sc, p, err := s.resolveSchedule(r)
	if err != nil {
		return err
	}
	supported := (sc.Type == "cron" || sc.Type == "status") && len(sc.Options) == 0
	if !supported {
		return statusErr(http.StatusConflict, "This schedule was set up with Cloud or Pro and does not run here; it can only be deleted")
	}
	var in struct {
		Name     *string        `json:"name"`
		Prompt   *string        `json:"prompt"`
		Type     *string        `json:"type"`
		Cron     *string        `json:"cron"`
		Status   *string        `json:"status"`
		ColumnID *int           `json:"columnId"`
		DelaySec *int           `json:"delaySec"`
		Options  map[string]any `json:"options"`
		AgentID  *int           `json:"agentId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Type != nil && *in.Type != sc.Type {
		return badRequest("Schedule type cannot change")
	}
	if in.Options != nil {
		if scheduleHasOptions(in.Options) {
			return badRequest("This instance takes no schedule options")
		}
		sc.Options = map[string]any{}
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if name == "" {
			return badRequest("Name is required")
		}
		if len(name) > 120 {
			return badRequest("Name is too long")
		}
		sc.Name = name
	}
	wasPaused := sc.Status == "paused"
	if in.Status != nil {
		status := strings.TrimSpace(*in.Status)
		if !scheduleStatusValid(status) {
			return badRequest("Invalid schedule status")
		}
		sc.Status = status
	}
	if in.AgentID != nil {
		_, team, err := s.scheduleProject(r)
		if err != nil {
			return err
		}
		if _, err := s.scheduleAgent(r, p, team, *in.AgentID); err != nil {
			return err
		}
		sc.AgentID = *in.AgentID
	}
	// Apply trigger fields for the schedule's fixed type.
	switch sc.Type {
	case "cron":
		if in.ColumnID != nil || in.DelaySec != nil {
			return badRequest("A cron schedule takes no column and no delay")
		}
		if in.Prompt != nil {
			prompt := strings.TrimSpace(*in.Prompt)
			if prompt == "" {
				return badRequest("Task is required")
			}
			if len(prompt) > 20000 {
				return badRequest("Task is too long")
			}
			sc.Prompt = prompt
		}
		if in.Cron != nil {
			cronExpr := strings.TrimSpace(*in.Cron)
			if cronExpr == "" {
				return badRequest("Cron is required")
			}
			if len(cronExpr) > 120 {
				return badRequest("Cron is too long")
			}
			next, err := scheduleNextCron(cronExpr)
			if err != nil {
				return err
			}
			sc.Cron = &cronExpr
			sc.NextRunAt = &next
		}
	case "status":
		if in.Cron != nil {
			return badRequest("Only a cron schedule takes a cron")
		}
		if in.Prompt != nil {
			prompt := strings.TrimSpace(*in.Prompt)
			if len(prompt) > 20000 {
				return badRequest("Task is too long")
			}
			sc.Prompt = prompt
		}
		if in.ColumnID != nil {
			if err := s.checkScheduleColumn(r, p, *in.ColumnID); err != nil {
				return err
			}
			sc.ColumnID = in.ColumnID
		}
		if in.DelaySec != nil {
			if *in.DelaySec < 0 || *in.DelaySec > 86400 {
				return badRequest("Invalid delay")
			}
			sc.DelaySec = *in.DelaySec
		}
	}
	// Recompute the next run when a paused cron schedule is resumed, unless the
	// patch already set a cron and its next run.
	if wasPaused && sc.Status == "active" && sc.Type == "cron" && in.Cron == nil && sc.Cron != nil {
		next, err := scheduleNextCron(*sc.Cron)
		if err != nil {
			return err
		}
		sc.NextRunAt = &next
	}
	if s.scheduleNameTaken(r, sc.ProjectID, sc.AgentID, sc.Name, sc.ID) {
		return statusErr(http.StatusConflict, "A schedule for this agent with this name already exists.")
	}
	if err := s.Store.UpdateSchedule(r.Context(), sc); err != nil {
		return err
	}
	schedules, _ := s.Store.Schedules(r.Context(), sc.ProjectID, 0)
	for _, updated := range schedules {
		if updated.ID == sc.ID {
			return s.ok(w, s.scheduleResponse(r, updated))
		}
	}
	return s.ok(w, s.scheduleResponse(r, *sc))
}

func (s *Server) deleteSchedule(w http.ResponseWriter, r *http.Request) error {
	sc, _, err := s.resolveSchedule(r)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteSchedule(r.Context(), sc.ID); err != nil {
		return err
	}
	writeJSON(w, http.StatusNoContent, nil)
	return nil
}

func (s *Server) runScheduleNow(w http.ResponseWriter, r *http.Request) error {
	sc, p, err := s.resolveSchedule(r)
	if err != nil {
		return err
	}
	if sc.Type != "cron" {
		return badRequest("Only a cron schedule runs on demand")
	}
	u, _ := s.requireUser(r)
	run := &store.AgentRun{AgentID: sc.AgentID, ProjectID: p.ID, ScheduleID: &sc.ID, Trigger: "schedule",
		Prompt: sc.Prompt, RequestedBy: &u.ID}
	if err := s.Store.EnqueueRun(r.Context(), run); err != nil {
		return err
	}
	_ = s.Store.MarkScheduleRun(r.Context(), sc.ID, sc.NextRunAt)
	writeJSON(w, http.StatusAccepted, map[string]any{"runId": run.ID})
	return nil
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
	sc, _, err := s.resolveSchedule(r)
	if err != nil {
		return err
	}
	id, err := pathInt(r, "runId")
	if err != nil {
		return err
	}
	n, err := s.Store.CancelScheduleRun(r.Context(), sc.ID, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return notFound("Pending run not found")
	}
	return s.ok(w, map[string]any{"canceled": n})
}

func (s *Server) scheduleRuns(w http.ResponseWriter, r *http.Request) error {
	sc, _, err := s.resolveSchedule(r)
	if err != nil {
		return err
	}
	runs, err := s.Store.ScheduleRuns(r.Context(), sc.ID, 50)
	if err != nil {
		return err
	}
	out := make([]map[string]any, 0, len(runs))
	for _, run := range runs {
		out = append(out, s.scheduleRunResponse(r, run))
	}
	return s.ok(w, out)
}

func (s *Server) scheduleRunResponse(r *http.Request, run store.AgentRun) map[string]any {
	status := run.Status
	executionState := status
	switch status {
	case "queued":
		status = "pending"
		executionState = "queued"
	case "running":
		status = "pending"
		executionState = "running"
	case "completed", "succeeded", "success":
		status = "success"
		executionState = "success"
	case "canceled", "cancelled":
		status = "canceled"
		executionState = "canceled"
	}
	kind := "internal"
	if a, err := s.Store.AgentByID(r.Context(), run.AgentID); err == nil {
		kind = a.Kind
	}
	resp := map[string]any{
		"kind":           kind,
		"id":             run.ID,
		"status":         status,
		"executionState": executionState,
		"trigger":        run.Trigger,
		"prompt":         run.Prompt,
		"attempts":       run.Attempts,
		"lastError":      run.LastError,
		"output":         run.Output,
		"scheduledFor":   nil,
		"startedAt":      run.StartedAt,
		"receivedAt":     nil,
		"finishedAt":     run.FinishedAt,
		"createdAt":      run.CreatedAt,
	}
	if run.InputTokens != nil || run.OutputTokens != nil {
		in, out := 0, 0
		if run.InputTokens != nil {
			in = *run.InputTokens
		}
		if run.OutputTokens != nil {
			out = *run.OutputTokens
		}
		resp["contextTokens"] = in + out
	}
	return resp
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
