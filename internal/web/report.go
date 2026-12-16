package web

import "github.com/backbar-dev/requests/internal/store"

type reportSummary struct {
	Submitted, InProgress int
	Next                  *store.Request
}

// Use the existing report page. Recent comments change the inbox order,
// but they do not change how long a request has been waiting to start.
func (v inboxView) ReportSummary() reportSummary {
	var result reportSummary
	for i := range v.Items {
		row := &v.Items[i]
		switch row.Status {
		case store.InProgress:
			result.InProgress++
		case store.Submitted:
			result.Submitted++
			if result.Next == nil || earlierSubmission(row, result.Next) {
				result.Next = row
			}
		}
	}
	return result
}

func earlierSubmission(a, b *store.Request) bool {
	if a.Priority != b.Priority {
		return a.Priority == "high" || b.Priority == "low"
	}
	if !a.Created.Equal(b.Created) {
		return a.Created.Before(b.Created)
	}
	return a.ID < b.ID
}
