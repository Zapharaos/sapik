-- An expense paid by its only beneficiary is personal: visible to that
-- participant only and left out of the shared figures.
ALTER TABLE expenses ADD COLUMN personal INTEGER NOT NULL DEFAULT 0;

UPDATE expenses SET personal = 1
WHERE type = 'expense'
  AND (SELECT COUNT(*) FROM expense_shares s WHERE s.expense_id = expenses.id) = 1
  AND (SELECT s.participant_id FROM expense_shares s WHERE s.expense_id = expenses.id) = expenses.paid_by;
