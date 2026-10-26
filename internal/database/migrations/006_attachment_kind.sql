-- Label of an attachment: receipt, ticket, photo, other (empty when not said).
-- Attachments can now be PDF documents as well as pictures.
ALTER TABLE expense_images ADD COLUMN kind TEXT NOT NULL DEFAULT '';
