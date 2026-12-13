-- +goose Up
-- Supabase publishes every table in the "public" schema through its Data API
-- (PostgREST), using the anon key that is visible to anyone. shothik. never
-- uses that API: the Go server talks to Postgres directly as the table owner.
-- Turning on Row Level Security with NO policies makes the Data API see and
-- change nothing, while the owner (our server) is unaffected.
-- Locally (plain Postgres) this is harmless. New tables: add them here too.
-- +goose StatementBegin
DO $$
DECLARE t record;
BEGIN
  FOR t IN SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
           WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
  LOOP
    EXECUTE format('ALTER TABLE public.%I ENABLE ROW LEVEL SECURITY', t.relname);
  END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
DECLARE t record;
BEGIN
  FOR t IN SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
           WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')
  LOOP
    EXECUTE format('ALTER TABLE public.%I DISABLE ROW LEVEL SECURITY', t.relname);
  END LOOP;
END $$;
-- +goose StatementEnd
