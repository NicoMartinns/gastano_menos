BEGIN;

-- Legacy expenses were subtracted from income. Invert ALL expense signs to
-- preserve their financial effect, including existing negative adjustments.
UPDATE transactions SET amount = -amount WHERE type = 'EXPENSE';

-- Invalid legacy rows stop this migration atomically; review them before retrying.
ALTER TABLE transactions ADD CONSTRAINT chk_transactions_amount CHECK (
    amount <> 0 AND amount BETWEEN -99999999.99 AND 99999999.99
    AND (type = 'EXPENSE' OR amount > 0)
);

COMMIT;
