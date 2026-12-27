package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func countRows(t *testing.T, s *Store, table string) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// The reset replaces what visitors wrote with the six fictional requests,
// and twice in a row gives the same records.
func TestResetDemoRestoresTheFictionalRecords(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	if any, err := s.HasRequests(ctx); err != nil || any {
		t.Fatalf("a new database: HasRequests %v, %v", any, err)
	}
	for i := 0; i < 2; i++ {
		if _, err := s.db.Exec(`INSERT INTO requests (id,author_email,author_name,title,body,category,resource,status,created_at,updated_at)
			VALUES ('visitor','visitor@example.com','Visitor','A visitor wrote this','Body','general','clubroom','submitted',
			'2026-12-17T00:00:00.000000000Z','2026-12-17T00:00:00.000000000Z')`); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`INSERT INTO comments (id,request_id,author_name,body,created_at)
			VALUES ('visitor-comment','visitor','visitor@example.com','A comment','2026-12-17T00:00:00.000000000Z')`); err != nil {
			t.Fatal(err)
		}
		if err := s.ResetDemo(ctx, nil); err != nil {
			t.Fatal(err)
		}
		want := map[string]int{"requests": 6, "comments": 4, "internal_notes": 1, "status_changes": 6, "assignments": 0}
		for table, n := range want {
			if got := countRows(t, s, table); got != n {
				t.Errorf("reset %d: %s holds %d rows, want %d", i+1, table, got, n)
			}
		}
		var visitor int
		s.db.QueryRow("SELECT COUNT(*) FROM requests WHERE id = 'visitor'").Scan(&visitor)
		if visitor != 0 {
			t.Errorf("reset %d kept the visitor's request", i+1)
		}
	}
	// The room enquiries are dated at least six days ahead.
	var future int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM requests WHERE resource = 'clubroom' AND status = 'submitted'
		AND title LIKE 'Clubroom hire for Wednesday, %'`).Scan(&future); err != nil || future != 2 {
		t.Errorf("room enquiries: %d, %v", future, err)
	}
}

// A failure in the scheduling step undoes the reset.
func TestResetDemoIsOneTransaction(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	if _, err := s.db.Exec(`INSERT INTO requests (id,author_email,author_name,title,body,category,resource,status,created_at,updated_at)
		VALUES ('visitor','visitor@example.com','Visitor','A visitor wrote this','Body','general','clubroom','submitted',
		'2026-12-17T00:00:00.000000000Z','2026-12-17T00:00:00.000000000Z')`); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	if err := s.ResetDemo(ctx, func(*sql.Tx) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("ResetDemo returned %v", err)
	}
	if got := countRows(t, s, "requests"); got != 1 {
		t.Errorf("a failed reset left %d requests, want the visitor's one", got)
	}
}
