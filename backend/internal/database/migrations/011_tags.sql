-- Tags of an expense (city of a road trip, occasion...): free words, as a JSON
-- array. Unlike categories, they never split the amount of an expense.
ALTER TABLE expenses ADD COLUMN tags TEXT NOT NULL DEFAULT '[]';

-- An expense now has one category at most: the first one (in the trip's order)
-- stays, the others become tags of the same name.
UPDATE expenses SET tags = (
    SELECT json_group_array(name) FROM (
        SELECT c.name FROM expense_categories ec JOIN categories c ON c.id = ec.category_id
        WHERE ec.expense_id = expenses.id
        ORDER BY c.position, c.id LIMIT -1 OFFSET 1
    )
)
WHERE id IN (SELECT expense_id FROM expense_categories GROUP BY expense_id HAVING COUNT(*) > 1);

DELETE FROM expense_categories WHERE rowid IN (
    SELECT ec.rowid FROM expense_categories ec JOIN categories c ON c.id = ec.category_id
    WHERE EXISTS (
        SELECT 1 FROM expense_categories ec2 JOIN categories c2 ON c2.id = ec2.category_id
        WHERE ec2.expense_id = ec.expense_id
          AND (c2.position < c.position OR (c2.position = c.position AND c2.id < c.id))
    )
);

CREATE UNIQUE INDEX idx_expense_categories_one ON expense_categories (expense_id);
