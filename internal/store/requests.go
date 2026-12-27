package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/backbar-dev/circuit/ownership"
)

const (
	Requests = "requests"
	Comments = "comments"
	Notes    = "internal_notes"
	Changes  = "status_changes"

	Submitted  = "submitted"
	InProgress = "in_progress"
	Resolved   = "resolved"
	Closed     = "closed"

	pageSize = 30
	MaxTitle = 120
	MaxBody  = 4000
	MaxReply = 2000
)

var Categories = []string{"maintenance", "administration", "general"}
var Priorities = []string{"low", "normal", "high"}
var Resources = []string{"", "dinghy", "keelboat", "rescue_boat", "clubroom", "boat_shed", "ramp"}

var (
	ErrAttemptChanged     = Sentence("This form already sent different details. Check Requests before starting a new form.")
	ErrTransition         = errors.New("the requested status transition is not available")
	ErrTitle              = Sentence("Enter a request title of 1 to 120 characters.")
	ErrDescription        = Sentence("Enter a description of 1 to 4,000 characters.")
	ErrCategory           = Sentence("Choose a category from the list.")
	ErrResource           = Sentence("Choose a club resource from the list.")
	ErrPriority           = Sentence("Choose a priority from the list.")
	ErrAssignee           = Sentence("Enter the volunteer’s club email address.")
	ErrAssignmentCategory = Sentence("Choose Maintenance to assign the request to a volunteer.")
	ErrReply              = Sentence("Enter a message of 1 to 2,000 characters.")
)

type Request struct {
	ID, AuthorEmail, AuthorName, Title, Body       string
	Category, Priority, Resource, Status, Assignee string
	Created, Updated                               time.Time
}

type SubmissionResult struct {
	ID      string
	Created bool
}

type Submission struct {
	Attempt                         string
	Title, Body, Category, Resource string
}

type Triage struct {
	Category, Priority, Assignee string
}

type Cursor struct {
	Updated time.Time
	ID      string
}

type Page struct {
	Requests []Request
	Next     Cursor
}

type rowScanner interface{ Scan(...any) error }

const requestFields = `requests.id, requests.author_email, requests.author_name, requests.title, requests.body,
	requests.category, requests.priority, requests.resource, requests.status, requests.created_at, requests.updated_at,
	coalesce(requests.assignee_email, '')`

const requestRows = `SELECT ` + requestFields + `
	FROM requests WHERE `

// AddRequest saves the request under its verified sender's identity.
func (s *Store) AddRequest(ctx context.Context, grant ownership.Grant, name string, in Submission) (SubmissionResult, error) {
	owner, err := grant.Owner(Requests)
	if err != nil {
		return SubmissionResult{}, err
	}
	in.Title, in.Body = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body)
	switch {
	case !validText(in.Title, MaxTitle):
		return SubmissionResult{}, ErrTitle
	case !validText(in.Body, MaxBody):
		return SubmissionResult{}, ErrDescription
	case !slices.Contains(Categories, in.Category):
		return SubmissionResult{}, ErrCategory
	case !slices.Contains(Resources, in.Resource):
		return SubmissionResult{}, ErrResource
	}
	// Bind the attempt to the original validated values, even if triage
	// later changes the category. Only the attempt identifies a retry.
	var key, fingerprint any
	if in.Attempt != "" {
		fields, err := json.Marshal([4]string{in.Title, in.Body, in.Category, in.Resource})
		if err != nil {
			return SubmissionResult{}, err
		}
		sum := sha256.Sum256(fields)
		key, fingerprint = in.Attempt, sum[:]
	}
	id, stamp := newID(), s.now()
	var result SubmissionResult
	err = s.write(ctx, func(tx *sql.Tx) error {
		findAttempt := func() error {
			var same bool
			err := tx.QueryRowContext(ctx, `SELECT id, coalesce(attempt_hash = ?, 0) FROM requests
				WHERE author_email = ? AND attempt = ?`, fingerprint, owner, key).Scan(&result.ID, &same)
			if err == nil && !same {
				return ErrAttemptChanged
			}
			return err
		}
		if s.demoGeneration != "" {
			if key != nil {
				if err := findAttempt(); !errors.Is(err, sql.ErrNoRows) {
					return err
				}
			}
			if len(owner) > demoAddressBytes || len(in.Attempt) > demoAttemptBytes {
				return ErrDemoMetadata
			}
			if err := s.checkDemoRoom(ctx, tx, demoRequests, name); err != nil {
				return err
			}
		}
		inserted, err := tx.ExecContext(ctx, `INSERT INTO requests
         (id, author_email, author_name, title, body, category, resource, created_at, updated_at, attempt, attempt_hash)
         VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
         ON CONFLICT(author_email, attempt) DO NOTHING`, id, owner, name, in.Title, in.Body, in.Category, in.Resource, stamp, stamp, key, fingerprint)
		if err != nil {
			return err
		}
		n, err := inserted.RowsAffected()
		if err != nil {
			return err
		}
		if n == 1 {
			result = SubmissionResult{ID: id, Created: true}
			return nil
		}
		err = findAttempt()
		if errors.Is(err, sql.ErrNoRows) {
			return ErrAttemptChanged
		}
		return err
	})
	if err != nil {
		return SubmissionResult{}, err
	}
	return result, nil
}

