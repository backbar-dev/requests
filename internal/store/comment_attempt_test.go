package store

import (
	"errors"
	"fmt"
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

func TestCommentAttemptScopesOneKeyToEachAuthorAndRequest(t *testing.T) {
	s := open(t)
	member := testkit.Identity{Email: "member@example.invalid", Roles: []string{"user"}}
	admin := testkit.Identity{Email: "coach@example.invalid", Roles: []string{"admin"}}
	ctx := member.Context(t.Context())
	ids := make(map[string]string)
	for _, title := range []string{"Trolley", "Trailer"} {
		create, err := s.Records().Create(ctx, Requests)
		if err != nil {
			t.Fatal(err)
		}
		request, err := s.AddRequest(ctx, create, "Member", Submission{
			Title: title, Body: "Loose wheel", Category: "maintenance",
		})
		if err != nil {
			t.Fatal(err)
		}
		for i, author := range []testkit.Identity{member, admin} {
			ctx := author.Context(t.Context())
			body := fmt.Sprintf("%s update %d", title, i)
			for range 2 {
				grant, err := s.Records().CreateUnder(ctx, Comments, request.ID)
				if err != nil {
					t.Fatal(err)
				}
				id, err := s.AddCommentOnce(ctx, grant, "Alex", body, "shared-attempt")
				if err != nil || id == "" {
					t.Fatalf("%s got %q, %v", body, id, err)
				}
				if previous := ids[body]; previous != "" && previous != id {
					t.Fatalf("%s returned %q after %q", body, id, previous)
				}
				ids[body] = id
			}
		}
	}
	unique := make(map[string]bool)
	for _, id := range ids {
		unique[id] = true
	}
	if len(unique) != 4 {
		t.Fatalf("got %d distinct replies, want 4", len(unique))
	}
}
