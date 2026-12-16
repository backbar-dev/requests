//go:build dev

package web

import (
	"net/http/httptest"
	"testing"

	"github.com/backbar-dev/requests/internal/store"
)

func TestShedExample(t *testing.T) {
	draft := func(path string) submissionView { return newSubmission(httptest.NewRequest("GET", path, nil)) }
	a, b := draft("/requests/new?example=shed"), draft("/requests/new?example=shed")
	if a.Title != shedTitle || a.Body == "" || a.Resource != "boat_shed" || a.Category != "maintenance" || a.Attempt == b.Attempt || !attemptFormat.MatchString(a.Attempt) {
		t.Fatal("bad draft")
	}
	if draft("/requests/new").Title != "" || draft("/requests/new?mail=1&example=shed").Title != "" {
		t.Fatal("unexpected prefill")
	}
	row := store.Request{ID: "shed", Title: a.Title, Resource: a.Resource, Category: a.Category, Status: store.Submitted}
	v := inboxView{Items: []store.Request{row, row}}
	v.Items[0].ID = "other"
	v.Items[0].Resource = "ramp"
	for _, state := range []string{store.Submitted, store.InProgress, store.Resolved} {
		v.Items[1].Status = state
		if v.ShedRequest() != "shed" {
			t.Fatal(state)
		}
	}
	v.Items[1].Status = store.Closed
	if v.ShedRequest() != "" {
		t.Fatal("closed repair suggested")
	}
}
