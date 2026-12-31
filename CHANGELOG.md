# Changelog

All notable changes are recorded here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the
project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Before 1.0, a minor release may contain breaking
changes; they are called out under **Changed** with how to move over.

## [Unreleased]

## [0.1.0] - 2026-12-31

First public development version. Plinth lets developers request a project and creates the Git repository, registry repository,
namespace (with RBAC, quota and network isolation) and database, delivers the credentials once, and reports progress.

### Added

- **Engine**: requests expand into idempotent, resumable steps with retry; the state is saved before each attempt, a request is
  claimed by a worker with a lease (so replicas share the queue), and credentials created for a project are redacted from
  everything stored and rotated on any retry.
- **Drivers**: Kubernetes (namespace, ResourceQuota, LimitRange, RBAC, NetworkPolicy, image pull secret), PostgreSQL
  (database and role), Gitea (organisation, repository from a template, branches, variables), GitLab (group, project from a
  template, branches, variables), Azure Container Registry (scope map and token).
  Product-neutral interfaces for Git hosts, registries, clusters and databases.
- **Only Plinth's own Git groups**: an existing GitLab group or Gitea organisation is used only if it is marked
  `managed-by-plinth`.
- **REST API and web interface**: integrations and service bundles (admin), requests with live progress, retry, and an audit
  log in names and plain words. A sidebar layout.
- **Service bundles** with a one-line description. Each environment needs its own cluster and database
  server.
- **Name checks**: a request is refused if a name it needs is used by something Plinth did not make, or if a system cannot
  be asked. The form shows *Available* or *Already taken* while the project name is typed.
- **API keys** for other systems, such as a ticketing tool: they submit and follow requests and cannot approve.
- **Approval** for sensitive service bundles, with four-eyes: nobody approves their own request.
- **Platform engineers**, a role that can request for a developer, approve, reject, retry and give up requests. Single
  sign-on can grant it.
- **Applications** as the name projects are grouped under, with no members: people see the requests they made and those made
  for them (matched by a verified e-mail address), and an application cannot have the same project twice. An application
  is a group in GitLab and an organisation in Gitea, and the request form uses those words.
- **Quota tiers** that administrators manage, validated so the cluster never receives a tier it would refuse.
- **Releasing the names** of a failed request, with a record of what was left behind.
- **Notifications** by e-mail (SMTP, STARTTLS verified) and webhook (signed), queued in the database with the change they
  report, delivered at least once with retries.
- **Sign-in** with a password out of the box (argon2id, throttled, lockout, revocable sessions), and any number of OpenID
  Connect identity providers configured in the control panel, with safeguards against locking yourself out. The first
  administrator is created at install.
- **Master key rotation** without downtime (`plinth keys`, `plinth rekey`).
- **Helm chart**: hardened, rolling upgrades without failed requests.
- **`make demo`**: the interface with simulated systems.
- Open-source project files: Apache-2.0 licence, contributing guide, security policy and release automation.

### Known limits

- Plinth cannot yet remove a project or what it created.
- Someone who may approve can approve a request an engineer made on their behalf.
- The automatic tests of GitLab and Azure Container Registry use stand-ins; tests against the real services need accounts.

[Unreleased]: https://github.com/getplinth/plinth/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/getplinth/plinth/releases/tag/v0.1.0
