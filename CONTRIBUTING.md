# Contributing to Plinth

## Set up

You need Go (the version in `go.mod`), Node 26 for the web interface, and Docker for the integration tests. `helm` is needed for the
chart tests, and `k3d` or `kind` to create a cluster for the Kubernetes test.

```bash
git clone https://github.com/getplinth/plinth && cd plinth
make test          # Go and web unit tests: fast, no Docker
make demo          # the interface with simulated systems, to look around
```

The web interface lives in `web/` (`cd web && npm ci && npm run dev` proxies to `make demo`). Where the code is:
[docs/architecture.md](docs/architecture.md#code-map).

## Test commands

| Command | What it checks |
|---|---|
| `make lint` | `go vet` and `gofmt` |
| `make test` | Go and web unit tests |
| `make helm-test` | the Helm chart (needs `helm`) |
| `make itest-app` | the whole application on a disposable PostgreSQL (needs Docker) |
| `make itest` | all tests against real systems; run it if you change a driver (needs Docker) |

The [Kubernetes driver test](docs/drivers/kubernetes.md#tests) needs a cluster you provide and is **skipped** without one, so a
passing run does not mean it ran. The GitLab and Azure Container Registry
tests against the real services also need your own accounts (see their driver pages).

## Writing a driver

A driver implements one of the interfaces in `internal/provider` (`GitSource`, `Registry`, `Cluster`, `Database`) and registers
itself under a name. Read an existing one first (`internal/provider/gitea` is a small example) and the page for it in
[docs/drivers](docs/drivers). A new driver comes with:

1. the implementation, with its configuration keys validated up front and `Validate` checking the connection;
2. **an integration test against a real instance**, disposable or provided by whoever runs it, run by a `make itest-...` target that `make itest` includes, plus unit tests for what needs no instance;
3. a documentation page like the existing ones: configuration keys, how Plinth's concepts map onto the system's, the
   permissions the account needs, and what is not supported;
4. idempotency and ownership handled as in the other drivers: it only takes over what it created unless the administrator
   asked it to adopt existing objects.
