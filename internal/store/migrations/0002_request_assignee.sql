-- Circuit evaluates assignment on the request itself. Preserve assignments
-- recorded by the earlier, undeployed pilot. The old table is a compatibility
-- projection; its triggers also keep an older pilot writer compatible.
-- Only the root column is used as an access predicate.
ALTER TABLE requests ADD COLUMN assignee_email TEXT;
UPDATE requests SET assignee_email = (
    SELECT assignee_email FROM assignments WHERE request_id = requests.id
);
CREATE INDEX requests_assignee_updated ON requests (assignee_email, updated_at DESC, id DESC);

CREATE TRIGGER assignment_insert AFTER INSERT ON assignments BEGIN
    UPDATE requests SET assignee_email = NEW.assignee_email WHERE id = NEW.request_id;
END;
CREATE TRIGGER assignment_update AFTER UPDATE OF assignee_email ON assignments BEGIN
    UPDATE requests SET assignee_email = NEW.assignee_email WHERE id = NEW.request_id;
END;
CREATE TRIGGER assignment_delete AFTER DELETE ON assignments BEGIN
    UPDATE requests SET assignee_email = NULL WHERE id = OLD.request_id;
END;
