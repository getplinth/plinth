# Architecture

Diagrams are [Mermaid](https://mermaid.js.org/) so they render on GitHub and live in version control.

Plinth never assumes a particular product. "Git source", "registry", "cluster" and "database" are categories, and each product is a **driver** behind one of them.

## Concepts

- **Integration**: a configured external system, such as a Gitea instance or a cluster.
- **Driver**: the code behind an integration (`gitea`, `gitlab`, `acr`, `kubernetes`, `postgres`).
- **Service bundle**: integrations combined with defaults, which developers pick by name. It holds the Git driver and parent
  group, an optional template, an optional registry, and one or more environments, each with its own cluster and, optionally,
  its own database server. It can require approval.
- **Request**: a developer's order for one application and its projects; it expands into idempotent, resumable steps.
- **Application**: the name projects are grouped under (a group in GitLab, an organisation in Gitea). It has no members.

## Components

```mermaid
flowchart LR
  subgraph Users
    A[Admin]
    D[Developer]
  end
  UI[Web UI]
  API[API server<br/>sign-in + RBAC]
  DB[(Postgres<br/>integrations, service bundles,<br/>requests, audit)]
  Q[Job queue]
  O[Orchestrator<br/>retry + resume]
  subgraph Providers
    G[GitSource]
    R[Registry]
    C[Cluster]
    S[Database]
  end
  A --> UI
  D --> UI
  UI --> API
  API --> DB
  API --> Q
  Q --> O
  O --> DB
  O --> G
  O --> R
  O --> C
  O --> S
```

## Domain model

An admin configures **integrations**, then combines them into a **service bundle** with one or more environments. A developer's **request** names an application and its projects; the service bundle decides where everything goes.

```mermaid
erDiagram
  SERVICE_BUNDLE ||--o{ ENVIRONMENT : defines
  SERVICE_BUNDLE }o--|| GITSOURCE : uses
  SERVICE_BUNDLE }o--o| REGISTRY : uses
  ENVIRONMENT }o--|| CLUSTER : "maps to"
  ENVIRONMENT }o--o| DATABASE_SERVER : "maps to"
  APPLICATION ||--o{ PROJECT : owns
  REQUEST }o--|| SERVICE_BUNDLE : "built from"
  REQUEST }o--|| APPLICATION : for
  REQUEST ||--o{ PROJECT : creates
  PROJECT ||--o{ ENVIRONMENT : "deployed to"
```

Tables are in [`internal/store/migrations`](../internal/store/migrations/0001_init.sql).

## How a request runs

Every step is idempotent and keyed by a stable name (for example `cluster/shop/dev`). State is saved after each step, so a failed request resumes from the failed step.

```mermaid
sequenceDiagram
  actor Dev as Developer
  participant API
  participant Orch as Orchestrator
  participant Git as GitSource
  participant Reg as Registry
  participant K as Cluster (per env)
  participant DBp as Database (per env)
  Dev->>API: submit request (application + projects)
  API->>API: validate, authorize, audit
  API->>Orch: enqueue request
  loop each project
    Orch->>Git: EnsureGroup, EnsureRepository (+template)
    Orch->>Reg: EnsureRepository, EnsureCredential
    loop each environment
      Orch->>K: EnsureNamespace
      opt use_db
        Orch->>DBp: EnsureDatabase
      end
      Orch->>K: EnsureSecret (registry, db)
      Orch->>Git: SetVariable (env-scoped)
    end
  end
  Orch-->>Dev: status per step (created / exists / failed)
```

### Step order

Steps run in dependency order, per project. Names are stable, which is what makes resume work.

```mermaid
flowchart TB
  G["git/group<br/>(once per application)"] --> R["git/repo/&lt;project&gt;"]
  R --> V["git/vars/&lt;project&gt;<br/>HOST, PORT"]
  V --> RR["registry/repo/&lt;project&gt;"]
  RR --> C["cluster/&lt;project&gt;/&lt;env&gt;<br/>one per environment"]
  C --> RC["registry/credential/&lt;project&gt;<br/>issue + deliver"]
  RC --> D["database/&lt;project&gt;/&lt;env&gt;<br/>only if requested, only where a server exists<br/>issue + deliver"]
```

The credential steps come after the cluster steps because they deliver into the namespaces.

### Delivering credentials

A provider hands out a secret at most once. The step that receives it delivers it to **every** destination before finishing, and never puts it in the request state.

```mermaid
flowchart LR
  I[Registry.EnsureCredential] --> S1[registry credential]
  S1 --> V1["CI variables<br/>REGISTRY_USER, REGISTRY_PASSWORD, DOCKER_AUTH"]
  I0[Registry.EnsureRepository] --> V0["CI variable<br/>REGISTRY_IMAGE (push to REGISTRY_IMAGE/name)"]
  S1 --> K1["pull secret regcred<br/>in every environment's namespace"]
  I2[Database.EnsureDatabase] --> S2[database credential]
  S2 --> V2["CI variables, environment-scoped<br/>DB_HOST_DEV ... DB_PASS_DEV"]
  S2 --> K2["secret db-credentials<br/>in that environment's namespace"]
```

#### When delivery fails

```mermaid
sequenceDiagram
  participant O as Orchestrator
  participant S as Credential step
  participant P as Provider (registry / database)
  participant D as Destinations
  O->>S: attempt 1 (state saved first)
  S->>P: EnsureCredential(Rotate=false)
  P-->>S: new secret (shown once)
  S->>D: deliver to CI variables, dev, prod
  D--xS: prod times out
  S-->>O: error (the secret is now lost)
  O->>S: attempt 2 (Attempt > 1)
  S->>P: EnsureCredential(Rotate=true)
  P-->>S: fresh secret, old one invalidated
  S->>D: deliver to ALL destinations again
  D-->>S: ok
```

The rule is simple: any attempt after the first rotates. State is saved **before** each attempt, so even a crash mid-delivery leaves a record, and the resumed run rotates instead of assuming the credential still exists. An attempt that never reached the provider rotates needlessly, which is harmless.

### What is recorded

`State.Steps` holds per-step status, error text and lifetime attempt count (for a status page). `State.Outputs` holds non-secret facts keyed `<step>.<key>` (for example `cluster/shop/dev.namespace` or `registry/credential/shop.issued`). Secrets are never in the state; a test scans every saved snapshot for them.

### Running a request again

Running the same request again, as a retry does, changes nothing: every provider call is idempotent, existing credentials are not re-issued (`...issued = false`), and developer work in repositories is never touched.

## Credentials

Drivers create credentials; the same step places them where they are used. A credential exists in memory only, is redacted when
printed or logged, and is returned only when newly created or rotated, so a re-run never silently changes a password. Plinth
never stores it.

## Names

| Thing | Name |
|---|---|
| Normalised name | lowercase, spaces removed, everything outside `a-z 0-9 _ -` removed |
| Git repository | `{parent group}/{application}/{project}` (Gitea has no parent group) |
| Namespace, the same in every cluster | `{application}-{project}` |
| ServiceAccount, Role, RoleBinding, ResourceQuota, LimitRange, NetworkPolicy | `{namespace}-sa`, `-role`, `-role-binding`, `-quota`, `-limits`, `-isolation` |
| Registry repository, scope map, token | `{application}-{project}`, then `-scope-map` and `-token` |
| Database and its user | `{application}_{project}_{environment}`, normalised |
| Secrets in the namespace | `regcred` (image pull), `db-credentials` |

## Code map

| Package | Role |
|---|---|
| `cmd/plinth` | the server and its commands |
| `cmd/plinth-demo`, `internal/demo` | simulated systems and a stand-in identity provider for `make demo` |
| `internal/api` | REST API, authorization, rate limiting (see [api.md](api.md)) |
| `internal/auth` | passwords, session tokens, OpenID Connect verification across providers |
| `internal/identity` | combines the identity providers from the environment and the control panel |
| `internal/provider` | driver contracts and registry (`GitSource`, `Registry`, `Cluster`, `Database`) |
| `internal/provider/gitea`, `gitlab`, `gitrepo` | Git hosts ([Gitea](drivers/gitea.md), [GitLab](drivers/gitlab.md)) and the shared repository code |
| `internal/provider/acr` | [Azure Container Registry](drivers/acr.md) |
| `internal/provider/kubernetes` | [Kubernetes](drivers/kubernetes.md) |
| `internal/provider/postgres` | [PostgreSQL](drivers/postgres.md) |
| `internal/onboarding` | turns a request and a service bundle into steps, and delivers credentials |
| `internal/orchestrator` | step runner with retry and resume |
| `internal/worker` | claims queued requests and runs them; renews cluster tokens |
| `internal/request`, `internal/naming`, `internal/quota` | request validation, resource names, namespace sizes |
| `internal/notify` | e-mail and webhook notifications |
| `internal/store` | PostgreSQL access, migrations, request queue |
| `internal/crypto` | encryption of integration credentials and key rotation |
| `internal/config` | environment configuration |
| `web` | React web interface, embedded in the binary |
| `deploy/helm/plinth` | Helm chart (see [deploy.md](deploy.md)) |
