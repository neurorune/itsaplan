package store

import "time"

// User is a person or an AI agent identity.
type User struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	EmailVerified   bool       `json:"emailVerified"`
	Image           *string    `json:"image,omitempty"`
	Username        *string    `json:"username,omitempty"`
	DisplayUsername *string    `json:"displayUsername,omitempty"`
	Role            string     `json:"role"`
	Active          bool       `json:"active"`
	IsAgent         bool       `json:"isAgent"`
	PasswordHash    *string    `json:"-"`
	LastSeenAt      *time.Time `json:"lastSeenAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

// Workspace is the top-level tenant.
type Workspace struct {
	ID                    int       `json:"id"`
	Name                  string    `json:"name"`
	Slug                  string    `json:"slug"`
	Color                 string    `json:"color"`
	TeamCreation          string    `json:"teamCreation"`
	MaxConcurrentRuns     int       `json:"maxConcurrentRuns"`
	SharingEnabled        bool      `json:"sharingEnabled"`
	SharingTeamsOnly      bool      `json:"sharingTeamsOnly"`
	JoinRequestResponders string    `json:"joinRequestResponders"`
	Inherited             bool      `json:"inherited"`
	CreatedAt             time.Time `json:"createdAt"`
}

type Team struct {
	ID          int       `json:"id"`
	WorkspaceID int       `json:"workspaceId"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	MCPEnabled  bool      `json:"mcpEnabled"`
	CreatedAt   time.Time `json:"createdAt"`
}

type Project struct {
	ID                      int        `json:"id"`
	TeamID                  int        `json:"teamId"`
	Key                     string     `json:"key"`
	Name                    string     `json:"name"`
	Description             string     `json:"description"`
	Icon                    *string    `json:"icon,omitempty"`
	Color                   string     `json:"color"`
	NextSequence            int        `json:"nextSequence"`
	MCPEnabled              bool       `json:"mcpEnabled"`
	InitiativesEnabled      bool       `json:"initiativesEnabled"`
	DashboardsEnabled       bool       `json:"dashboardsEnabled"`
	DocumentsEnabled        bool       `json:"documentsEnabled"`
	NotesEnabled            bool       `json:"notesEnabled"`
	CyclesEnabled           bool       `json:"cyclesEnabled"`
	SubtasksEnabled         bool       `json:"subtasksEnabled"`
	ChecklistsEnabled       bool       `json:"checklistsEnabled"`
	IssueStatsEnabled       bool       `json:"issueStatsEnabled"`
	PointsEstimateEnabled   bool       `json:"pointsEstimateEnabled"`
	TimeEstimateEnabled     bool       `json:"timeEstimateEnabled"`
	TimeLoggingEnabled      bool       `json:"timeLoggingEnabled"`
	RequireClosedChecklists bool       `json:"requireClosedChecklists"`
	ArchivedAt              *time.Time `json:"archivedAt,omitempty"`
	CreatedAt               time.Time  `json:"createdAt"`
}

type ProjectColumn struct {
	ID               int     `json:"id"`
	ProjectID        int     `json:"projectId"`
	Name             string  `json:"name"`
	StateType        string  `json:"stateType"`
	Color            string  `json:"color"`
	Position         int     `json:"position"`
	WIPLimit         *int    `json:"wipLimit,omitempty"`
	WIPMode          string  `json:"wipMode"`
	AutoAssignUserID *string `json:"autoAssignUserId,omitempty"`
}

