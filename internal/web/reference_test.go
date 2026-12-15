package web

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/backbar-dev/requests/internal/store"
)

func TestInboxReferences(t *testing.T) {
	s, err := New(Deps{Site: Site{Title: "Requests", Pack: "chartroom", Native: true}})
	if err != nil {
		t.Fatal(err)
	}
	v := adminInboxView(false)
	const first = "01KBP000000000000000000001"
	const second = "01KBP000000000000001000001"
	v.Items = []store.Request{{ID: first, Title: "Clubroom", Status: store.Submitted}, {ID: second, Title: "Clubroom", Status: store.Submitted}}
	v.preparePreview(httptest.NewRequest("GET", "/admin?returning="+second, nil))
	var buf strings.Builder
	if err := s.pages.byName["_partials"].ExecuteTemplate(&buf, "queue-results", view{Site: Site{Pack: "chartroom"}, Role: "Administrator", Data: v}); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, id := range []string{first, second} {
		if !strings.Contains(html, `Preview <span class="figures">`+id+`</span>`) {
			t.Errorf("ambiguous preview for %s", id)
		}
	}
	if !strings.Contains(html, `Request preview · <span class="figures">`+second+`</span>`) {
		t.Error("selection missing full reference")
	}
}

func TestDistinctReferences(t *testing.T) {
	v := inboxView{Items: []store.Request{{ID: "01KBP000000000000000000001"}, {ID: "01KBP000000000000000000002"}}}
	for _, r := range v.Items {
		if got := v.Reference(r.ID); got != r.ID[20:] {
			t.Fatal(got)
		}
	}
}
