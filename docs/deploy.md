# Deploying on Kubernetes

The Helm chart in [`deploy/helm/plinth`](../deploy/helm/plinth) runs Plinth as a small stateless Deployment. All state lives in PostgreSQL, so replicas are interchangeable and upgrades do not interrupt anyone.

```mermaid
flowchart LR
  U[Browsers] --> I[Ingress]
  I --> S[Service]
  S --> P1[Plinth pod]
  S --> P2[Plinth pod]
  P1 --> DB[(PostgreSQL)]
  P2 --> DB
  P1 -. discovery, token keys .-> IDP[Identity provider]
  U -. sign-in .-> IDP
  P1 --> X["Systems it manages<br/>Git, registry, clusters, databases"]
```

The chart does **not** run a database. Use a managed PostgreSQL or an operator, and back it up: it holds requests, service bundles and the encrypted integration settings.

## Before you install

1. **An image in a registry your cluster can pull from.** No release is published yet, so build it from this repository:

```bash
IMAGE=registry.example.com/platform/plinth   # your registry and repository
TAG=$(git rev-parse --short HEAD)
docker build -t "$IMAGE:$TAG" --build-arg VERSION="$TAG" .   # add --platform to match your nodes if they differ
docker push "$IMAGE:$TAG"
```

If the registry is private, create a pull Secret in the namespace and add `--set 'imagePullSecrets[0].name=<secret>'` to the install.

2. **A PostgreSQL database** and a user that owns it. Plinth creates its tables at start.
3. **Two Secrets** in the namespace you install into:

```bash
kubectl create namespace platform

# 32 random bytes that encrypt the integration settings. Keep a copy somewhere safe:
# without it, stored integrations cannot be read.
kubectl -n platform create secret generic plinth-master-key \
  --from-literal=master-key="$(docker run --rm "$IMAGE:$TAG" genkey)"

kubectl -n platform create secret generic plinth-database \
  --from-literal=database-url='postgres://plinth:PASSWORD@db.example.com:5432/plinth?sslmode=verify-full'
```

## Install

```bash
helm install plinth deploy/helm/plinth --namespace platform \
  --set image.repository="$IMAGE" --set image.tag="$TAG" \
  --set database.existingSecret=plinth-database \
  --set masterKey.existingSecret=plinth-master-key \
  --set ingress.enabled=true --set ingress.className=nginx \
  --set 'ingress.hosts={plinth.example.com}' \
  --set 'ingress.tls[0].secretName=plinth-tls' --set 'ingress.tls[0].hosts={plinth.example.com}'

helm test plinth --namespace platform
```

## Sign in for the first time

No identity provider is needed to start. The chart generated a password for the first administrator, `admin`, into a Secret:

```bash
kubectl -n platform get secret plinth-admin -o jsonpath='{.data.password}' | base64 -d; echo
```

