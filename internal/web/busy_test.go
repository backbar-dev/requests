package web

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/backbar-dev/requests/internal/config"
)

// The busy page needs no store: the router draws it for every request it
// turns away, so it must not touch the database.
func TestBusyPageNamesTheAppAndNeedsNoStore(t *testing.T) {
	srv, err := New(Deps{Config: config.Config{PublicURL: origin},
		Log:  slog.New(slog.NewTextHandler(os.Stderr, nil)),
		Site: Site{Title: "Requests", Organisation: "Org", ContactEmail: "help@example.org", DataClass: "none"}})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	srv.busy(w, httptest.NewRequest(http.MethodGet, "/requests", nil),
		"Requests has more requests than it can answer at the moment. Please try again in a few seconds.")
	body := w.Body.String()
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d", w.Code)
	}
	for _, want := range []string{"Requests is busy at the moment", "Please try again in a few seconds."} {
		if !strings.Contains(body, want) {
			t.Errorf("busy page lacks %q", want)
		}
	}
}
