-- A participant who is an account is no longer opened by the browsers that
-- used their link: only the account sees their personal expenses.
DELETE FROM session_participants WHERE participant_id IN (SELECT id FROM participants WHERE user_id IS NOT NULL);
