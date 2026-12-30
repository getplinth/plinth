-- Whom a platform engineer made the request for. Empty when the request is the
-- requester's own, and on requests made before this column existed.
ALTER TABLE requests ADD COLUMN developer_email text NOT NULL DEFAULT '';
