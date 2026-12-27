package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/circuit/testkit"
)

const quotaFixtureTime = "2027-01-16T01:00:00.000000000Z"

const quotaFixtureRows = `WITH RECURSIVE fixture(n) AS (
	VALUES (1) UNION ALL SELECT n + 1 FROM fixture WHERE n < ?
) `

func openQuotaDemo(t *testing.T) (ordinary, demo *Store) {
	t.Helper()
	ordinary = open(t)
	execQuotaFixture(t, ordinary, `CREATE TABLE demo_generation (id INTEGER PRIMARY KEY, value TEXT NOT NULL)`)
	execQuotaFixture(t, ordinary, `INSERT INTO demo_generation VALUES (1, ?)`, strings.Repeat("a", 32))
	demo, err := ordinary.ForDemo(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return ordinary, demo
}

func execQuotaFixture(t *testing.T, s *Store, query string, args ...any) {
	t.Helper()
	if _, err := s.db.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func checkQuotaRows(t *testing.T, s *Store, quota demoQuota, want int) {
	t.Helper()
	var count int
	if err := s.db.QueryRowContext(t.Context(), quota.count).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != want {
		t.Fatalf("%s = %d, want %d", quota.count, count, want)
	}
}

func quotaMember(t *testing.T) context.Context {
	t.Helper()
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}
	return member.Context(t.Context())
}

func quotaAdmin(t *testing.T) context.Context {
	t.Helper()
	admin := testkit.Identity{Email: "admin@example.invalid", Roles: []string{"admin"}}
	return admin.Context(t.Context())
}

func createQuotaRequest(t *testing.T, s *Store, ctx context.Context, status string) string {
	t.Helper()
	grant, err := s.Records().Create(ctx, Requests)
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.AddRequest(ctx, grant, "Member", Submission{
		Title: "Trolley", Body: "The wheel is loose.", Category: "maintenance",
	})
	if err != nil {
		t.Fatal(err)
	}
	execQuotaFixture(t, s, `UPDATE requests SET status = ?, updated_at = ? WHERE id = ?`, status, quotaFixtureTime, result.ID)
	return result.ID
}

func TestDemoRequestQuotaPreservesRetries(t *testing.T) {
	ordinary, demo := openQuotaDemo(t)
	execQuotaFixture(t, demo, quotaFixtureRows+`INSERT INTO requests
		(id, author_email, author_name, title, body, category, resource, created_at, updated_at)
		SELECT printf('fixture-%d', n), 'member@example.invalid', 'Member', 'Fixture', 'Fixture description', 'maintenance', '', ?, ? FROM fixture`,
		demoRequests.limit-1, quotaFixtureTime, quotaFixtureTime)
	ctx := quotaMember(t)
	grant, err := demo.Records().Create(ctx, Requests)
	if err != nil {
		t.Fatal(err)
	}
	in := Submission{Attempt: "first", Title: "Trolley", Body: "The wheel is loose.", Category: "maintenance"}
	if _, err := demo.AddRequest(ctx, grant, strings.Repeat("A", demoNameBytes+1), in); !errors.Is(err, ErrDemoMetadata) {
		t.Fatalf("oversized author name returned %v, want ErrDemoMetadata", err)
	}
	first, err := demo.AddRequest(ctx, grant, "Member", in)
	if err != nil || !first.Created || first.ID == "" {
		t.Fatalf("submission at the last available slot = %+v, %v", first, err)
	}
	if got, err := demo.AddRequest(ctx, grant, "Member", in); err != nil || got.ID != first.ID || got.Created {
		t.Fatalf("replay at the limit = %+v, %v, want original request %q", got, err, first.ID)
	}
	in.Body = "The wheel is missing."
	if _, err := demo.AddRequest(ctx, grant, "Member", in); !errors.Is(err, ErrAttemptChanged) {
		t.Fatalf("changed replay returned %v, want ErrAttemptChanged", err)
	}
	in.Attempt = "second"
	if _, err := demo.AddRequest(ctx, grant, "Member", in); !errors.Is(err, ErrDemoFull) {
		t.Fatalf("new submission returned %v, want ErrDemoFull", err)
	}
	checkQuotaRows(t, demo, demoRequests, demoRequests.limit)
	if got, err := ordinary.AddRequest(ctx, grant, "Member", in); err != nil || !got.Created {
		t.Fatalf("ordinary submission = %+v, %v, want a new request", got, err)
	}
}

func TestDemoCommentQuotaPreservesRetriesAndActivity(t *testing.T) {
	testkit.SkipInMutationRun(t)
	_, demo := openQuotaDemo(t)
	ctx := quotaMember(t)
	request := createQuotaRequest(t, demo, ctx, Submitted)
	removed := createQuotaRequest(t, demo, ctx, Submitted)
	stale, err := demo.Records().CreateUnder(ctx, Comments, removed)
	if err != nil {
		t.Fatal(err)
	}
	execQuotaFixture(t, demo, `DELETE FROM requests WHERE id = ?`, removed)
	execQuotaFixture(t, demo, quotaFixtureRows+`INSERT INTO comments (id, request_id, author_name, body, created_at)
		SELECT printf('fixture-%d', n), ?, 'Member', 'Fixture comment', ? FROM fixture`, demoComments.limit-1, request, quotaFixtureTime)
	grant, err := demo.Records().CreateUnder(ctx, Comments, request)
	if err != nil {
		t.Fatal(err)
	}
	first := time.Date(2027, time.January, 16, 2, 0, 0, 0, time.UTC)
	demo.WithClock(func() time.Time { return first })
	id, err := demo.AddCommentOnce(ctx, grant, "Member", "Ready\nnow.", "first")
	if err != nil || id == "" {
		t.Fatalf("comment at the last available slot = %q, %v", id, err)
	}
	demo.WithClock(func() time.Time { return first.Add(time.Minute) })
	if got, err := demo.AddCommentOnce(ctx, grant, "Member", " Ready\r\nnow. ", "first"); err != nil || got != id {
		t.Fatalf("replay at the limit = %q, %v, want original comment %q", got, err, id)
	}
	if _, err := demo.AddCommentOnce(ctx, grant, "Member", "Still waiting.", "first"); !errors.Is(err, ErrAttemptChanged) {
		t.Fatalf("changed replay returned %v, want ErrAttemptChanged", err)
	}
	if _, err := demo.AddCommentOnce(ctx, grant, "Member", "Still waiting.", "second"); !errors.Is(err, ErrDemoFull) {
		t.Fatalf("new keyed comment returned %v, want ErrDemoFull", err)
	}
	if err := demo.AddComment(ctx, grant, "Member", "Still waiting."); !errors.Is(err, ErrDemoFull) {
		t.Fatalf("new unkeyed comment returned %v, want ErrDemoFull", err)
	}
	if err := demo.AddComment(ctx, stale, "Member", "Still waiting."); !errors.Is(err, ownership.ErrNotFound) {
		t.Fatalf("comment on a removed request returned %v, want ErrNotFound", err)
	}
	checkQuotaRows(t, demo, demoComments, demoComments.limit)
	var updated string
	if err := demo.db.QueryRowContext(ctx, `SELECT updated_at FROM requests WHERE id = ?`, request).Scan(&updated); err != nil {
		t.Fatal(err)
	}
	if updated != stampTime(first) {
		t.Fatalf("request activity = %s, want %s", updated, stampTime(first))
	}
}

func TestDemoPrivateNoteQuota(t *testing.T) {
	_, demo := openQuotaDemo(t)
	request := createQuotaRequest(t, demo, quotaMember(t), Submitted)
	execQuotaFixture(t, demo, quotaFixtureRows+`INSERT INTO internal_notes (id, request_id, author_name, body, created_at)
		SELECT printf('fixture-%d', n), ?, 'Admin', 'Fixture note', ? FROM fixture`, demoNotes.limit-1, request, quotaFixtureTime)
	ctx := quotaAdmin(t)
	grant, err := demo.Records().CreateUnder(ctx, Notes, request)
	if err != nil {
		t.Fatal(err)
	}
	if err := demo.AddNote(ctx, grant, "Admin", "The last note."); err != nil {
		t.Fatal(err)
	}
	if err := demo.AddNote(ctx, grant, "Admin", "More notes."); !errors.Is(err, ErrDemoFull) {
		t.Fatalf("new private note returned %v, want ErrDemoFull", err)
	}
	checkQuotaRows(t, demo, demoNotes, demoNotes.limit)
}

func TestDemoStatusQuotaLeavesRequestsUnchanged(t *testing.T) {
	_, demo := openQuotaDemo(t)
	member, admin := quotaMember(t), quotaAdmin(t)
	active := createQuotaRequest(t, demo, member, Submitted)
	resolved := createQuotaRequest(t, demo, member, Resolved)
	execQuotaFixture(t, demo, quotaFixtureRows+`INSERT INTO status_changes (id, request_id, author_name, status, created_at)
		SELECT printf('fixture-%d', n), ?, 'Admin', 'in_progress', ? FROM fixture`, demoChanges.limit-1, active, quotaFixtureTime)
	progress, err := demo.Records().Check(admin, Requests, active, ownership.Edit)
	if err != nil {
		t.Fatal(err)
	}
	confirm, err := demo.Records().Check(member, Requests, resolved, ownership.EditOwn)
	if err != nil {
		t.Fatal(err)
	}
	first := time.Date(2027, time.January, 16, 2, 0, 0, 0, time.UTC)
	demo.WithClock(func() time.Time { return first })
	if got, err := demo.Progress(admin, progress, "Admin", InProgress); err != nil || got.Status != InProgress {
		t.Fatalf("last status change = %+v, %v", got, err)
	}
	demo.WithClock(func() time.Time { return first.Add(time.Minute) })
	if _, err := demo.Progress(admin, progress, "Admin", Resolved); !errors.Is(err, ErrDemoFull) {
		t.Fatalf("progress returned %v, want ErrDemoFull", err)
	}
	if err := demo.Confirm(member, confirm, "Member"); !errors.Is(err, ErrDemoFull) {
		t.Fatalf("confirmation returned %v, want ErrDemoFull", err)
	}
	if _, err := demo.Progress(admin, progress, "Admin", Closed); !errors.Is(err, ErrTransition) {
		t.Fatalf("invalid progress returned %v, want ErrTransition", err)
	}
	checkQuotaRows(t, demo, demoChanges, demoChanges.limit)
	for _, want := range []struct{ id, status, updated string }{
		{active, InProgress, stampTime(first)},
		{resolved, Resolved, quotaFixtureTime},
	} {
		var status, updated string
		if err := demo.db.QueryRowContext(t.Context(), `SELECT status, updated_at FROM requests WHERE id = ?`, want.id).Scan(&status, &updated); err != nil {
			t.Fatal(err)
		}
		if status != want.status || updated != want.updated {
			t.Fatalf("request %s = %q at %s, want %q at %s", want.id, status, updated, want.status, want.updated)
		}
	}
}
