# Kubernetes cluster driver

Driver `kubernetes` implements `provider.Cluster` for any conformant Kubernetes distribution (managed cloud, on-prem, k3s, kind...). It ports `k8s_onboard.sh` from the legacy scripts.

## Integration config

| Key | Required | Meaning |
|---|---|---|
| `server` | yes | API server URL |
| `ca_cert` | yes | PEM CA bundle. TLS verification cannot be disabled. |
| `token` | yes | Bearer token of a dedicated ServiceAccount (not cluster-admin, see below) |
| `adopt_existing` | no | `"true"` lets Plinth take over namespaces that already exist without its label (use once when migrating legacy tenants) |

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

## Differences from the legacy manifests

| Legacy | Now | Why |
|---|---|---|
| RoleBinding ServiceAccount subject had no `namespace` | set | required by the API |
| `roleRef` had no `apiGroup` | set | required by the API |
| Role had no PVC access | adds `persistentvolumeclaims`, `statefulsets`, pod logs, events and replicasets (read) | the app template ships a PVC |
| Role used the removed `extensions` API group | dropped | removed from Kubernetes |
| Tenants could not touch isolation (not granted) | still true, tested | tenants must not weaken NetworkPolicy, quota or RBAC |
| Role gives full access to Secrets | **unchanged** | the app template deploys a Secret; revisit when secrets move to an external store |

## Safety rules

- Reserved namespaces (`default`, `kube-*`, the ingress namespace) are refused. A request for tenant `kube` + project `system` cannot touch `kube-system`.
- An existing namespace without Plinth's label is refused unless `adopt_existing` is set.
- `EnsureSecret` only writes into Plinth-managed namespaces, and errors never contain secret data.
- `DeleteNamespace` only deletes Plinth-managed namespaces.

## Permissions for the ServiceAccount Plinth uses

Apply [`deploy/kubernetes/plinth-rbac.yaml`](../../deploy/kubernetes/plinth-rbac.yaml) once per cluster, then create a token for the `plinth` ServiceAccount (24 hours is a good lifetime). The ClusterRole is the minimum the integration test proved sufficient:

- namespaces: get, list, create, patch, delete
- serviceaccounts, resourcequotas, limitranges, roles, rolebindings, networkpolicies: get, create, patch
- serviceaccounts/token: create, for the `plinth` account only, in `plinth-system` (token renewal)
- secrets: create, patch (**no read**: Plinth writes credentials but never reads them back)
- roles: `escalate` and `bind`, so it can create the tenant Role without holding every permission itself

This is still a **highly privileged identity**: `escalate`/`bind` let it grant namespace permissions anywhere. Treat its token like a cluster-admin credential and keep it short-lived. A GitOps mode (commit manifests, let the cluster pull them) would remove this credential entirely.

## Token renewal

Plinth checks every five minutes, and once less than half of a token's lifetime is left it asks the cluster for a new one with
the same lifetime, stores it encrypted and records `integration.token_renewed` in the audit log.

- A cluster set up earlier needs `plinth-rbac.yaml` applied again. Until then the token is not renewed.
- If Plinth is stopped long enough for the token to expire, an administrator pastes a new one.
- A failed renewal is only logged. Tokens without an expiry date are left alone.
- **A stolen token can renew itself too.** To cut off access, delete the `plinth` ServiceAccount, apply the file again and
  enter a new token.

## Tests

| Level | Command | What it proves |
|---|---|---|
| Unit | `make test` | manifest content, guards, apply and convergence against a fake API server |
| Integration | `make itest-k8s` | everything below, on a throwaway cluster you create, authenticating as the least-privilege ServiceAccount |

The integration test checks: the RBAC manifest is sufficient (no escalation errors), first run creates and second run converges, quota values land correctly, tenant permissions via SubjectAccessReview (can deploy, PVC and Secrets; cannot change NetworkPolicy, quota or RoleBindings; cannot reach `kube-system`), the LimitRange really rejects an oversized container, secrets are written but not readable by Plinth, reserved and unmanaged namespaces are refused, and delete works.

It only runs when `PLINTH_TEST_CONTEXT` names a context containing `plinth-test`, so it cannot touch a real environment by
accident; otherwise it is skipped. With [k3d](https://k3d.io), keeping the cluster's credentials out of your usual kubeconfig:

```bash
k3d cluster create plinth-test --kubeconfig-update-default=false --kubeconfig-switch-context=false
k3d kubeconfig get plinth-test > "$HOME/.kube/plinth-test"
KUBECONFIG="$HOME/.kube/plinth-test" PLINTH_TEST_CONTEXT=k3d-plinth-test make itest-k8s
k3d cluster delete plinth-test
```

## Not covered yet

- **NetworkPolicy enforcement.** The test confirms the policy object exists; whether traffic is actually blocked depends on the cluster's CNI (kindnet and the k3s default behave differently).
- **ResourceQuota rejection** of the Nth pod and the OIDC group claims of a real identity provider.
- **Other distributions** (managed cloud clusters) and older Kubernetes versions.
