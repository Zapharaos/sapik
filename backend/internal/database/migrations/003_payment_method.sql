-- How an expense was paid: card, cash, apple_pay... (empty when not said).
ALTER TABLE expenses ADD COLUMN payment_method TEXT NOT NULL DEFAULT '';