type Issue struct {
	ID              int        `json:"id"`
	ProjectID       int        `json:"projectId"`
	SequenceNumber  int        `json:"sequenceNumber"`
	TypeID          *int       `json:"typeId,omitempty"`
	InitiativeID    *int       `json:"initiativeId,omitempty"`
	CycleID         *int       `json:"cycleId,omitempty"`
	ColumnID        int        `json:"columnId"`
	ParentID        *int       `json:"parentId,omitempty"`
	AssigneeUserID  *string    `json:"assigneeUserId,omitempty"`
	DelegateUserID  *string    `json:"delegateUserId,omitempty"`
	CreatedByUserID *string    `json:"createdByUserId,omitempty"`
	Title           string     `json:"title"`
	Description     string     `json:"description"`
	Priority        *string    `json:"priority,omitempty"`
	EstimatePoints  *float64   `json:"estimatePoints,omitempty"`
	EstimateMinutes *int       `json:"estimateMinutes,omitempty"`
	StartDate       *time.Time `json:"startDate,omitempty"`
	DueDate         *time.Time `json:"dueDate,omitempty"`
	Position        float64    `json:"position"`
	ArchivedAt      *time.Time `json:"archivedAt,omitempty"`
	ShareToken      *string    `json:"shareToken,omitempty"`
	ShareExtended   bool       `json:"shareExtended"`
	ShareExpiresAt  *time.Time `json:"shareExpiresAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

type IssueWithMeta struct {
	Issue
	Key          string  `json:"key"`
	ProjectKey   string  `json:"projectKey"`
	ProjectName  string  `json:"projectName"`
	AssigneeName *string `json:"assigneeName,omitempty"`
	ColumnName   string  `json:"columnName"`
	StateType    string  `json:"stateType"`
	LabelIDs     []int   `json:"labelIds"`
	Labels       []Label `json:"labels"`
	SubtaskCount int     `json:"subtaskCount"`
	DoneSubtasks int     `json:"doneSubtasks"`
	CommentCount int     `json:"commentCount"`
}

type IssueType struct {
	ID        int    `json:"id"`
	ProjectID int    `json:"projectId"`
	Name      string `json:"name"`
	Icon      string `json:"icon"`
	Color     string `json:"color"`
	IsDefault bool   `json:"isDefault"`
	Position  int    `json:"position"`
}

type Label struct {
	ID        int    `json:"id"`
	ProjectID int    `json:"projectId"`
	GroupID   *int   `json:"groupId,omitempty"`
	Name      string `json:"name"`
	Color     string `json:"color"`
}

type LabelGroup struct {
	ID        int    `json:"id"`
	ProjectID int    `json:"projectId"`
	Name      string `json:"name"`
	Color     string `json:"color"`
}

type Cycle struct {
	ID          int        `json:"id"`
	ProjectID   int        `json:"projectId"`
	TeamID      *int       `json:"teamId"`
	Name        string     `json:"name"`
	Goal        string     `json:"goal"`
	StartDate   time.Time  `json:"startDate"`
	EndDate     time.Time  `json:"endDate"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	Total       int        `json:"total"`
	Completed   int        `json:"completed"`
}

type Initiative struct {
	ID          int        `json:"id"`
	ProjectID   int        `json:"projectId"`
	TeamID      *int       `json:"teamId,omitempty"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	OwnerUserID *string    `json:"ownerUserId,omitempty"`
	Priority    *string    `json:"priority,omitempty"`
	StartDate   *time.Time `json:"startDate,omitempty"`
	TargetDate  *time.Time `json:"targetDate,omitempty"`
	Position    float64    `json:"position"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	Total       int        `json:"total"`
	Completed   int        `json:"completed"`
}

type Activity struct {
	ID           int            `json:"id"`
	IssueID      *int           `json:"issueId,omitempty"`
	InitiativeID *int           `json:"initiativeId,omitempty"`
	Kind         string         `json:"kind"`
	ReplyToID    *int           `json:"replyToId,omitempty"`
	ActorUserID  *string        `json:"actorUserId,omitempty"`
	ActorName    *string        `json:"actorName,omitempty"`
	ActorSource  string         `json:"actorSource"`
	Body         *string        `json:"body,omitempty"`
	Action       *string        `json:"action,omitempty"`
	Payload      map[string]any `json:"payload"`
	EditedAt     *time.Time     `json:"editedAt,omitempty"`
	CreatedAt    time.Time      `json:"createdAt"`
}

type Checklist struct {
	ID       int             `json:"id"`
	Title    string          `json:"title"`
	Position float64         `json:"position"`
	Items    []ChecklistItem `json:"items"`
}

// ChecklistItem is one checkbox line. The database column is still named
// "title"; the wire contract upstream calls it "content". Title stays on the
// payload for the bundled web UI.
type ChecklistItem struct {
	ID       int     `json:"id"`
	Content  string  `json:"content"`
	Title    string  `json:"title,omitempty"`
	Done     bool    `json:"done"`
	Position float64 `json:"position"`
}

