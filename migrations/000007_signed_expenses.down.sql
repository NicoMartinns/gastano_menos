BEGIN;
ALTER TABLE transactions DROP CONSTRAINT chk_transactions_amount;
-- Restore the previous convention, including refunds as negative expenses.
UPDATE transactions SET amount = -amount WHERE type = 'EXPENSE';
COMMIT;
