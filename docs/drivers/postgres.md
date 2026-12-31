# PostgreSQL database driver

Driver `postgres` implements `provider.Database`.

## Integration config

| Key | Required | Meaning |
|---|---|---|
| `host` | yes | server hostname |
| `port` | no | default 5432 |
| `admin_user` | yes | role with `CREATEDB` and `CREATEROLE` (or superuser / the managed-service equivalent) |
| `admin_password` | yes | stored encrypted, never logged |
| `admin_database` | no | maintenance database, default `postgres` |
| `sslmode` | no | `verify-full` (default), `require` (encrypts, does not verify the server), `disable` |
| `ca_cert` | no | PEM CA bundle for `verify-full` |
| `adopt_existing` | no | `"true"` takes over roles and databases created before Plinth |

PostgreSQL 13 or newer is required (`DROP DATABASE ... WITH (FORCE)`). On PostgreSQL 16+ a non-superuser admin must also be allowed to `SET ROLE` to the tenant roles it creates; a superuser or managed-service superuser role always works.

## What `EnsureDatabase` does

```mermaid
flowchart TB
  N[CheckName<br/>strict allow-list + reserved names] --> R{role exists?}
  R -- no --> R1[CREATE ROLE<br/>no superuser / createdb / createrole<br/>comment: credential-pending]
  R -- "yes, unmanaged" --> A{adopt_existing?}
  A -- no --> X[refuse]
  A -- yes --> R2[mark managed]
  R -- yes, managed --> D
  R1 --> D{database exists?}
  R2 --> D
  D -- no --> D1[CREATE DATABASE<br/>OWNER = tenant role]
  D -- "yes, unmanaged" --> A2{adopt_existing?}
  A2 -- no --> X
  A2 -- yes --> D2[ALTER OWNER, mark managed]
  D -- yes, managed --> I
  D1 --> I[REVOKE ALL FROM PUBLIC<br/>GRANT CONNECT to tenant]
  D2 --> I
  I --> P{pending or Rotate?}
  P -- yes --> P1[generate password<br/>ALTER ROLE, clear pending<br/>return Credential]
  P -- no --> P2[no credential returned]
```

## Safety rules

- Names must match `^[a-z0-9][a-z0-9_-]{0,62}$` and cannot be `postgres`, `public`, `template0/1`, `pg_*` or the admin role. Dashes are allowed and are safe because every use is quoted.
- Tenant roles are created `NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS`. Adopting a role that already has any of those privileges is refused.
- Plinth only alters or drops roles and databases carrying its comment marker (`managed-by:plinth`). `DeleteDatabase` refuses anything else.
- Errors never contain passwords or SQL statements.

## Known limits

- **Metadata visibility.** PostgreSQL lets every role connect to the shared maintenance database (`postgres`) and read the shared catalogs, so a tenant can list database and role *names* of other tenants (not their data: connecting to another tenant's database is revoked). Plinth does not change the maintenance database because other users of the server depend on it. Use a dedicated server per trust boundary if names are sensitive.

If a credential is issued and the process dies **before it is delivered**, the password is lost (Plinth never stores it). Plinth therefore delivers in the same step and, when a retry follows a failed delivery, calls `EnsureDatabase` with `Rotate: true`.

## Tests

`make itest-db` starts disposable `postgres:17`, `16` and `15` containers (override with `PLINTH_TEST_PG_VERSIONS`), runs the full suite on each in parallel and removes them. It verifies: a working first credential, creating tables in `public`, no password change on re-run, rotation, tenant isolation (tenant B cannot connect to A's database), minimal role privileges, hostile names, adoption of a pre-existing role and database, recovery of a half-created role, no password leakage in errors, and idempotent delete.