// Attachment is the upstream attachment DTO. "id" is the public UUID the raw
// and replace routes address, and "url" is the no-auth download link.
// PublicID is kept for the bundled web UI.
type Attachment struct {
	ID           int       `json:"-"`
	PublicID     string    `json:"publicId"`
	URLID        string    `json:"id"`
	IssueID      int       `json:"issueId"`
	Filename     string    `json:"filename"`
	ContentType  string    `json:"contentType"`
	SizeBytes    int64     `json:"sizeBytes"`
	CreatedAt    time.Time `json:"createdAt"`
	URL          string    `json:"url"`
	CommentCount int       `json:"commentCount,omitempty"`
}

// SetURL records the download link and mirrors the public id into the
// upstream "id" field.
func (a *Attachment) SetURL(url string) {
	a.URL = url
	a.URLID = a.PublicID
}

type Document struct {
	ID                   int            `json:"id"`
	WorkspaceID          int            `json:"workspaceId"`
	TeamID               *int           `json:"teamId"`
	ProjectID            int            `json:"projectId"`
	ParentID             *int           `json:"parentId,omitempty"`
	Title                string         `json:"title"`
	Content              string         `json:"content"`
	ContentJSON          map[string]any `json:"contentJson"`
	Icon                 *string        `json:"icon,omitempty"`
	Cover                *string        `json:"cover"`
	CoverPosition        int            `json:"coverPosition"`
	Metadata             map[string]any `json:"metadata"`
	FullWidth            bool           `json:"fullWidth"`
	IsPrivate            bool           `json:"isPrivate"`
	IsLocked             bool           `json:"isLocked"`
	IsPinned             bool           `json:"isPinned"`
	PinPosition          *float64       `json:"pinPosition"`
	ArchivedAt           *time.Time     `json:"archivedAt,omitempty"`
	Position             float64        `json:"position"`
	Version              int            `json:"version"`
	OwnerUserID          *string        `json:"ownerUserId,omitempty"`
	CreatedByUserID      *string        `json:"createdByUserId,omitempty"`
	UpdatedByUserID      *string        `json:"updatedByUserId,omitempty"`
	ShareToken           *string        `json:"shareToken,omitempty"`
	ShareExpiresAt       *time.Time     `json:"shareExpiresAt,omitempty"`
	ShareIncludeChildren bool           `json:"shareIncludeChildren"`
	ShareIncludeIssues   bool           `json:"shareIncludeIssues"`
	Visibility           string         `json:"visibility"`
	MemberIDs            []string       `json:"memberIds"`
	IsFavorite           bool           `json:"isFavorite"`
	HasSubpages          bool           `json:"hasSubpages"`
	AccessFromParent     bool           `json:"accessFromParent"`
	CreatedAt            time.Time      `json:"createdAt"`
	UpdatedAt            time.Time      `json:"updatedAt"`
}

// IssueDocumentShare is a shared document whose public link shows an issue.
type IssueDocumentShare struct {
	DocumentID int        `json:"documentId"`
	Title      string     `json:"title"`
	ExpiresAt  *time.Time `json:"expiresAt"`
}

