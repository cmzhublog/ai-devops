GO ?= go

.PHONY: setup database migrate bootstrap api worker frontend test integration
setup:
	bash scripts/setup-local.sh
database:
	docker compose --env-file .env -f deploy/compose.yaml -f deploy/compose.dev.yaml up -d --wait database
migrate:
	set -a; . ./.env; set +a; cd backend && $(GO) run ./cmd/api migrate
bootstrap:
	set -a; . ./.env; set +a; cd backend && $(GO) run ./cmd/api bootstrap
api:
	set -a; . ./.env; set +a; cd backend && $(GO) run ./cmd/api serve
worker:
	set -a; . ./.env; set +a; cd backend && $(GO) run ./cmd/worker
frontend:
	cd frontend && npm run dev
test: integration
	cd frontend && npm run check && npm run lint && npm run test && npm run build
integration:
	set -a; . ./.env; set +a; cd backend && TEST_DATABASE_URL="$$DATABASE_URL" $(GO) test -race ./...

.PHONY: deploy stop
deploy: setup
	docker compose --env-file .env -f deploy/compose.yaml up -d --build --wait
stop:
	docker compose --env-file .env -f deploy/compose.yaml -f deploy/compose.dev.yaml down

.PHONY: agent-build
agent-build:
	mkdir -p .local/agent-dist
	cd backend && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -o ../.local/agent-dist/agent-linux-amd64 ./cmd/agent
	cd backend && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -o ../.local/agent-dist/agent-linux-arm64 ./cmd/agent
	python3 scripts/agent-checksums.py
