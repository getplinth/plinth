-- A third role: platform engineers request projects for developers. Only
-- password accounts can have it for now.
ALTER TABLE users DROP CONSTRAINT users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN ('admin', 'engineer', 'user'));
