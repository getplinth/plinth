# GitLab git source driver

Driver `gitlab` implements `provider.GitSource` for gitlab.com and self-managed GitLab.

It has been tested on a real GitLab. Try it on a test group before real use.

## Set up in GitLab

1. Create one parent group, for example `tenants`. On gitlab.com this is required.
2. Create an access token with the `api` scope whose user or group role can create subgroups and repositories there (Owner).
3. In Plinth, add a GitLab integration, and put the parent group in the service bundle's group field.

## Integration config

| Key | Required | Meaning |
|---|---|---|
| `base_url` | yes | instance URL; must be `https`, and the same address GitLab uses in clone links |
| `token` | yes | access token with the `api` scope |
| `ca_cert` | no | PEM certificate for a private certificate authority |
| `allow_http` | no | `"true"` permits `http://` (local testing only) |
| `adopt_existing` | no | `"true"` takes over repositories created before Plinth |

## What it creates

| Plinth | GitLab |
|---|---|
| application | subgroup of the parent group, private |
| project | repository in that subgroup, with the topic `managed-by-plinth` |
| variable | CI/CD variable of the repository, limited to one environment for database values |

A repository template is `group/name` (subgroups allowed) on the same GitLab, or an `http(s)` address.

## Known limits

- **No one is added as a member.** Members of the parent group inherit access; add anyone else in GitLab.
- **Environment variables need an environment.** A pipeline job sees `DB_PASS_DEV` only if it declares `environment: dev`.
- **Short values are not masked.** GitLab cannot hide values shorter than 8 characters. A short user name is stored unmasked; a
  short password or token is refused.
- **The first pipeline may start before the variables are set**, because copying the template is a push.
- **A public project needs a public parent group.** The application's subgroup is private.
- **Deleting may be delayed.** GitLab can keep a deleted repository for some days, and its name stays taken.

## Testing against a real GitLab

Set `PLINTH_TEST_GITLAB_URL`, `PLINTH_TEST_GITLAB_TOKEN` and `PLINTH_TEST_GITLAB_GROUP`, then run `make itest-git`. Without them
the test is skipped.
