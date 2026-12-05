-- The creator may now take either colour (DECISIONS.md D22), so either seat
-- can be the open one. MODIFY is idempotent, so this is safe to re-run.
ALTER TABLE games MODIFY black_token_hash BINARY(32) NULL;