func validText(value string, max int) bool {
	return value != "" && utf8.ValidString(value) && !strings.ContainsRune(value, 0) && utf8.RuneCountInString(value) <= max
}

// ListRequests reads a bounded page of the inbox using the record scope.
func (s *Store) ListRequests(ctx context.Context, scope ownership.Scope, after Cursor, unresolved bool) (Page, error) {
	where, args, err := scope.WhereContext(ctx, Requests)
	if err != nil {
		return Page{}, err
	}
	if unresolved {
		where = "(" + where + ") AND requests.status IN ('submitted', 'in_progress')"
	}
	return s.listRequests(ctx, where, args, after)
}

func (s *Store) listRequests(ctx context.Context, where string, args []any, after Cursor) (Page, error) {
	const order = ` ORDER BY requests.updated_at DESC, requests.id DESC LIMIT ?`
	if after.ID != "" {
		where = "(" + where + ") AND (requests.updated_at, requests.id) < (?, ?)"
		args = append(args, stampTime(after.Updated), after.ID)
	}
	args = append(args, pageSize+1)
	var page Page
	rows, err := s.db.QueryContext(ctx, requestRows+where+order, args...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		item, err := scanRequest(rows)
		if err != nil {
			return page, err
		}
		page.Requests = append(page.Requests, item)
	}
	err = rows.Err()
	if len(page.Requests) > pageSize {
		page.Requests = page.Requests[:pageSize]
		last := page.Requests[pageSize-1]
		page.Next = Cursor{Updated: last.Updated, ID: last.ID}
	}
	return page, err
}

func (s *Store) Request(ctx context.Context, grant ownership.Grant) (Request, error) {
	where, args, err := grant.WhereContext(ctx, Requests, ownership.Read)
	if err != nil {
		return Request{}, err
	}
	return scanRequest(s.db.QueryRowContext(ctx, requestRows+where, args...))
}

func scanRequest(row rowScanner) (Request, error) {
	var item Request
	var created, updated string
	err := row.Scan(&item.ID, &item.AuthorEmail, &item.AuthorName, &item.Title, &item.Body,
		&item.Category, &item.Priority, &item.Resource, &item.Status, &created, &updated, &item.Assignee)
	if errors.Is(err, sql.ErrNoRows) {
		return Request{}, ownership.ErrNotFound
	}
	if err != nil {
		return Request{}, err
	}
	item.Created, err = time.Parse(time.RFC3339Nano, created)
	if err != nil {
		return Request{}, err
	}
	item.Updated, err = time.Parse(time.RFC3339Nano, updated)
	return item, err
}

