package web

import (
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/requests/internal/store"
)

func TestReplyCheckLeavesFormAlone(t *testing.T) {
	pages, err := parsePages(&Server{zone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	data := threadView{Admin: true, Comment: "unsent draft", Timeline: []store.Entry{{Name: "Alex", Body: "New detail"}}}
	for _, status := range []string{store.Closed, store.InProgress} {
		data.Request.Status = status
		data.Progress = status == store.InProgress
		var b strings.Builder
		if err := pages.byName["_partials"].ExecuteTemplate(&b, "checked-entries", view{Data: data}); err != nil {
			t.Fatal(err)
		}
		html := b.String()
		for _, part := range []string{"New detail", `id="thread-summary"`, `id="thread-decisions"`, `data-request-status="` + status + `"`} {
			if !strings.Contains(html, part) {
				t.Fatalf("missing %s in %s", part, html)
			}
		}
		if strings.Contains(html, "/triage") || strings.Contains(html, "textarea") || strings.Contains(html, data.Comment) || strings.Contains(html, "/progress") != data.Progress {
			t.Fatal(html)
		}
	}
}

func TestMemberConfirmationConflict(t *testing.T) {
	pages, err := parsePages(&Server{zone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	data := threadView{Confirm: true, Comment: "The fitting still leaks."}
	data.Request.Status = store.Resolved
	for _, closed := range []bool{false, true} {
		if closed {
			data.Request.Status = store.Closed
			data.Confirm = false
		}
		data.transitionConflict()
		var b strings.Builder
		if err := pages.byName["thread.html"].ExecuteTemplate(&b, "conversation", view{Data: data}); err != nil {
			t.Fatal(err)
		}
		html := b.String()
		if strings.Contains(html, "already closed") != closed || strings.Contains(html, "Confirm resolution") == closed || strings.Contains(html, "comment-draft") == closed || !strings.Contains(html, data.Comment) {
			t.Fatalf("unexpected confirmation or draft for %s", data.Request.Status)
		}
	}
}

func TestMemberReplyCheck(t *testing.T) {
	pages, err := parsePages(&Server{zone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	data := threadView{Comment: "please reserve the table", Action: "/requests/example", Origin: "?from=requests"}
	data.Request.ID = "01KBP000000000000000000002"
	for _, status := range []string{store.Submitted, store.Resolved, store.InProgress, store.Closed} {
		data.Request.Status = status
		data.Confirm = status == store.Resolved
		var b strings.Builder
		if err := pages.byName["_partials"].ExecuteTemplate(&b, "checked-entries", view{Role: "Member", Data: data}); err != nil {
			t.Fatal(err)
		}
		html := b.String()
		if strings.Contains(html, "This request is now marked") {
			t.Fatal("reading replies must not announce a status change")
		}
		if strings.Contains(html, "textarea") || strings.Contains(html, data.Comment) || strings.Contains(html, "/progress") || strings.Contains(html, "/triage") || strings.Contains(html, "/confirm?from=requests") != data.Confirm || strings.Contains(html, "comment-draft") != data.Confirm {
			t.Fatal(html)
		}
	}
}

func TestTriageCorrectionKeepsSavedValues(t *testing.T) {
	pages, err := parsePages(&Server{zone: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	data := threadView{Admin: true, Progress: true, Error: "Check the assignment.",
		Request: store.Request{ID: "01KBP000000000000000000002", Status: store.Submitted, Category: "maintenance", Priority: "normal", Assignee: "helper@example.com"},
		Triage:  store.Triage{Category: "general", Priority: "high", Assignee: "other@example.com"}}
	var out strings.Builder
	if err := pages.byName["thread.html"].ExecuteTemplate(&out, "content", view{Role: "Administrator", Data: data}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`data-saved="maintenance"`, `data-saved="normal"`, `data-saved="helper@example.com"`, `value="general" selected`, `value="high" selected`, `value="other@example.com"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s", want)
		}
	}
}
