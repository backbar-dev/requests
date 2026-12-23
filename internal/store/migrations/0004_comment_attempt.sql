-- Older rows and non-form comments have no attempt.
ALTER TABLE comments ADD COLUMN attempt BLOB;
CREATE UNIQUE INDEX comments_request_attempt ON comments (request_id, attempt);
