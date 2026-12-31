<p align="center"><img src="docs/img/plinth.svg" alt="" width="72"></p>

# Plinth

**Self-service project onboarding for platform teams.** A developer fills in one form. Plinth creates the Git
repository (from your golden template), the container registry repository, the Kubernetes namespace (with RBAC, quota and
network isolation) and the database, delivers the credentials to the pipeline and the namespace, and shows progress as it goes.

[![ci](https://github.com/getplinth/plinth/actions/workflows/ci.yml/badge.svg)](https://github.com/getplinth/plinth/actions/workflows/ci.yml)
[![licence: Apache-2.0](https://img.shields.io/badge/licence-Apache--2.0-blue.svg)](LICENSE)
![status: pre-1.0](https://img.shields.io/badge/status-pre--1.0-orange.svg)

> **Status: pre-1.0.** It works and has been tried by hand with GitLab, Gitea, Azure Container Registry, Kubernetes and
> PostgreSQL. The API, configuration and schema can still change before 1.0; breaking changes are listed in the [changelog](CHANGELOG.md).
> It holds administrative credentials, so read [SECURITY.md](SECURITY.md) before you run it for real.

```mermaid
flowchart LR
  D["Developer<br/>fills in one form"] --> P["Plinth"]
  A["Platform admin<br/>connects systems,<br/>defines service bundles"] --> P
  P --> G["Git host<br/>repository from a template"]
  P --> R["Registry<br/>repository and token"]
  P --> K["Kubernetes<br/>namespace, RBAC, quota,<br/>network policy"]
  P --> B["Database<br/>role and database"]
  P -. "credentials" .-> V["CI variables and<br/>namespace Secrets"]
```

## Screenshots

Taken from the demo, which simulates the connected systems.

| A developer asks for a project | An approver decides |
|---|---|
| ![The new request form](docs/img/new-request.png) | ![A request waiting for approval](docs/img/approvals.png) |

| Every step is shown | An administrator connects systems |
|---|---|
| ![A finished request with its steps](docs/img/request.png) | ![The integrations page](docs/img/integrations.png) |

## What you get

- **Idempotent and resumable.** A failed request keeps what it finished, and a retry continues from the step that failed.
- **Careful with secrets.** Credentials of the systems you connect are encrypted at rest. Credentials created for a project are
  delivered once and never stored.
- **Control.** Approval for sensitive service bundles (nobody approves their own request), quota sizes, an audit log, and
  notifications by e-mail and webhook.
- **Sign-in** with passwords out of the box, or any OpenID Connect provider.

## Supported systems

| | Supported | Not yet |
|---|---|---|
| Git host | [Gitea](docs/drivers/gitea.md), [GitLab](docs/drivers/gitlab.md) | GitHub, Bitbucket |
| Registry | [Azure Container Registry](docs/drivers/acr.md) | Harbor, ECR, Artifact Registry |
| Cluster | [Kubernetes](docs/drivers/kubernetes.md) (any distribution) | |
| Database | [PostgreSQL](docs/drivers/postgres.md) | MySQL / MariaDB |

Projects and what was created for them cannot yet be removed from Plinth.

## Try it

You need Docker, Go and Node.

```bash
make demo      # the real interface with simulated systems
```

Open <http://127.0.0.1:8080> and sign in as **Alice** or **Bob** (developers) or **Root** or **Ada** (administrators), or with
the password account `admin`, whose first password is printed in the terminal. The demo talks to no real system.

Things to try: ask for a project in the `regulated` service bundle as Alice and approve it as Root; use an application name
containing `fail` to see a failure and retry it. E-mails the demo sends are at <http://127.0.0.1:8025>.

## Install on Kubernetes

Each release publishes a container image and a Helm chart to `ghcr.io`:

```bash
helm install plinth oci://ghcr.io/getplinth/charts/plinth --version 0.1.0 --namespace platform \
  --set database.existingSecret=plinth-database \
  --set masterKey.existingSecret=plinth-master-key
```

You bring a PostgreSQL database and two Secrets; the chart creates the first administrator and prints how to sign in. No identity
provider is needed to start. [docs/deploy.md](docs/deploy.md) covers creating the two Secrets.

## Documentation

- [Deploying on Kubernetes](docs/deploy.md)
- [Configuration, API and operation](docs/api.md), and [API keys](docs/api-keys.md) for other systems
- [Architecture](docs/architecture.md): how a request runs, the names it creates and where the code is
- Drivers: [GitLab](docs/drivers/gitlab.md), [Gitea](docs/drivers/gitea.md), [Azure Container Registry](docs/drivers/acr.md), [Kubernetes](docs/drivers/kubernetes.md), [PostgreSQL](docs/drivers/postgres.md)

## Contributing and security

To set up and test a change, read [CONTRIBUTING.md](CONTRIBUTING.md). Ask questions in
[Discussions](https://github.com/getplinth/plinth/discussions). Report vulnerabilities **privately**, as described in
[SECURITY.md](SECURITY.md).

## Licence

Apache License 2.0, see [LICENSE](LICENSE) and [NOTICE](NOTICE). Third-party components, including the bundled fonts, are listed
in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
