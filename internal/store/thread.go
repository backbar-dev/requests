package store

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"

	"github.com/uppertoe/vps-app-kit/ownership"
	"github.com/uppertoe/vps-app-kit/teamstore"
)

const threadLimit = 200

type Entry struct {
	ID, Name, Body, Status string
	When                   time.Time
}

func (s *Store) Thread(ctx context.Context, comments, changes ownership.Scope) ([]Entry, error) {
	commentWhere, commentArgs, err := comments.WhereContext(ctx, Comments)
	if err != nil {
		return nil, err
	}
	statusWhere, statusArgs, err := changes.WhereContext(ctx, Changes)
	if err != nil {
		return nil, err
	}
	const query = `SELECT * FROM (SELECT id, author_name, body, '' AS status, created_at FROM comments WHERE `
	return s.entries(ctx, query+commentWhere+`
		UNION ALL SELECT id, author_name, '', status, created_at FROM status_changes WHERE `+statusWhere+
		`) ORDER BY created_at DESC, id DESC LIMIT ?`, append(append(commentArgs, statusArgs...), threadLimit)...)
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
	err := s.teams.Read(ctx, func(rd teamstore.Reader) error {
		rows, err := rd.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var entry Entry
			var stamp string
			if err := rows.Scan(&entry.ID, &entry.Name, &entry.Body, &entry.Status, &stamp); err != nil {
				return err
			}
			entry.When, err = time.Parse(time.RFC3339Nano, stamp)
			if err != nil {
				return err
			}
			result = append(result, entry)
		}
		return rows.Err()
	})
	slices.Reverse(result)
	return result, err
}

func (s *Store) AddComment(ctx context.Context, grant ownership.Grant, name, body string) error {
	where, args, err := grant.UnderContext(ctx, Comments)
	if err != nil {
		return err
	}
	return s.addEntry(ctx, name, body, `INSERT INTO comments (id, request_id, author_name, body, created_at)
		SELECT ?, requests.id, ?, ?, ? FROM requests WHERE `+where, args)
}

func (s *Store) AddNote(ctx context.Context, grant ownership.Grant, name, body string) error {
	where, args, err := grant.UnderContext(ctx, Notes)
	if err != nil {
		return err
	}
	return s.addEntry(ctx, name, body, `INSERT INTO internal_notes (id, request_id, author_name, body, created_at)
		SELECT ?, requests.id, ?, ?, ? FROM requests WHERE `+where, args)
}

func (s *Store) addEntry(ctx context.Context, name, body, query string, args []any) error {
	body = strings.TrimSpace(body)
	if !validText(body, MaxReply) {
		return ErrReply
	}
	return s.teams.Tx(ctx, func(tx *sql.Tx) error {
		values := append([]any{teamstore.NewID(), name, body, s.now()}, args...)
		return ownership.Changed(tx.ExecContext(ctx, query, values...))
	})
}
