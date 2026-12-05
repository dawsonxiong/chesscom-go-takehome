-- Undo with consent (DECISIONS.md D23). An accepted undo is logged as a move;
-- the open request is transient state beside the log, like scoring acceptance.
-- MODIFY is idempotent; the ADDs are one atomic ALTER, so a failed run leaves
-- nothing half-applied.
ALTER TABLE moves MODIFY kind ENUM('play','pass','resign','resume','undo') NOT NULL;
ALTER TABLE games
    ADD COLUMN undo_requested_by ENUM('black','white') NULL AFTER white_accepted,
    ADD COLUMN undo_declined     BOOLEAN NOT NULL DEFAULT FALSE AFTER undo_requested_by;
