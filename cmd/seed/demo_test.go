//go:build perf && kitseed

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/backbar-dev/circuit/gateway"
	"github.com/backbar-dev/circuit/ownership"
	"github.com/backbar-dev/circuit/seed"
	"github.com/backbar-dev/circuit/sqlitex"
	"github.com/backbar-dev/requests/internal/store"
)

func TestSharedRequests(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "app.db")
	st, err := store.Open(ctx, path)
	must(err)
	must(st.Close())
	db, err := sqlitex.Open(path)
	must(err)
	sql, err := os.ReadFile("testdata/requests.sql")
	must(err)
	_, err = db.ExecContext(ctx, string(sql))
	must(err)
	must(db.Close())
	st, err = store.Open(ctx, path)
	must(err)
	member := as(ctx, "member@example.com")
	admin := seed.As(ctx, gateway.Identity{Email: "admin@example.com", Roles: []string{"admin", "user"}})
	scope, err := st.Records().Visible(admin, store.Requests)
	must(err)
	page, err := st.ListRequests(admin, scope, store.Cursor{}, false)
	must(err)
	if len(page.Requests) != 6 {
		t.Fatalf("seeded %d requests", len(page.Requests))
	}
	grant, err := st.Records().Create(member, store.Requests)
	must(err)
	form := store.Submission{Title: "Trolley 2", Body: "The tyre is flat.", Category: "maintenance", Resource: "ramp", Attempt: "demo-submit-1"}
	submitted, err := st.AddRequest(member, grant, "Alex Lee", form)
	must(err)
	if !submitted.Created {
		t.Fatal("missing new record")
	}
	must(st.Close())
	st, err = store.Open(ctx, path)
	must(err)
	grant, err = st.Records().Create(member, store.Requests)
	must(err)
	retry, err := st.AddRequest(member, grant, "Alex Lee", form)
	must(err)
	if retry.ID != submitted.ID || retry.Created {
		t.Fatal("submission duplicated")
	}
	reply, err := st.Records().CreateUnder(admin, store.Comments, submitted.ID)
	must(err)
	const body = "We replaced the tube this morning."
	must(st.AddComment(admin, reply, "admin@example.com", body))
	must(st.Close())
	st, err = store.Open(ctx, path)
	must(err)
	defer st.Close()
	parent, err := st.Records().Check(member, store.Requests, submitted.ID, ownership.Read)
	must(err)
	request, err := st.Request(member, parent)
	must(err)
	comments, err := st.Records().VisibleUnder(member, store.Comments, parent)
	must(err)
	changes, err := st.Records().VisibleUnder(member, store.Changes, parent)
	must(err)
	entries, more, err := st.Thread(member, comments, changes)
	must(err)
	if request.Title != form.Title || more || len(entries) != 1 || entries[0].Body != body {
		t.Fatal("saved conversation changed on reopen")
	}
}
