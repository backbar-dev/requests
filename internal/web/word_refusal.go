package web

import (
	"net/http"

	"github.com/backbar-dev/circuit/wordfilter"
)

// Circuit has already declined this write. Render the editable form without
// calling a submission handler or minting a new key for an existing attempt.
func (s *Server) wordRefused(w http.ResponseWriter, r *http.Request, ref wordfilter.Refusal) {
	// Circuit can reject text before the route handler is called. Never
	// redisplay a stale draft with a fresh generation.
	if !s.currentForm(w, r) {
		return
	}
	const status = http.StatusUnprocessableEntity
	w.Header().Set("Cache-Control", "private, no-store")
	switch r.Pattern {
	case "POST /requests":
		if v, ok := submittedDraft(r); ok {
			v.Error = ref.Message
			switch ref.Field {
			case "title":
				v.ErrorField = "subject"
			case "body":
				v.ErrorField = "description"
			}
			if demoMail && r.URL.Query().Get("mail") == "1" {
				v.Letter = r.PostFormValue("letter")
			} else {
				s.composeLinks(r, &v)
			}
			s.render(w, r, status, "submit.html", "Send a request", v)
			return
		}
	case "POST /requests/{id}/comments":
		if r.Header.Get("HX-Request") == "true" {
			// A reply may have changed while the request was in flight.
			w.Header().Set("HX-Retarget", "#reply-feedback")
			w.Header().Set("HX-Reswap", "innerHTML")
			s.renderPartial(w, r, status, "reply-feedback", ref.Message)
			return
		}
		body := r.PostFormValue("body")
		attempt, ok := submittedAttempt(r)
		if !ok {
			break
		}
		s.renderThread(w, r, status, false, threadInput{
			Error: ref.Message, Comment: body, CommentAttempt: attempt,
			CommentConflict: r.PostFormValue("draft") == "separate",
		})
		return
	case "POST /admin/requests/{id}/notes":
		s.renderThread(w, r, status, true, threadInput{Error: ref.Message, Note: r.PostFormValue("body")})
		return
	case "POST /admin/requests/{id}/triage":
		in := submittedTriage(r)
		s.renderThread(w, r, status, false, threadInput{Error: ref.Message, Triage: &in})
		return
	}
	s.render(w, r, status, "error.html", "Not saved", deniedView{Heading: "Not saved", Body: ref.Message})
}
