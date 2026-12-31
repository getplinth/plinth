-- The API calls a "tenant" an application and a "blueprint" a service bundle.
-- Table names stay; this converts what is stored in the API's words.

UPDATE requests SET payload = (payload - 'tenant') || jsonb_build_object('application', payload->'tenant')
WHERE payload ? 'tenant';

UPDATE notification_outbox SET data = (data - 'tenant') || jsonb_build_object('application', data->'tenant')
WHERE data ? 'tenant';
UPDATE notification_outbox SET data = (data - 'blueprint') || jsonb_build_object('service_bundle', data->'blueprint')
WHERE data ? 'blueprint';

UPDATE audit_log SET action = regexp_replace(regexp_replace(action, '^tenant\.', 'application.'), '^blueprint\.', 'service_bundle.')
WHERE action LIKE 'tenant.%' OR action LIKE 'blueprint.%';
UPDATE audit_log SET detail = (detail - 'tenant') || jsonb_build_object('application', detail->'tenant')
WHERE detail ? 'tenant';
UPDATE audit_log SET detail = (detail - 'blueprint') || jsonb_build_object('service_bundle', detail->'blueprint')
WHERE detail ? 'blueprint';

-- Only the replacement values change. The keys are text searched for in the
-- template repository's files.
UPDATE blueprints SET template_vars = (
  SELECT jsonb_object_agg(key, replace(value, '{tenant}', '{application}')) FROM jsonb_each_text(template_vars))
WHERE EXISTS (SELECT 1 FROM jsonb_each_text(template_vars) WHERE value LIKE '%{tenant}%');
