package web

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/backbar-dev/requests/internal/store"
)

func TestQueueRefresh(t *testing.T) {
	s, err := New(Deps{Site: Site{Title: "Requests", Pack: "chartroom", Native: true}})
	if err != nil {
		t.Fatal(err)
	}
	const chosen = "01KBP000000000000000000002"
	page := store.Page{Requests: []store.Request{
		{ID: "01KBP000000000000000000001", Title: "Wheel", Status: store.Submitted},
		{ID: chosen, Title: "Briefing", Status: store.InProgress},
	}}
	for _, partial := range []bool{false, true} {
		r := httptest.NewRequest("GET", "/requests?returning="+chosen, nil)
		if partial {
			r.Header.Set("HX-Request", "true")
			r.Header.Set("HX-Target", "queue-results")
		}
		w := httptest.NewRecorder()
		s.renderInbox(w, r, inboxView{Heading: "My requests", Prefix: "/requests/", Submit: true}, page, nil)
		html := w.Body.String()
		if w.Code != 200 || strings.Count(html, `id="queue-results"`) != 1 || strings.Contains(html, "<html") == partial || strings.Contains(html, "focus from:window") == partial {
			t.Fatal("wrong response for partial", partial, w.Code)
		}
		if !strings.Contains(html, `id="request-`+chosen+`"`) || !strings.Contains(html, "<h2>Briefing</h2>") || strings.Contains(html, "This request isn’t on this page") {
			t.Fatal("lost returning row")
		}
		if partial && strings.Contains(html, "<form") {
			t.Fatal("queue response included a form")
		}
	}

	// A new request can move the keyboard user's row during a tab switch.
	for _, list := range []store.Page{page, {Requests: []store.Request{page.Requests[1], page.Requests[0]}}} {
		r := httptest.NewRequest("GET", "/admin?returning="+chosen, nil)
		data := inboxView{Admin: true, Heading: "Inbox", Prefix: "/admin/", Items: list.Requests}
		data.preparePreview(r)
		var body strings.Builder
		if err := s.pages.byName["_partials"].ExecuteTemplate(&body, "queue-results", view{Role: "Administrator", Site: s.site, Data: data, Path: "/admin"}); err != nil {
			t.Fatal(err)
		}
		for _, action := range []string{"preview", "replies", "open", "back"} {
			if strings.Count(body.String(), `id="`+action+"-"+chosen+`"`) != 1 {
				t.Errorf("missing or duplicate focus target %s", action)
			}
		}
	}
}
