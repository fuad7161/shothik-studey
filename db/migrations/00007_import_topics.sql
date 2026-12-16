-- +goose Up
-- Imports: a topic name that is neither in the catalog nor in
-- content/topics.csv is an error unless the import was started with
-- "create new topics" ticked. Kept on the row so Commit checks the same way
-- the preview did.
ALTER TABLE imports ADD COLUMN create_topics boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE imports DROP COLUMN IF EXISTS create_topics;
