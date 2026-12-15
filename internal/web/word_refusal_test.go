package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/backbar-dev/circuit/wordfilter"
)

func TestWordRefusalCorrection(t *testing.T) {
	s, err := New(Deps{Site: Site{Title: "Requests", Pack: "chartroom", Native: true}})
	if err != nil {
		t.Fatal(err)
	}
	const attempt = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	writes := 0
	mux := http.NewServeMux()
	guard := wordfilter.New(true).Guard(1<<20, s.wordRefused)
	for _, pattern := range []string{"POST /requests", "POST /requests/{id}/comments"} {
		mux.Handle(pattern, guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writes++; w.WriteHeader(http.StatusNoContent) })))
	}
	post := func(path string, data url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(data.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if strings.HasSuffix(path, "/comments") {
			r.Header.Set("HX-Request", "true")
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	for field, id := range map[string]string{"title": "subject", "body": "description"} {
		data := url.Values{"title": {"Wheel repair"}, "body": {"Wheel is stuck"}, "attempt": {attempt}, "resource": {"ramp"}, "category": {"maintenance"}}
		data.Set(field, "shit <sample>")
		w := post("/requests", data)
		body := w.Body.String()
		if w.Code != 422 || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal(w.Code)
		}
		for _, want := range []string{wordfilter.Message, `name="attempt" value="` + attempt + `"`, `value="ramp" selected`, `value="maintenance" selected`, "shit &lt;sample&gt;"} {
			if !strings.Contains(body, want) {
				t.Errorf("missing %s for %s", want, field)
			}
		}
		_, after, ok := strings.Cut(body, `id="`+id+`"`)
		tag, _, _ := strings.Cut(after, ">")
		if !ok || !strings.Contains(tag, "autofocus") || !strings.Contains(tag, `aria-invalid="true"`) {
			t.Fatal(tag)
		}
	}
	w := post("/requests/example/comments", url.Values{"body": {"shit draft"}})
	if w.Code != 422 || w.Header().Get("HX-Retarget") != "#reply-feedback" || w.Header().Get("HX-Reswap") != "innerHTML" || !strings.Contains(w.Body.String(), wordfilter.Message) || strings.Contains(w.Body.String(), "draft") || writes != 0 {
		t.Fatal(w.Code, writes)
	}
	if post("/requests/example/comments", url.Values{"body": {"Wheel repaired"}}).Code != 204 || writes != 1 {
		t.Fatal("correction did not reach handler once")
	}
}
