ALTER TABLE cashback_reservations
    ADD COLUMN discount_kopecks BIGINT 
        CHECK (discount_kopecks >= 0),
    ADD COLUMN payable_kopecks BIGINT
        CHECK (payable_kopecks >= 0),
    ADD CONSTRAINT reservation_result_complete CHECK (
        (discount_kopecks IS NULL) = (payable_kopecks IS NULL)
    );