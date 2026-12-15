-- Keep the starter migration immutable. Store.Open rejects a Notes database
-- before migration. Retain the table under a distinct name so that reopening
-- a migrated Requests database cannot be mistaken for opening the starter.
ALTER TABLE notes RENAME TO retired_starter_notes;
