# finAi-core — comandos de desenvolvimento. Rode `make help` para ver todos.

VERSION := $(shell cat VERSION)
LDFLAGS := -s -w -X github.com/lucasvieira-tx/finAi-core/internal/version.Version=$(VERSION)
BIN     := bin/finai

.DEFAULT_GOAL := help

.PHONY: help
help: ## lista os comandos
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

.PHONY: build
build: ## compila o binário em bin/finai
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN) ./cmd/finai

.PHONY: run
run: ## roda o app localmente (carrega .env, se existir)
	@set -a; [ -f .env ] && . ./.env; set +a; go run -ldflags '$(LDFLAGS)' ./cmd/finai

.PHONY: test
test: ## roda todos os testes (integração usa Docker ou TEST_DATABASE_URL)
	go test -race -count=1 ./...

.PHONY: test-unit
test-unit: ## só testes de unidade (pula integração)
	go test -race -count=1 -short ./...

.PHONY: cover
cover: ## testes com relatório de cobertura (coverage.html)
	go test -count=1 -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

.PHONY: lint
lint: ## roda o golangci-lint
	golangci-lint run ./...

.PHONY: fmt
fmt: ## formata o código
	golangci-lint fmt ./...

.PHONY: sqlc
sqlc: ## regenera o código Go das queries (internal/store/postgres/sqlcgen)
	sqlc generate

.PHONY: sqlc-check
sqlc-check: ## falha se o código gerado estiver desatualizado
	sqlc diff

.PHONY: migrate-up migrate-down migrate-status
migrate-up: ## aplica migrations pendentes
	@set -a; [ -f .env ] && . ./.env; set +a; go run ./cmd/finai migrate up
migrate-down: ## desfaz a última migration
	@set -a; [ -f .env ] && . ./.env; set +a; go run ./cmd/finai migrate down
migrate-status: ## mostra o estado das migrations
	@set -a; [ -f .env ] && . ./.env; set +a; go run ./cmd/finai migrate status

.PHONY: migration
migration: ## cria arquivo de migration: make migration name=descricao
	@test -n "$(name)" || (echo "uso: make migration name=descricao" && exit 1)
	@n=$$(ls migrations/*.sql 2>/dev/null | sed 's|.*/0*\([0-9]*\)_.*|\1|' | sort -n | tail -1); \
	 f=migrations/$$(printf '%05d' $$(( $${n:-0} + 1 )))_$(name).sql; \
	 printf -- '-- +goose Up\n\n-- +goose Down\n' > $$f; echo "criado $$f"

.PHONY: up down logs db-up
up: ## sobe app + banco no Docker
	APP_VERSION=$(VERSION) docker compose up -d --build
down: ## para os containers (mantém os dados)
	docker compose down
logs: ## acompanha os logs do app
	docker compose logs -f app
db-up: ## sobe só o banco (para usar com make run)
	docker compose up -d db

.PHONY: tidy
tidy: ## organiza o go.mod
	go mod tidy

.PHONY: clean
clean: ## remove artefatos de build
	rm -rf bin coverage.out coverage.html
