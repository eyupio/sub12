-- Every write that follows a target into the feed looks its rows up by
-- target_id: deleting a score card or a post, editing a post, cancelling a
-- review request, and the reopen guard on event results. No index led with
-- that column, so each one read the whole activities table, the
-- fastest-growing table in the schema. target_id is a UUID, so on its own it
-- is as selective as adding target_type and type would be.
CREATE INDEX IF NOT EXISTS idx_activities_target ON activities (target_id) WHERE target_id IS NOT NULL;
