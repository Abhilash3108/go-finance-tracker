-- Migration 005 — Index tuning
--
-- Every expense query filters by user_id and orders/ranges on created_at, so a
-- composite index serves both. It also covers lookups by user_id alone, which
-- makes the single-column user_id and created_at indexes redundant; dropping
-- them removes write overhead on every insert.
--
-- The refresh-token hash index was never used: /refresh looks users up by id.

CREATE INDEX IF NOT EXISTS idx_expenses_user_created
    ON expenses (user_id, created_at DESC, id DESC);

DROP INDEX IF EXISTS idx_expenses_user_id;
DROP INDEX IF EXISTS idx_expenses_created_at;
DROP INDEX IF EXISTS idx_users_refresh_token_hash;
