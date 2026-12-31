# Kubernetes cluster driver

Driver `kubernetes` implements `provider.Cluster` for any conformant Kubernetes distribution (managed cloud, on-prem, k3s, kind...).

## Integration config

| Key | Required | Meaning |
|---|---|---|
| `server` | yes | API server URL |
| `ca_cert` | yes | PEM CA bundle. TLS verification cannot be disabled. |
| `token` | yes | Bearer token of a dedicated ServiceAccount (not cluster-admin, see below) |
| `adopt_existing` | no | `"true"` lets Plinth take over namespaces that already exist without its label |

Per environment (service bundle): `access_prefix` (OIDC group prefix on that cluster) and `ingress_ns` (where the ingress controller runs).

## What `EnsureNamespace` applies

```mermaid
flowchart TB
  N[Namespace<br/>label managed-by=plinth] --> SA[ServiceAccount]
  N --> R[Role]
  R --> RB[RoleBinding<br/>groups + ServiceAccount]
  N --> Q[ResourceQuota<br/>from tier]
  N --> L[LimitRange<br/>from tier]
  N --> NP[NetworkPolicy<br/>same-namespace + ingress only]
```

All objects use server-side apply (field manager `plinth`), so re-running converges to the desired state and reports `created=false`.

Tenants get full access to Secrets in their namespace, because applications deploy their own. They cannot change the
NetworkPolicy, quota or role bindings.

## Safety rules

- Reserved namespaces (`default`, `kube-*`, the ingress namespace) are refused. A request for tenant `kube` + project `system` cannot touch `kube-system`.
- An existing namespace without Plinth's label is refused unless `adopt_existing` is set.
- `EnsureSecret` only writes into Plinth-managed namespaces, and errors never contain secret data.
- `DeleteNamespace` only deletes Plinth-managed namespaces.

## Permissions for the ServiceAccount Plinth uses

Apply [`deploy/kubernetes/plinth-rbac.yaml`](../../deploy/kubernetes/plinth-rbac.yaml) once per cluster, then create a token for the `plinth` ServiceAccount (24 hours is a good lifetime). The ClusterRole holds only what the driver needs:

- namespaces: get, list, create, patch, delete
- serviceaccounts, resourcequotas, limitranges, roles, rolebindings, networkpolicies: get, create, patch
- serviceaccounts/token: create, for the `plinth` account only, in `plinth-system` (token renewal)
- secrets: create, patch (**no read**: Plinth writes credentials but never reads them back)
- roles: `escalate` and `bind`, so it can create the tenant Role without holding every permission itself

This is still a **highly privileged identity**: `escalate`/`bind` let it grant namespace permissions anywhere. Treat its token like a cluster-admin credential and keep it short-lived.

## Token renewal

Plinth checks every five minutes, and once less than half of a token's lifetime is left it asks the cluster for a new one with
the same lifetime, stores it encrypted and records `integration.token_renewed` in the audit log.

- A cluster set up earlier needs `plinth-rbac.yaml` applied again. Until then the token is not renewed.
- If Plinth is stopped long enough for the token to expire, an administrator pastes a new one.
- A failed renewal is only logged. Tokens without an expiry date are left alone.
- **A stolen token can renew itself too.** To cut off access, delete the `plinth` ServiceAccount, apply the file again and
  enter a new token.
