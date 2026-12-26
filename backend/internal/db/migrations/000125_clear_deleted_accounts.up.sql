-- Deleting an account now also clears its share slug and its role. Accounts
-- deleted before that kept both: /share/users/<name> still answered with the
-- old name in the address, and a deleted administrator was still stored as one.
DELETE FROM share_slug_aliases a
USING users u
WHERE a.entity_type = 'user' AND a.entity_id = u.id AND u.deleted_at IS NOT NULL;

UPDATE users
SET slug = NULL, role = 'user'
WHERE deleted_at IS NOT NULL AND (slug IS NOT NULL OR role <> 'user');
