package store

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/neurorune/itsaplan/internal/migrations"
	"github.com/neurorune/itsaplan/internal/security"
)

// openTestStore connects to TEST_DATABASE_URL, applies migrations and returns a
// store. The test is skipped when the variable is unset so `go test ./...`
// stays runnable without a database.
func openTestStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := New(ctx, url, 4)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := migrations.Apply(ctx, st.Pool); err != nil {
		st.Close()
		t.Fatalf("migrate: %v", err)
	}
	return st
}

func TestEndToEndIssueLifecycle(t *testing.T) {
	st := openTestStore(t)
	defer st.Close()
	ctx := context.Background()
	suffix := time.Now().UnixNano()

	user := &User{
		ID:           security.NewID(),
		Name:         "Test User",
		Email:        fmt.Sprintf("test-%d@example.com", suffix),
		Username:     strptr(fmt.Sprintf("test%d", suffix)),
		PasswordHash: strptr("x"),
		Role:         "user",
		Active:       true,
	}
	if err := st.CreateUser(ctx, user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	ws := &Workspace{Name: "Test Workspace", Slug: fmt.Sprintf("ws-%d", suffix)}
	if err := st.CreateWorkspace(ctx, ws); err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if err := st.AddWorkspaceManager(ctx, ws.ID, user.ID, "owner"); err != nil {
		t.Fatalf("add manager: %v", err)
	}
	team := &Team{WorkspaceID: ws.ID, Name: "Engineering", Slug: fmt.Sprintf("eng-%d", suffix)}
	if err := st.CreateTeam(ctx, team, user.ID); err != nil {
		t.Fatalf("create team: %v", err)
	}
	project := &Project{TeamID: team.ID, Key: fmt.Sprintf("T%d", suffix%100000), Name: "Test Project"}
	if err := st.CreateProject(ctx, project, user.ID); err != nil {
		t.Fatalf("create project: %v", err)
	}

	found, err := st.ProjectByKey(ctx, ws.ID, project.Key)
	if err != nil {
		t.Fatalf("project by key: %v", err)
	}
	if found.ID != project.ID {
		t.Fatalf("project lookup got %d want %d", found.ID, project.ID)
	}

	cols, err := st.Columns(ctx, project.ID)
	if err != nil || len(cols) == 0 {
		t.Fatalf("columns: %v (%d)", err, len(cols))
	}

	issue := &Issue{
		ProjectID: project.ID,
		Title:     "A real issue",
		Priority:  strptr("high"),
	}
	if err := st.CreateIssue(ctx, issue, cols[0].ID, user.ID); err != nil {
		t.Fatalf("create issue: %v", err)
	}
	if issue.SequenceNumber == 0 {
		t.Fatalf("issue sequence not assigned: %+v", issue)
	}

	loaded, err := st.IssueByNumber(ctx, project.ID, issue.SequenceNumber)
	if err != nil {
		t.Fatalf("issue by number: %v", err)
	}
	if loaded.Title != issue.Title {
		t.Fatalf("title mismatch: %q", loaded.Title)
	}

	comment, err := st.AddComment(ctx, &issue.ID, nil, user, "Looks good", nil)
	if err != nil {
		t.Fatalf("add comment: %v", err)
	}
	if comment.Body == nil || *comment.Body != "Looks good" {
		t.Fatalf("comment body mismatch")
	}

	feed, err := st.IssueFeed(ctx, issue.ID, 10)
	if err != nil || len(feed) == 0 {
		t.Fatalf("issue feed: %v (%d)", err, len(feed))
	}

	if err := st.CreateNotification(ctx, user.ID, &project.ID, &issue.ID, "issue.commented", user); err != nil {
		t.Fatalf("create notification: %v", err)
	}
	unread, err := st.UnreadNotificationCount(ctx, user.ID)
	if err != nil || unread != 1 {
		t.Fatalf("unread count: %v (%d)", err, unread)
	}
}

func strptr(s string) *string { return &s }
