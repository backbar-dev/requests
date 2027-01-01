package store

import (
	"context"
	"strings"
	"time"

	"github.com/backbar-dev/circuit/ownership"
)

// ClubMessage is public demo metadata. No supplied text or byline crosses
// the store boundary.
type ClubMessage struct {
	Record, Comment, Category, Status string
	ToMember                          bool
	At                                time.Time
}

func clubRecordID(id string) bool {
	return len(id) == 26 && id[0] <= '7' && strings.Trim(id, crockford) == ""
}

// ClubMessages reads a single snapshot, including the generation check. Only
// requests owned by the demo member have a conversation both accounts can open.
// The demo quotas bound the ranking to 400 comments and 500 status changes.
func (s *Store) ClubMessages(ctx context.Context, requests, comments, changes ownership.Scope) ([]ClubMessage, error) {
	if s.DemoGeneration() == "" {
		return nil, ErrVisitEnded
	}
	rw, args, err := requests.WhereContext(ctx, Requests)
	if err != nil {
		return nil, err
	}
	cw, ca, err := comments.WhereContext(ctx, Comments)
	if err != nil {
		return nil, err
	}
	sw, sa, err := changes.WhereContext(ctx, Changes)
	if err != nil {
		return nil, err
	}

	// Rank before filtering to mirror Thread's visible history. Keep one
	// place for each recipient, then fill the remaining places by recency.
	// The final left join distinguishes a valid empty inbox from a stale one.
	query := `WITH visible AS (
		SELECT id, category, created_at FROM requests
		WHERE (` + rw + `) AND author_email = 'member@example.com'
	), events AS (
		SELECT request_id, id, created_at,
			CASE WHEN author_name IN ('Sailing committee', 'admin@example.com') THEN 1
			     WHEN author_name IN ('Member', 'member@example.com') THEN 0 END AS to_member,
			'' AS status
		FROM comments WHERE ` + cw + `
		UNION ALL
		SELECT request_id, id, created_at, CASE WHEN status = 'resolved' THEN 1 END, status
		FROM status_changes WHERE ` + sw + `
	), ranked AS (
		SELECT *, row_number() OVER (PARTITION BY request_id ORDER BY created_at DESC, id DESC) AS position
		FROM events
	), notices AS (
		SELECT id AS record, '' AS comment, '' AS status, category, created_at, 0 AS to_member FROM visible
		UNION ALL
		SELECT v.id, e.id, e.status, v.category, e.created_at, e.to_member
		FROM ranked e JOIN visible v ON v.id = e.request_id
		WHERE e.position <= ? AND e.to_member IS NOT NULL
	), recipients AS (
		SELECT *, row_number() OVER (PARTITION BY to_member ORDER BY created_at DESC, record DESC, comment DESC) AS recipient_rank
		FROM notices
	), chosen AS (
		SELECT record, comment, status, category, created_at, to_member FROM recipients
		ORDER BY (recipient_rank = 1) DESC, created_at DESC, record DESC, comment DESC LIMIT 20
	), generation AS (
		SELECT coalesce((` + readGeneration + `) = ?, 0) AS current_visit
	)
	SELECT current_visit, coalesce(record,''), coalesce(comment,''), coalesce(status,''), coalesce(category,''), coalesce(created_at,''), coalesce(to_member,0)
	FROM generation LEFT JOIN chosen ON current_visit
	ORDER BY created_at DESC, record DESC, comment DESC`
	args = append(args, ca...)
	args = append(args, sa...)
	rows, err := s.db.QueryContext(ctx, query, append(args, threadLimit, s.DemoGeneration())...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []ClubMessage
	for rows.Next() {
		var current bool
		var m ClubMessage
		var at string
		if err := rows.Scan(&current, &m.Record, &m.Comment, &m.Status, &m.Category, &at, &m.ToMember); err != nil {
			return nil, err
		}
		if !current {
			return nil, ErrVisitEnded
		}
		if !clubRecordID(m.Record) || (m.Comment != "" && !clubRecordID(m.Comment)) {
			continue
		}
		switch m.Category {
		case "general", "administration", "maintenance":
		default:
			continue
		}
		m.At, err = time.Parse(time.RFC3339Nano, at)
		if err != nil {
			return nil, err
		}
		result = append(result, m)
	}
	return result, rows.Err()
}
