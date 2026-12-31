-- Teams no longer have members or invitations: a team is a name that projects
-- are grouped under. Who may see a request follows from the request itself.
-- The member lists are deleted and cannot be recovered.
DROP TABLE tenant_invitations;
DROP TABLE tenant_members;

-- Invitations that were still waiting to be sent would invite to nothing.
DELETE FROM notification_outbox WHERE event_type = 'invitation.created' AND sent_at IS NULL AND dead_at IS NULL;

COMMENT ON COLUMN tenants.owner_id IS 'who created the tenant';
