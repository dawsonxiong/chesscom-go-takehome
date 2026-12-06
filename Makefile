# One command to run everything locally on Kubernetes:   make up
# Requires Docker, kind and kubectl. Every kubectl call names the kind context
# explicitly, so this never touches any other cluster you may have configured.

CLUSTER := gogame
CTX     := kind-$(CLUSTER)
NS      := gogame
KUBECTL := kubectl --context $(CTX) -n $(NS)
URL     := http://localhost:8080
# The dev API has its own port so `make dev` works while the cluster holds 8080.
DEV_API_PORT := 8081

.DEFAULT_GOAL := help
.PHONY: help up down prereqs cluster images load deploy wait status logs test smoke dev dev-prereqs

help: ## Show available targets
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F ':.*## ' '{printf "  make %-8s %s\n", $$1, $$2}'

up: prereqs cluster images load deploy wait ## Build and run the whole stack on a local kind cluster
	@echo ""
	@echo "  Go is running at $(URL)"
	@echo ""

down: ## Delete the local cluster (and its data)
	kind delete cluster --name $(CLUSTER)

prereqs:
	@for bin in docker kind kubectl; do \
	  command -v $$bin >/dev/null 2>&1 || { echo "Missing '$$bin'. See README.md > Prerequisites."; exit 1; }; \
	done
	@docker info >/dev/null 2>&1 || { echo "Docker is not running. Start Docker Desktop / OrbStack / colima and retry."; exit 1; }

cluster:
	@kind get clusters 2>/dev/null | grep -qx $(CLUSTER) \
	  || kind create cluster --config deploy/kind-config.yaml --wait 60s

images: ## Build the backend and frontend images
	docker build -t gogame-backend:dev backend
	docker build -t gogame-frontend:dev frontend

load:
	kind load docker-image gogame-backend:dev gogame-frontend:dev --name $(CLUSTER)

deploy:
	kubectl --context $(CTX) apply -k deploy/k8s
	@# Images keep the same :dev tag, so restart to pick up freshly loaded ones.
	$(KUBECTL) rollout restart deployment/backend deployment/frontend

wait:
	$(KUBECTL) rollout status statefulset/mysql --timeout=300s
	$(KUBECTL) rollout status deployment/backend --timeout=300s
	$(KUBECTL) rollout status deployment/frontend --timeout=120s
	@# Rollout status can report success a moment before a Recreate swap lands,
	@# so also wait until a request through nginx reaches the API and MySQL
	@# (an unknown game id returns the API's own 404 JSON).
	@printf "Waiting for the app to answer"; for i in $$(seq 1 60); do \
	  [ "$$(curl -s -o /dev/null -w '%{http_code}' $(URL)/api/games/ready-check)" = 404 ] && { echo " ok"; exit 0; }; \
	  printf "."; sleep 2; \
	done; echo " timed out"; exit 1

status: ## Show pods and services
	$(KUBECTL) get pods,svc,pvc

logs: ## Tail backend logs
	$(KUBECTL) logs -f deployment/backend

test: ## Run backend unit tests (rules engine)
	cd backend && go test ./...

smoke: ## Run the end-to-end API check against the running stack
	./scripts/smoke.sh $(URL)

dev: dev-prereqs ## Run MySQL, the API and the Vite dev server in one go (Ctrl-C stops them)
	docker compose up -d --wait mysql
	cd frontend && pnpm install --frozen-lockfile
	@echo ""
	@echo "  Open the Local URL Vite prints below (normally http://localhost:5173)."
	@echo "  API on :$(DEV_API_PORT), MySQL on :3306. Ctrl-C stops both servers."
	@echo ""
	cd backend && go build -o bin/server ./cmd/server
	@# exec so each PID is the server itself; Ctrl-C, or either one exiting, stops both.
	@trap 'kill $$api $$web 2>/dev/null' INT TERM EXIT; \
	  (cd backend && PORT=$(DEV_API_PORT) exec ./bin/server) & api=$$!; \
	  (cd frontend && API_PORT=$(DEV_API_PORT) exec pnpm dev) & web=$$!; \
	  while kill -0 $$api 2>/dev/null && kill -0 $$web 2>/dev/null; do sleep 1; done

dev-prereqs:
	@for bin in docker go pnpm; do \
	  command -v $$bin >/dev/null 2>&1 || { echo "Missing '$$bin'. See README.md > Prerequisites."; exit 1; }; \
	done
	@docker info >/dev/null 2>&1 || { echo "Docker is not running. Start Docker Desktop / OrbStack / colima and retry."; exit 1; }
