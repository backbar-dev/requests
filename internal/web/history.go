package web

import "net/http"

type archivedCase struct {
	Title, Resource, Summary, Outcome, Date string
}

// The permanent club fixtures are release data. No request path changes
// them, stores them in a visitor's file or lets a visitor post under them.
var archivedCases = []archivedCase{
	{Title: "Antifouling for Southerly", Resource: "Keelboat", Date: "4 August 2025",
		Summary: "Hollis Tran arranged a winter lift for the club’s keelboat at mooring 3.",
		Outcome: "The hull was cleaned and recoated before the pre-season inspection."},
	{Title: "Leaking racing mark from the race box", Resource: "Race equipment", Date: "18 November 2025",
		Summary: "Owen Barraclough reported that one of the Brannock Point course marks lost air during setup.",
		Outcome: "The race team replaced the valve and checked the remaining marks."},
	{Title: "Wet-weather plan for the junior squad", Resource: "Clubroom", Date: "21 April 2026",
		Summary: "A junior’s parent asked what would happen when Sunday training moved ashore.",
		Outcome: "Benedict Oyelaran sent families the revised training room plan."},
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "history.html", "Club request history", archivedCases)
}
