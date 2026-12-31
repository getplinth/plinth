.PHONY: helm-test build web test itest itest-k8s itest-db itest-git itest-registry itest-app lint run up down demo

web: ## build the web interface into web/dist (embedded by the next `go build`)
	cd web && npm ci && npm run build
	touch web/dist/.gitkeep

build: web
	go build -o bin/plinth ./cmd/plinth

test:
	go test -race ./...
	cd web && npm test --silent

itest: itest-app itest-k8s itest-db itest-git itest-registry ## all integration tests (need Docker; Kubernetes and Harbor are skipped unless you provide them)

itest-k8s: ## Kubernetes driver on your own throwaway cluster; skipped unless PLINTH_TEST_CONTEXT is set
	go test -tags=integration -race -count=1 -v ./internal/provider/kubernetes/...

itest-db: ## Postgres driver on disposable containers (PLINTH_TEST_PG_VERSIONS=17,16,15)
	go test -tags=integration -race -count=1 ./internal/provider/postgres/...

itest-git: ## Gitea driver on a disposable container; GitLab driver if PLINTH_TEST_GITLAB_* are set
	go test -tags=integration -race -count=1 ./internal/provider/gitea/... ./internal/provider/gitlab/...

itest-registry: ## Harbor driver on your own test Harbor; skipped unless PLINTH_TEST_HARBOR_* are set
	go test -tags=integration -race -count=1 -v ./internal/provider/harbor/...

itest-acr: ## ACR driver on your own registry; skipped unless PLINTH_TEST_ACR_* are set
	go test -tags=integration -count=1 -v ./internal/provider/acr/...

itest-app: ## whole application (API, store, auth, worker) on a disposable PostgreSQL, fake drivers
	go test -tags=integration -race -count=1 ./internal/api/...

helm-test: ## lint and render the Helm chart with many value sets (needs helm)
	helm lint deploy/helm/plinth -f deploy/helm/plinth/ci/minimal-values.yaml
	helm lint deploy/helm/plinth -f deploy/helm/plinth/ci/full-values.yaml
	go test -count=1 ./deploy/helm/

lint:
	go vet ./...
	@test -z "$$(gofmt -l .)" || (gofmt -l .; exit 1)

demo: web ## try the web interface with simulated systems (needs Docker for PostgreSQL)
	docker compose up -d --wait postgres mailpit
	go run ./cmd/plinth-demo

up:
	docker compose up -d postgres

down:
	docker compose down

run: build
	set -a; . ./.env; set +a; ./bin/plinth
