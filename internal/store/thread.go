package store

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"

	"github.com/backbar-dev/circuit/ownership"
)

const threadLimit = 200

type Entry struct {
	ID, Name, Body, Status string
	When                   time.Time
}

func (s *Store) Thread(ctx context.Context, comments, changes ownership.Scope) ([]Entry, bool, error) {
	commentWhere, commentArgs, err := comments.WhereContext(ctx, Comments)
	if err != nil {
		return nil, false, err
	}
	statusWhere, statusArgs, err := changes.WhereContext(ctx, Changes)
	if err != nil {
		return nil, false, err
	}
	const query = `SELECT * FROM (SELECT id, author_name, body, '' AS status, created_at FROM comments WHERE `
	entries, err := s.entries(ctx, query+commentWhere+`
		UNION ALL SELECT id, author_name, '', status, created_at FROM status_changes WHERE `+statusWhere+
		`) ORDER BY created_at DESC, id DESC LIMIT ?`, append(append(commentArgs, statusArgs...), threadLimit+1)...)
	if err != nil {
		return nil, false, err
	}
	// entries returns the scoped rows oldest first. Drop only the lookahead row.
	if len(entries) > threadLimit {
		return entries[1:], true, nil
	}
	return entries, false, nil
}

func (s *Store) InternalNotes(ctx context.Context, scope ownership.Scope) ([]Entry, error) {
	where, args, err := scope.WhereContext(ctx, Notes)
	if err != nil {
		return nil, err
	}
	return s.entries(ctx, `SELECT id, author_name, body, '', created_at FROM internal_notes WHERE `+
		where+` ORDER BY created_at DESC, id DESC LIMIT ?`, append(args, threadLimit)...)
}

func (s *Store) entries(ctx context.Context, query string, args ...any) ([]Entry, error) {
	var result []Entry
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var entry Entry
		var stamp string
		if err := rows.Scan(&entry.ID, &entry.Name, &entry.Body, &entry.Status, &stamp); err != nil {
			return result, err
		}
		entry.When, err = time.Parse(time.RFC3339Nano, stamp)
		if err != nil {
			return result, err
		}
		result = append(result, entry)
	}
	err = rows.Err()
	slices.Reverse(result)
	return result, err
}

func (s *Store) AddComment(ctx context.Context, grant ownership.Grant, name, body string) error {
	where, args, err := grant.UnderContext(ctx, Comments)
	if err != nil {
		return err
	}
	return s.addEntry(ctx, name, body, `INSERT INTO comments (id, request_id, author_name, body, created_at)
		SELECT ?, requests.id, ?, ?, ? FROM requests WHERE `+where,
		`UPDATE requests SET updated_at = ? WHERE `+where, args)
}

func (s *Store) AddNote(ctx context.Context, grant ownership.Grant, name, body string) error {
	where, args, err := grant.UnderContext(ctx, Notes)
	if err != nil {
		return err
	}
	return s.addEntry(ctx, name, body, `INSERT INTO internal_notes (id, request_id, author_name, body, created_at)
		SELECT ?, requests.id, ?, ?, ? FROM requests WHERE `+where, "", args)
}

func (s *Store) addEntry(ctx context.Context, name, body, query, activity string, args []any) error {
	body = strings.TrimSpace(body)
	if !validText(body, MaxReply) {
		return ErrReply
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		stamp := s.now()
		values := append([]any{newID(), name, body, stamp}, args...)
		if err := ownership.Changed(tx.ExecContext(ctx, query, values...)); err != nil {
			return err
		}
		// Only public replies reorder the queue. Keep the parent update
		// in this transaction with the same grant predicate and timestamp.
		if activity == "" {
			return nil
		}
		return ownership.Changed(tx.ExecContext(ctx, activity, append([]any{stamp}, args...)...))
	})
}
