ALTER TABLE cashback_reservations
    ADD COLUMN created_at TIMESTAMPTZ;

ALTER TABLE cashback_reservations
    ALTER COLUMN created_at SET DEFAULT CURRENT_TIMESTAMP;

CREATE INDEX cashback_reservations_user_history_idx
    ON cashback_reservations (
        user_id,
        created_at DESC NULLS LAST,
        order_id DESC
    );
