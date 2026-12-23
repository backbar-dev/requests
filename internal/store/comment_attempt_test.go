package store

import (
	"errors"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/testkit"
)

func TestCommentAttemptKeepsOneReply(t *testing.T) {
	testkit.SkipInMutationRun(t)
	s := open(t)
	const author = "member@example.invalid"
	member := testkit.Identity{Email: author, Roles: []string{"user"}}
	ctx := member.Context(t.Context())
	requestGrant, err := s.Records().Create(ctx, Requests)
	if err != nil {
		t.Fatal(err)
	}
	request, err := s.AddRequest(ctx, requestGrant, "Member", Submission{
		Title: "Trolley", Body: "The wheel is loose.", Category: "maintenance",
	})
	if err != nil {
		t.Fatal(err)
	}
	grant, err := s.Records().CreateUnder(ctx, Comments, request.ID)
	if err != nil {
		t.Fatal(err)
	}

	first := time.Date(2027, time.January, 16, 1, 0, 0, 0, time.UTC)
	s.WithClock(func() time.Time { return first })
	id, err := s.AddCommentOnce(ctx, grant, "Member", "Ready\nnow.", "first")
	if err != nil || id == "" {
		t.Fatalf("first reply = %q, %v", id, err)
	}

	s.WithClock(func() time.Time { return first.Add(time.Minute) })
	got, err := s.AddCommentOnce(ctx, grant, "Member", " Ready\r\nnow. ", "first")
	if err != nil || got != id {
		t.Fatalf("replay = %q, %v; want original reply %q", got, err, id)
	}
	if _, err := s.AddCommentOnce(ctx, grant, "Member", "Still waiting.", "first"); !errors.Is(err, ErrAttemptChanged) {
		t.Fatalf("changed reply returned %v; want ErrAttemptChanged", err)
	}
	var updated string
	if err := s.db.QueryRowContext(ctx, `SELECT updated_at FROM requests WHERE id = ?`, request.ID).Scan(&updated); err != nil {
		t.Fatal(err)
	}
	if want := stampTime(first); updated != want {
		t.Fatalf("request activity = %q after replay; want %q", updated, want)
	}

	got, err = s.AddCommentOnce(ctx, grant, "Member", "Ready\nnow.", "second")
	if err != nil || got == "" || got == id {
		t.Fatalf("independent identical reply = %q, %v", got, err)
	}
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM comments WHERE request_id = ?`, request.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("saved %d replies; want 2", count)
	}
}
