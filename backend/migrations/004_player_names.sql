-- Optional display names (DECISIONS.md D26). NULL means unnamed: the UI says
-- "Black" or "White". One atomic ALTER, so a failed run leaves nothing behind.
ALTER TABLE games
    ADD COLUMN black_name VARCHAR(24) NULL AFTER white_token_hash,
    ADD COLUMN white_name VARCHAR(24) NULL AFTER black_name;
