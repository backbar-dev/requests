package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/backbar-dev/circuit/ownership"
)

const threadLimit = 200

// CommentCounts counts visible public comments for one page. Staff notes
// and status changes live in separate tables and do not count as replies.
func (s *Store) CommentCounts(ctx context.Context, scope ownership.Scope, page Page) (map[string]int, error) {
	where, args, err := scope.WhereContext(ctx, Comments)
	if err != nil {
		return nil, err
	}
	if len(page.Requests) == 0 {
		return nil, nil
	}
	slots := make([]string, len(page.Requests))
	for i, item := range page.Requests {
		slots[i] = "?"
		args = append(args, item.ID)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT comments.request_id, count(*) FROM comments WHERE (`+
		where+`) AND comments.request_id IN (`+strings.Join(slots, ",")+`) GROUP BY comments.request_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := make(map[string]int, len(page.Requests))
	for rows.Next() {
		var id string
		var count int
		if err := rows.Scan(&id, &count); err != nil {
			return nil, err
		}
		counts[id] = count
	}
	return counts, rows.Err()
}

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
	return s.addEntry(ctx, name, body, demoComments, `INSERT INTO comments (id, request_id, author_name, body, created_at)
		SELECT ?, requests.id, ?, ?, ? FROM requests WHERE `,
		`UPDATE requests SET updated_at = ? WHERE `, where, args)
}

// AddCommentOnce saves a comment with its form attempt, or returns the ID of
// the comment already saved for that request, author and attempt.
func (s *Store) AddCommentOnce(ctx context.Context, grant ownership.Grant, name, body, attempt string) (string, error) {
	where, args, err := grant.UnderContext(ctx, Comments)
	if err != nil {
		return "", err
	}
	// Native forms send CRLF where HTMX normally sends LF.
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if !validText(body, MaxReply) {
		return "", ErrReply
	}
	author, err := grant.Owner(Comments)
	if err != nil {
		return "", err
	}
	if author == "" || attempt == "" {
		return "", errors.New("store: a comment attempt requires an author and a key")
	}

	// Scope the random form key to its author without copying their
	// address into the comment or storing the original key.
	key := sha256.Sum256([]byte(author + "\x00" + attempt))
	var id string
	err = s.write(ctx, func(tx *sql.Tx) error {
		findAttempt := func() error {
			var savedBody string
			err := tx.QueryRowContext(ctx, `SELECT id, body FROM comments WHERE attempt = ?
				AND request_id IN (SELECT requests.id FROM requests WHERE `+where+`)`,
				append([]any{key[:]}, args...)...).Scan(&id, &savedBody)
			if err == nil && savedBody != body {
				return ErrAttemptChanged
			}
			return err
		}
		if s.demoGeneration != "" {
			if err := findAttempt(); !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if err := s.checkDemoRoom(ctx, tx, demoComments, name); err != nil {
				return demoParentRefusal(ctx, tx, where, args, err)
			}
		}
		id = newID()
		stamp := s.now()
		result, err := tx.ExecContext(ctx, `INSERT INTO comments (id, request_id, author_name, body, created_at, attempt)
			SELECT ?, requests.id, ?, ?, ?, ? FROM requests WHERE `+where+`
			ON CONFLICT(request_id, attempt) DO NOTHING`,
			append([]any{id, name, body, stamp, key[:]}, args...)...)
		if err != nil {
			return err
		}
		inserted, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if inserted == 1 {
			return ownership.Changed(tx.ExecContext(ctx, `UPDATE requests SET updated_at = ? WHERE `+where,
				append([]any{stamp}, args...)...))
		}

		// The insert also affects no rows if the scoped parent no longer
		// exists. Apply the same predicate when looking for a prior attempt.
		err = findAttempt()
		if errors.Is(err, sql.ErrNoRows) {
			return ownership.ErrNotFound
		}
		return err
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

func (s *Store) AddNote(ctx context.Context, grant ownership.Grant, name, body string) error {
	where, args, err := grant.UnderContext(ctx, Notes)
	if err != nil {
		return err
	}
	return s.addEntry(ctx, name, body, demoNotes, `INSERT INTO internal_notes (id, request_id, author_name, body, created_at)
		SELECT ?, requests.id, ?, ?, ? FROM requests WHERE `, "", where, args)
}

func (s *Store) addEntry(ctx context.Context, name, body string, quota demoQuota, query, activity, where string, args []any) error {
	body = strings.TrimSpace(body)
	if !validText(body, MaxReply) {
		return ErrReply
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		if err := s.checkDemoRoom(ctx, tx, quota, name); err != nil {
			return demoParentRefusal(ctx, tx, where, args, err)
		}
		stamp := s.now()
		values := append([]any{newID(), name, body, stamp}, args...)
		if err := ownership.Changed(tx.ExecContext(ctx, query+where, values...)); err != nil {
			return err
		}
		// Only public replies reorder the queue. Keep the parent update
		// in this transaction with the same grant predicate and timestamp.
		if activity == "" {
			return nil
		}
		return ownership.Changed(tx.ExecContext(ctx, activity+where, append([]any{stamp}, args...)...))
	})
}
