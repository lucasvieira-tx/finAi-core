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
test: ## roda todos os testes com detector de race
	go test -race -count=1 ./...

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

.PHONY: tidy
tidy: ## organiza o go.mod
	go mod tidy

.PHONY: clean
clean: ## remove artefatos de build
	rm -rf bin coverage.out coverage.html
