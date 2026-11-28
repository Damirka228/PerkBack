ALTER TABLE cashback_reservations
    DROP CONSTRAINT reservation_result_complete,
    DROP COLUMN payable_kopecks,
    DROP COLUMN discount_kopecks;