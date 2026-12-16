-- Older rows and non-form submissions have no attempt.
ALTER TABLE requests ADD COLUMN attempt TEXT;
ALTER TABLE requests ADD COLUMN attempt_hash BLOB;
CREATE UNIQUE INDEX requests_author_attempt ON requests (author_email, attempt);
