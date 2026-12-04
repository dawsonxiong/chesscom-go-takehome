-- games: one row per game. The move log (moves) is the source of truth for
-- board state; status/winner/result here are derived from replaying it and are
-- kept for querying and for humans inspecting the database.
CREATE TABLE IF NOT EXISTS games (
    id               VARCHAR(16)  NOT NULL,
    board_size       TINYINT UNSIGNED NOT NULL,
    komi             DECIMAL(4,1) NOT NULL,
    status           ENUM('waiting','active','scoring','finished') NOT NULL,
    -- SHA-256 of each seat's secret token; the token itself is never stored.
    black_token_hash BINARY(32)   NOT NULL,
    white_token_hash BINARY(32)   NULL,
    -- Scoring-phase agreement state (mutable, so not part of the move log).
    dead_stones      JSON         NOT NULL,
    black_accepted   BOOLEAN      NOT NULL DEFAULT FALSE,
    white_accepted   BOOLEAN      NOT NULL DEFAULT FALSE,
    winner           ENUM('black','white') NULL,
    result           VARCHAR(16)  NULL,
    end_reason       ENUM('score','resign') NULL,
    created_at       DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    updated_at       DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
    PRIMARY KEY (id),
    KEY idx_games_status_updated (status, updated_at)
);

-- moves: append-only log. (game_id, move_number) as primary key makes a
-- duplicate or out-of-order write impossible even if application checks fail.
CREATE TABLE IF NOT EXISTS moves (
    game_id     VARCHAR(16)       NOT NULL,
    move_number SMALLINT UNSIGNED NOT NULL,
    color       ENUM('black','white') NOT NULL,
    kind        ENUM('play','pass','resign','resume') NOT NULL,
    x           TINYINT UNSIGNED  NULL,
    y           TINYINT UNSIGNED  NULL,
    created_at  DATETIME(3)       NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
    PRIMARY KEY (game_id, move_number),
    CONSTRAINT fk_moves_game FOREIGN KEY (game_id) REFERENCES games (id) ON DELETE CASCADE
);
