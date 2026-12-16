CREATE TABLE requests (
    id TEXT PRIMARY KEY,
    author_email TEXT NOT NULL,
    author_name TEXT NOT NULL,
    title TEXT NOT NULL CHECK (length(title) BETWEEN 1 AND 120),
    body TEXT NOT NULL CHECK (length(body) BETWEEN 1 AND 4000),
    category TEXT NOT NULL CHECK (category IN ('maintenance', 'administration', 'general')),
    priority TEXT NOT NULL DEFAULT 'normal' CHECK (priority IN ('low', 'normal', 'high')),
    resource TEXT NOT NULL CHECK (resource IN ('', 'dinghy', 'keelboat', 'rescue_boat', 'clubroom', 'boat_shed', 'ramp')),
    status TEXT NOT NULL DEFAULT 'submitted' CHECK (status IN ('submitted', 'in_progress', 'resolved', 'closed')),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE INDEX requests_updated ON requests (updated_at DESC, id DESC);
CREATE INDEX requests_author_updated ON requests (author_email, updated_at DESC, id DESC);
CREATE INDEX requests_unresolved ON requests (updated_at DESC, id DESC) WHERE status IN ('submitted', 'in_progress');

CREATE TABLE assignments (
    request_id TEXT PRIMARY KEY REFERENCES requests (id),
    assignee_email TEXT NOT NULL
);

CREATE INDEX assignments_assignee ON assignments (assignee_email, request_id);

CREATE TABLE comments (
    id TEXT PRIMARY KEY,
    request_id TEXT NOT NULL REFERENCES requests (id),
    author_name TEXT NOT NULL,
    body TEXT NOT NULL CHECK (length(body) BETWEEN 1 AND 2000),
    created_at TEXT NOT NULL
);
CREATE INDEX comments_thread ON comments (request_id, created_at, id);

CREATE TABLE internal_notes (
    id TEXT PRIMARY KEY,
    request_id TEXT NOT NULL REFERENCES requests (id),
    author_name TEXT NOT NULL,
    body TEXT NOT NULL CHECK (length(body) BETWEEN 1 AND 2000),
    created_at TEXT NOT NULL
);
CREATE INDEX internal_notes_thread ON internal_notes (request_id, created_at, id);

CREATE TABLE status_changes (
    id TEXT PRIMARY KEY,
    request_id TEXT NOT NULL REFERENCES requests (id),
    author_name TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('submitted', 'in_progress', 'resolved', 'closed')),
    created_at TEXT NOT NULL
);
CREATE INDEX status_changes_thread ON status_changes (request_id, created_at, id);
