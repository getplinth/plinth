-- A line that tells people what a service bundle is for.
ALTER TABLE blueprints ADD COLUMN description text NOT NULL DEFAULT '';
