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