type DocumentComment struct {
	ID              string     `json:"id"`
	DocumentID      int        `json:"documentId"`
	DocumentVersion int        `json:"documentVersion"`
	ParentID        *string    `json:"parentId"`
	AuthorID        *string    `json:"authorId"`
	AuthorName      *string    `json:"authorName"`
	AuthorImage     *string    `json:"authorImage,omitempty"`
	Body            string     `json:"body"`
	Quote           string     `json:"quote"`
	From            *int       `json:"from"`
	To              *int       `json:"to"`
	Orphaned        bool       `json:"orphaned"`
	ResolvedAt      *time.Time `json:"resolvedAt"`
	ResolvedByName  *string    `json:"resolvedByName"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

type NoteBoard struct {
	ID              int            `json:"id"`
	ProjectID       int            `json:"projectId"`
	OwnerUserID     *string        `json:"ownerUserId"`
	CreatedByUserID *string        `json:"createdByUserId"`
	Visibility      string         `json:"visibility"`
	MemberIDs       []string       `json:"memberIds"`
	Name            string         `json:"name"`
	Canvas          map[string]any `json:"canvas"`
	CreatedAt       time.Time      `json:"createdAt"`
	UpdatedAt       time.Time      `json:"updatedAt"`
}

// DocumentAsset is a file embedded in a Docs page.
type DocumentAsset struct {
	ID               int       `json:"-"`
	PublicID         string    `json:"id"`
	DocumentID       int       `json:"-"`
	Filename         string    `json:"filename"`
	ContentType      string    `json:"contentType"`
	SizeBytes        int64     `json:"sizeBytes"`
	UploadedByUserID *string   `json:"uploadedByUserId"`
	CreatedAt        time.Time `json:"createdAt"`
	URL              string    `json:"url"`
	EmbedURL         string    `json:"embedUrl"`
	StorageKey       string    `json:"-"`
}

type View struct {
	ID             int            `json:"id"`
	ProjectID      int            `json:"projectId"`
	Name           string         `json:"name"`
	Icon           *string        `json:"icon,omitempty"`
	Filters        map[string]any `json:"filters"`
	Display        map[string]any `json:"display"`
	Position       float64        `json:"position"`
	IsPrivate      bool           `json:"isPrivate"`
	OwnerUserID    *string        `json:"ownerUserId,omitempty"`
	ShareToken     *string        `json:"shareToken,omitempty"`
	ShareExtended  bool           `json:"shareExtended"`
	ShareExpiresAt *time.Time     `json:"shareExpiresAt,omitempty"`
	CreatedAt      time.Time      `json:"createdAt"`
}

type Notification struct {
	ID          int        `json:"id"`
	UserID      string     `json:"userId"`
	ProjectID   *int       `json:"projectId,omitempty"`
	IssueID     *int       `json:"issueId,omitempty"`
	Type        string     `json:"type"`
	ActorUserID *string    `json:"actorUserId,omitempty"`
	ActorName   *string    `json:"actorName,omitempty"`
	IssueTitle  *string    `json:"issueTitle,omitempty"`
	IssueKey    *string    `json:"issueKey,omitempty"`
	ProjectName *string    `json:"projectName,omitempty"`
	ProjectKey  *string    `json:"projectKey,omitempty"`
	ReadAt      *time.Time `json:"readAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
}

type Webhook struct {
	ID                  int       `json:"id"`
	ProjectID           int       `json:"projectId"`
	URL                 string    `json:"url"`
	Secret              string    `json:"-"`
	Events              []string  `json:"events"`
	IsActive            bool      `json:"isActive"`
	ConsecutiveFailures int       `json:"consecutiveFailures"`
	CreatedAt           time.Time `json:"createdAt"`
}

type Agent struct {
	ID               int        `json:"id"`
	TeamID           int        `json:"teamId"`
	UserID           string     `json:"userId"`
	Username         string     `json:"username"`
	Kind             string     `json:"kind"`
	Model            *string    `json:"model,omitempty"`
	Instructions     string     `json:"instructions"`
	Tools            []string   `json:"tools"`
	Temperature      *float64   `json:"temperature,omitempty"`
	MaxSteps         *int       `json:"maxSteps,omitempty"`
	RunTimeoutSec    *int       `json:"runTimeoutSec,omitempty"`
	TriggerOnMention bool       `json:"triggerOnMention"`
	TriggerOnAssign  bool       `json:"triggerOnAssign"`
	ChatEnabled      bool       `json:"chatEnabled"`
	DelegationDelay  int        `json:"delegationDelaySec"`
	OwnerUserID      *string    `json:"ownerUserId,omitempty"`
	RunnerScope      string     `json:"runnerScope"`
	RunnerToken      *string    `json:"-"`
	LastSeenAt       *time.Time `json:"lastSeenAt,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`
	Name             string     `json:"name"`
	Email            string     `json:"email"`
	Image            *string    `json:"image,omitempty"`
}

