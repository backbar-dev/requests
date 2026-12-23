-- Older rows and non-form comments have no attempt.
ALTER TABLE comments ADD COLUMN attempt_author TEXT;
ALTER TABLE comments ADD COLUMN attempt TEXT;
CREATE UNIQUE INDEX comments_request_author_attempt ON comments (request_id, attempt_author, attempt);
