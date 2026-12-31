# Gitea git source driver

Driver `gitea` implements `provider.GitSource` for Gitea and compatible forks such as Forgejo. The [GitLab driver](gitlab.md) implements the same interface.

## Integration config

| Key | Required | Meaning |
|---|---|---|
| `base_url` | yes | instance URL; must be `https` |
| `token` | yes | access token able to create organizations and repositories and write Actions secrets/variables |
| `ca_cert` | no | PEM CA bundle for a private CA |
| `allow_http` | no | `"true"` permits `http://` (local testing only) |
| `adopt_existing` | no | `"true"` takes over repositories created before Plinth |

The `git` binary must be on the `PATH` (the Docker image includes it).

## Mapping of the generic concepts

| Plinth | Gitea | Note |
|---|---|---|
| `GroupSpec` (tenant) | organization | Gitea has no nested groups, so `GroupSpec.Parent` is ignored |
| `RepoSpec` | repository in that organization | |
| `VariableSpec` | Actions variable, or Actions secret when `Masked`/`File` | Gitea has no environment scoping and no file variables; `Scope` is ignored (per-env keys such as `DB_HOST_DEV` already differ) and `File` values are stored as-is |

## What `EnsureRepository` does

```mermaid
flowchart TB
  V[Validate names and template reference<br/>before creating anything] --> G{repo exists?}
  G -- no --> C[create repo<br/>tag managed-by-plinth]
  G -- "yes, unmanaged" --> A{adopt_existing?}
  A -- no --> X[refuse]
  A -- yes --> M[add managed tag]
  G -- "yes, managed" --> E
  C --> E{repo empty and<br/>template given?}
  M --> E
  E -- yes --> P[clone template, all branches<br/>apply variables, push branches and tags<br/>wait until Gitea reports content]
  E -- no --> B
  P --> B[create missing extra branches<br/>from the default branch]
  B --> O[outputs: created, populated, urls]
```

Population is keyed on "the repository is empty", not on "was just created". A crash between creating and populating is therefore repaired by the next attempt, and a repository that already has content is never modified.

## Safety rules

- Repositories Plinth creates carry the topic `managed-by-plinth`. Variables and secrets are only written to, and repositories only deleted from, managed repositories.
- The instance token is sent to the Gitea host only, in an HTTP header supplied through the environment, never in a URL or process arguments. A template hosted elsewhere is cloned anonymously.
- Template references are `owner/name` on the same instance or an `http(s)` URL without credentials; `file://`, `ssh://` and `ext::` are refused, and git's allowed protocols are restricted to http(s).
- Template variables are replaced literally (no regular expressions or shell). Binary files, symlinks and files over 1 MiB are skipped. Only tracked files are touched, never `.git`.
- Errors and logs never contain the token or variable values.

## Known limits

- The driver only copies what the template contains, so a Gitea template needs Gitea Actions workflow files.
- No environment-scoped variables and no file-type variables (see mapping).
- No repository membership or team management yet. Access to workloads is granted in the cluster through the OIDC group binding.

## Tests

`make itest-git` starts a disposable `gitea/gitea` container (override with `PLINTH_TEST_GITEA_VERSIONS`), creates an admin and token, builds a template with two branches, a tag and a binary file, and verifies: organization created once, population of all branches and tags with substitution (binary untouched), extra branches, re-runs that never touch developer work, recovery of a half-created repository, refusal and adoption of pre-existing repositories, variable and secret upserts, no token or secret in errors, and idempotent delete. The container is removed afterwards.
