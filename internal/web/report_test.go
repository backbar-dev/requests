//go:build dev

package web

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/backbar-dev/requests/internal/store"
)

func TestReportSummary(t *testing.T) {
	now := time.Now()
	v := inboxView{Items: []store.Request{
		{ID: "a", Priority: "high", Status: store.InProgress},
		{ID: "b", Priority: "high", Status: store.Resolved},
		{ID: "c", Priority: "low", Status: store.Submitted},
		{ID: "e", Priority: "normal", Status: store.Submitted, Created: now},
		{ID: "d", Priority: "normal", Status: store.Submitted, Created: now.Add(-time.Hour)},
	}}
	if got := v.ReportSummary(); got.Submitted != 3 || got.InProgress != 1 || got.Next != &v.Items[4] {
		t.Fatal(got)
	}
	v.Items[3].Priority = "high"
	if v.ReportSummary().Next != &v.Items[3] {
		t.Fatal("new high priority request was missed")
	}
	v.Items[4].Priority = "high"
	v.Items[4].Created = now
	if v.ReportSummary().Next != &v.Items[4] {
		t.Fatal("unstable tie")
	}
	v.Items = v.Items[:2]
	if v.ReportSummary().Next != nil {
		t.Fatal("offered started work")
	}
}

func TestReportReturn(t *testing.T) {
	s, err := New(Deps{Site: Site{Title: "Requests", Pack: "chartroom", Native: true}})
	if err != nil {
		t.Fatal(err)
	}
	const id = "01KBP000000000000000000002"
	const cursor = "2026-12-15T06:00:00Z/" + id
	r := httptest.NewRequest("GET", "/admin/report?before="+cursor, nil)
	r.Header.Set("HX-Request", "true")
	r.Header.Set("HX-Target", "queue-results")
	w := httptest.NewRecorder()
	s.renderInbox(w, r, adminInboxView(true), store.Page{Requests: []store.Request{{ID: id, Title: "Briefing", Priority: "high", Status: store.Submitted}}}, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `id="next-`+id+`" href="/requests/`+id+`?before=2026-12-15T06%3A00%3A00Z%2F`+id+`&amp;from=report"`) {
		t.Fatal("lost report cursor", w.Body.String()[:min(620, w.Body.Len())])
	}
}