// SetTriage changes the classification and current assignment atomically.
// The actor's permission comes from the request grant, never from a form.
// Assignee is only the destination of an assignment. It grants no app role.
func (s *Store) SetTriage(ctx context.Context, grant ownership.Grant, in Triage) error {
	where, args, err := grant.WhereContext(ctx, Requests, ownership.Edit)
	if err != nil {
		return err
	}
	in.Assignee = strings.TrimSpace(in.Assignee)
	if in.Assignee != "" {
		var ok bool
		in.Assignee, ok = ownership.PlainAddress(in.Assignee)
		if !ok {
			return ErrAssignee
		}
	}
	switch {
	case !slices.Contains(Categories, in.Category):
		return ErrCategory
	case !slices.Contains(Priorities, in.Priority):
		return ErrPriority
	case in.Assignee != "" && in.Category != "maintenance":
		return ErrAssignmentCategory
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		if s.demoGeneration != "" && len(in.Assignee) > demoAddressBytes {
			return demoParentRefusal(ctx, tx, where, args, ErrDemoMetadata)
		}
		var key string
		err := tx.QueryRowContext(ctx, `UPDATE requests SET category = ?, priority = ?, assignee_email = NULLIF(?, ''), updated_at = ? WHERE `+where+` RETURNING id`,
			append([]any{in.Category, in.Priority, in.Assignee, s.now()}, args...)...).Scan(&key)
		if errors.Is(err, sql.ErrNoRows) {
			return ownership.ErrNotFound
		}
		if err != nil {
			return err
		}
		if in.Assignee == "" {
			_, err = tx.ExecContext(ctx, `DELETE FROM assignments WHERE request_id = ?`, key)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO assignments (request_id, assignee_email) VALUES (?, ?)
				ON CONFLICT (request_id) DO UPDATE SET assignee_email = excluded.assignee_email`, key, in.Assignee)
		}
		return err
	})
}

// Progress moves an active request forward, or returns it to in progress
// when the work needs revisiting.
func (s *Store) Progress(ctx context.Context, grant ownership.Grant, name, next string) (Request, error) {
	return s.transition(ctx, grant, name, next)
}

// Confirm spends a sender-only grant on the state change and its audit entry.
// It returns no thread content: the sender may now hold a volunteer role that
// does not admit ordinary reads of this request.
func (s *Store) Confirm(ctx context.Context, grant ownership.Grant, name string) error {
	where, args, err := grant.WhereContext(ctx, Requests, ownership.EditOwn)
	if err != nil {
		return err
	}
	return s.write(ctx, func(tx *sql.Tx) error {
		var requestID, recipient, status string
		if err := tx.QueryRowContext(ctx, "SELECT id, author_email, status FROM requests WHERE "+where, args...).Scan(&requestID, &recipient, &status); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ownership.ErrNotFound
			}
			return err
		}
		if status != Resolved {
			return ErrTransition
		}
		if err := s.checkDemoRoom(ctx, tx, demoChanges, name); err != nil {
			return err
		}
		at := s.now()
		if err := ownership.Changed(tx.ExecContext(ctx,
			"UPDATE requests SET status = ?, updated_at = ? WHERE status = 'resolved' AND "+where,
			append([]any{Closed, at}, args...)...)); err != nil {
			return err
		}
		changeID, err := recordChange(ctx, tx, grant, ownership.EditOwn, name, Closed, at)
		if err != nil || s.observeProgress == nil {
			return err
		}
		return s.observeProgress(ctx, tx, progressChange{
			Recipient: recipient, RequestID: requestID, ChangeID: changeID, From: status, To: Closed,
		})
	})
}

// progressChange contains only the original submitter and the exact
// request and audit transition.
type progressChange struct {
	Recipient, RequestID, ChangeID, From, To string
}

func (s *Store) transition(ctx context.Context, grant ownership.Grant, name, next string) (Request, error) {
	where, args, err := grant.WhereContext(ctx, Requests, ownership.Edit)
	if err != nil {
		return Request{}, err
	}
	var item Request
	err = s.write(ctx, func(tx *sql.Tx) error {
		current, err := scanRequest(tx.QueryRowContext(ctx, requestRows+where, args...))
		if err != nil {
			return err
		}
		if !validTransition(current.Status, next, false) {
			return ErrTransition
		}
		if err := s.checkDemoRoom(ctx, tx, demoChanges, name); err != nil {
			return err
		}
		at := s.now()
		changes := append(append([]any{next, at}, args...), current.Status)
		err = ownership.Changed(tx.ExecContext(ctx, `UPDATE requests SET status = ?, updated_at = ? WHERE (`+where+`) AND status = ?`,
			changes...))
		if err != nil {
			return err
		}
		changeID, err := recordChange(ctx, tx, grant, ownership.Edit, name, next, at)
		if err != nil {
			return err
		}
		if s.observeProgress != nil {
			change := progressChange{Recipient: current.AuthorEmail, RequestID: current.ID, ChangeID: changeID, From: current.Status, To: next}
			if err := s.observeProgress(ctx, tx, change); err != nil {
				return err
			}
		}
		current.Updated, err = time.Parse(time.RFC3339Nano, at)
		current.Status = next
		item = current
		return err
	})
	return item, err
}

func validTransition(from, to string, confirming bool) bool {
	if confirming {
		return from == Resolved && to == Closed
	}
	return (from == Submitted && to == InProgress) ||
		(from == InProgress && to == Resolved) ||
		(from == Resolved && to == InProgress)
}

// recordChange inherits the parent request's edit permission and runs in
// the same transaction as the status change it logs.
func recordChange(ctx context.Context, tx *sql.Tx, grant ownership.Grant, action ownership.Action, name, status, stamp string) (string, error) {
	where, args, err := grant.WhereContext(ctx, Requests, action)
	if err != nil {
		return "", err
	}
	id := newID()
	values := append([]any{id, name, status, stamp}, args...)
	return id, ownership.Changed(tx.ExecContext(ctx, `INSERT INTO status_changes (id, request_id, author_name, status, created_at)
		SELECT ?, requests.id, ?, ?, ? FROM requests WHERE `+where, values...))
}

func stampTime(at time.Time) string { return at.UTC().Format("2006-01-02T15:04:05.000000000Z") }
