-- Members of this group are platform engineers. Empty means nobody.
ALTER TABLE oidc_providers ADD COLUMN engineer_group text NOT NULL DEFAULT '';