type AgentRun struct {
	ID                 int        `json:"id"`
	AgentID            int        `json:"agentId"`
	ProjectID          int        `json:"projectId"`
	IssueID            *int       `json:"issueId,omitempty"`
	ScheduleID         *int       `json:"scheduleId,omitempty"`
	RequestedBy        *string    `json:"requestedByUserId,omitempty"`
	ParentRunID        *int       `json:"parentRunId,omitempty"`
	RootRunID          *int       `json:"rootRunId,omitempty"`
	DocumentID         *int       `json:"documentId,omitempty"`
	Trigger            string     `json:"trigger"`
	Prompt             string     `json:"prompt"`
	ThreadID           string     `json:"threadId"`
	Status             string     `json:"status"`
	Attempts           int        `json:"attempts"`
	ClaimedBy          *string    `json:"claimedBy,omitempty"`
	LastError          *string    `json:"lastError,omitempty"`
	Output             *string    `json:"output,omitempty"`
	InputTokens        *int       `json:"inputTokens,omitempty"`
	OutputTokens       *int       `json:"outputTokens,omitempty"`
	StartedAt          *time.Time `json:"startedAt,omitempty"`
	FinishedAt         *time.Time `json:"finishedAt,omitempty"`
	CreatedAt          time.Time  `json:"createdAt"`
	AgentName          string     `json:"agentName,omitempty"`
	AgentUsername      string     `json:"agentUsername,omitempty"`
	AgentKind          string     `json:"-"`
	AgentImage         *string    `json:"-"`
	IssueKey           *string    `json:"issueKey,omitempty"`
	IssueTitle         *string    `json:"issueTitle,omitempty"`
	IssueSequence      *int       `json:"-"`
	ProjectKey         string     `json:"-"`
	TeamRef            string     `json:"-"`
	ScheduleName       *string    `json:"-"`
	DocumentTitle      *string    `json:"-"`
	StartedByUserID    *string    `json:"-"`
	NextAttemptAt      time.Time  `json:"-"`
	ExecutionStartedAt *time.Time `json:"-"`
	ScheduledFor       *time.Time `json:"-"`
}

type AgentSchedule struct {
	ID               int            `json:"id"`
	AgentID          int            `json:"agentId"`
	ProjectID        int            `json:"projectId"`
	AgentName        string         `json:"agentName"`
	AgentImage       *string        `json:"agentImage"`
	Name             string         `json:"name"`
	Prompt           string         `json:"prompt"`
	Type             string         `json:"type"`
	Cron             *string        `json:"cron"`
	Timezone         string         `json:"timezone"`
	Status           string         `json:"status"`
	NextRunAt        *time.Time     `json:"nextRunAt"`
	ColumnID         *int           `json:"columnId"`
	DelaySec         int            `json:"delaySec"`
	Options          map[string]any `json:"options"`
	LastRunAt        *time.Time     `json:"lastRunAt"`
	LastRunStatus    *string        `json:"lastRunStatus"`
	PendingRuns      int            `json:"pendingRuns"`
	CanTrigger       bool           `json:"canTrigger"`
	Supported        bool           `json:"supported"`
	CreatedAt        time.Time      `json:"createdAt"`
	UpdatedAt        time.Time      `json:"updatedAt"`
	AgentKind        string         `json:"-"`
	AgentRunnerScope string         `json:"-"`
	AgentOwnerUserID *string        `json:"-"`
}

type ChatThread struct {
	ID        string    `json:"id"`
	AgentID   int       `json:"agentId"`
	UserID    string    `json:"userId"`
	Title     *string   `json:"title,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type ChatMessage struct {
	ID        int       `json:"id"`
	ThreadID  string    `json:"threadId"`
	AgentID   int       `json:"agentId"`
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type APIKey struct {
	ID         string     `json:"id"`
	UserID     string     `json:"userId"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
	CreatedAt  time.Time  `json:"createdAt"`
}

type CustomField struct {
	ID          int                 `json:"id"`
	ProjectID   int                 `json:"projectId"`
	IssueTypeID *int                `json:"issueTypeId,omitempty"`
	Name        string              `json:"name"`
	FieldType   string              `json:"fieldType"`
	ShowInBody  bool                `json:"showInBody"`
	Position    int                 `json:"position"`
	Options     []CustomFieldOption `json:"options,omitempty"`
}

type CustomFieldOption struct {
	ID    int    `json:"id"`
	Value string `json:"value"`
	Color string `json:"color"`
}

type Dashboard struct {
	ID        int              `json:"id"`
	ProjectID int              `json:"projectId"`
	Name      string           `json:"name"`
	Icon      *string          `json:"icon,omitempty"`
	Layout    []map[string]any `json:"layout"`
	Position  float64          `json:"position"`
	CreatedAt time.Time        `json:"createdAt"`
}