Open Plinth, sign in as `admin` with it, and choose a new password when asked (the starting one is then out of date). Then, under **Sign-in**, add your company's single sign-on: any OpenID Connect provider. At the provider register Plinth as a *public client* (authorization code flow with PKCE) with the redirect URI `https://<your Plinth address>/callback`, and give the provider's administrator group. Sign in once through it as an administrator; after that you may turn password sign-in off. Details and the way back in if the provider breaks are in [the API notes](api.md#authentication-and-roles).

`helm test` checks health, the database connection, the sign-in settings, and that the API refuses anonymous callers. For anything beyond a try-out put your settings in a values file (see [`ci/full-values.yaml`](../deploy/helm/plinth/ci/full-values.yaml)).

If a required value is missing the chart stops with a sentence that says what to set, instead of installing something that crash-loops.

## Upgrade, roll back, remove

Build and push a new image as above, then:

```bash
helm upgrade plinth deploy/helm/plinth --namespace platform --reuse-values --set image.tag="$TAG"
helm rollback plinth 1 --namespace platform
helm uninstall plinth --namespace platform      # keeps your Secrets and the database
```

A new pod is started and ready before an old one stops (`maxUnavailable: 0`), a stopping pod keeps serving for a few seconds while the Service drops it (so no request lands on a closed port), a disruption budget keeps one replica through node drains, and a stopping pod hands running onboarding requests back to the queue so another replica continues them. Database migrations take a lock, so replicas starting together are safe. Plinth only moves **forward**: rolling back the chart does not undo database migrations, so only roll back to a version whose schema is compatible.

## Values

| Value | Default | Meaning |
|---|---|---|
| `admin.create`, `admin.username` | `true`, `admin` | create the first administrator at start (only on a fresh installation; an upgraded one is left alone, add an account with `plinth bootstrap-admin`); it must choose a new password at first sign-in |
| `admin.existingSecret` (+ `existingSecretKey`, default `password`) | generated | Secret with the starting password. If empty the chart generates a random one into `<release>-admin`, keeps it across upgrades and uninstalls, and prints how to read it |
| `config.forceLocalLogin` | `false` | keep password sign-in on whatever the control panel says: the way back in when an identity provider broke |
| `config.oidc.issuer`, `config.oidc.audience`, `config.oidc.name` | none | optional identity provider fixed at install, shown read-only in the control panel. Both or neither; usually better to add providers in the control panel |
| `config.oidc.adminGroup` / `groupsClaim` | `plinth-admins` / `groups` | who is an administrator |
| `config.oidc.engineerGroup` | none | who is a platform engineer |
| `config.oidc.allowHttp` | `false` | accept an `http://` issuer (testing only) |
| `config.oidc.trustUnverifiedEmail` | `false` | accept e-mail addresses the provider did not verify, to match developers to requests made for them (see [the API notes](api.md#applications)) |
| `config.workers` | `2` | onboarding requests processed at once, per replica |
| `database.existingSecret` (+ `existingSecretKey`) | required | Secret holding the PostgreSQL URL |
| `database.url` | | alternative: the chart creates the Secret (the URL is then visible in `helm get values`) |
| `config.publicUrl` | | the address people open Plinth at, for links in notifications; defaults to the first ingress host when `ingress.tls` is set |
| `notifications.smtp.host`, `.port`, `.tls`, `.from` | off, `587`, `starttls` | mail server for [notifications](api.md#notifications); `from` is required with `host` |
| `notifications.smtp.existingSecret` (+ `usernameKey`, `passwordKey`) | | Secret with the mail login, if the server needs one |
| `notifications.webhook.existingSecret` (+ `urlKey`, `signingKey`) | | Secret with the webhook address (key `url`) and optionally a signing key (key `signing-key`) |
| `notifications.allowInsecure` | `false` | allow an `http` webhook and unencrypted mail (testing only) |
| `masterKey.existingSecret` (+ `existingSecretKey`) | required | Secret holding the master key |
| `masterKey.value` | | alternative: inline (visible in `helm get values`) |
| `masterKey.previous.existingSecret` (+ `existingSecretKey`, default `master-key-previous`) | | Secret holding the former key, only while [rotating](api.md#rotating-the-master-key) |
| `replicaCount` | `2` | replicas; they share the work through the database |
| `image.repository`, `tag`, `digest` | `ghcr.io/getplinth/plinth`, appVersion | pin a `digest` for reproducible installs |
| `ingress.*` | off | class, annotations, `hosts`, `tls` |
| `networkPolicy.enabled`, `ingressFrom` | off | who may reach Plinth (egress stays open) |
| `podDisruptionBudget.*` | `minAvailable: 1`, only with 2+ replicas | node drains |
| `shutdownDelaySeconds` | `5` | a stopping pod keeps serving this long while the Service stops sending it traffic; prevents failed requests during upgrades and drains (0 disables) |
| `resources` | 100m / 128Mi, memory limit 512Mi | |
| `nodeSelector`, `tolerations`, `affinity`, `topologySpread`, `priorityClassName` | | scheduling |
| `extraEnv`, `podAnnotations`, `podLabels`, `serviceAccount.*` | | extras |

The full list, with comments, is in [`values.yaml`](../deploy/helm/plinth/values.yaml); values are type-checked by [`values.schema.json`](../deploy/helm/plinth/values.schema.json).

## What the chart does for security

- Runs as a non-root user with a read-only root filesystem, all capabilities dropped, no privilege escalation and the runtime-default seccomp profile. Only `/tmp` is writable (git copies template repositories there).
- Mounts no Kubernetes API token and creates no cluster roles or role bindings: Plinth manages other systems with the credentials in its integrations and never calls this cluster's API as itself.
- The database URL and master key reach the pod only as `secretKeyRef` environment variables. They are never written into the pod spec, and the cluster test checks that they are absent from the pod specs and logs.
- A chart-managed Secret changes the pod template when it changes, so pods roll to pick it up.
- Every object names its namespace, so the chart is safe to render with Argo CD or Flux.
- Optional NetworkPolicy limits who can reach Plinth. Outgoing traffic is deliberately not restricted: Plinth must reach your identity provider, database, Git host, registry and clusters.

## Operating it

| | |
|---|---|
| Health | `/healthz` (process up), `/readyz` (database answers). A replica that loses the database leaves the Service and is not restarted. |
| Logs | JSON on stdout. They never contain tokens, bodies, query strings or secrets. |
| Back up | the PostgreSQL database **and** the master key, separately. Either alone is useless for restoring integrations. |
| Master key | rotate without downtime, see [Rotating the master key](api.md#rotating-the-master-key): set `masterKey.previous.existingSecret`, upgrade, then `kubectl -n platform exec deploy/plinth -- plinth rekey`, check with `plinth keys`, and upgrade again without it. |
| Scaling | add replicas for availability; raise `config.workers` for more simultaneous requests. |

## Tests

| Command | What it proves |
|---|---|
| `make helm-test` | `helm lint`, then the chart is rendered with many value sets and checked as typed Kubernetes objects: what is created, hardening, how values flow through, and that every misconfiguration is refused with a clear message |
| `make helm-e2e` | installs the chart on a throwaway k3d cluster with a real database and an identity provider, then checks: both replicas ready and migrated safely, `helm test`, sign-in and roles, settings encrypted in the database, hardening inside the running pods, an upgrade with zero failed requests while a client calls the Service ten times a second (scaling to 3 and changing configuration), rollback, losing a replica, and uninstall keeping your Secrets and data |

## Not included

A bundled database, a metrics endpoint with a `ServiceMonitor`, autoscaling (replicas are for availability, not load), and a published image: set `image.repository` to where you push yours.
