.PHONY: helm-test build web test itest-app lint run up down demo

web: ## build the web interface into web/dist (embedded by the next `go build`)
	cd web && npm ci && npm run build
	touch web/dist/.gitkeep

build: web
	go build -o bin/plinth ./cmd/plinth

test:
	go test -race ./...
	cd web && npm test --silent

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
