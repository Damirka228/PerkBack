DROP INDEX cashback_reservations_user_history_idx;

ALTER TABLE cashback_reservations
    DROP COLUMN created_at;
