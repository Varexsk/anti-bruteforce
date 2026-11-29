BIN_DIR    := ./bin
GOEXE      := $(shell go env GOEXE)
BIN        := $(BIN_DIR)/anti-bruteforce$(GOEXE)
CLI_BIN    := $(BIN_DIR)/abf-cli$(GOEXE)
LINT       := $(BIN_DIR)/golangci-lint$(GOEXE)
DOCKER_IMG := anti-bruteforce:develop
COMPOSE    := docker compose -f deployments/docker-compose.yaml --env-file .env

# Переменные POSTGRES_* берутся из .env — DSN для локальных тестов всегда совпадает с БД из compose.
-include .env
DB_DSN ?= postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@localhost:$(POSTGRES_EXPOSE_PORT)/$(POSTGRES_DB)?sslmode=disable

GIT_HASH   := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_DATE := $(shell date -u +%Y-%m-%dT%H:%M:%S)
LDFLAGS    := -X main.release=develop -X main.buildDate=$(BUILD_DATE) -X main.gitHash=$(GIT_HASH)

build:
	go build -v -o $(BIN) -ldflags "$(LDFLAGS)" ./cmd/anti-bruteforce
	go build -v -o $(CLI_BIN) -ldflags "$(LDFLAGS)" ./cmd/abf-cli

version: build
	$(BIN) version

build-img:
	docker build --build-arg=LDFLAGS="$(LDFLAGS)" -t $(DOCKER_IMG) -f build/Dockerfile .

.env:
	cp .env.example .env

run: .env
	$(COMPOSE) up -d --build

db-up: .env
	$(COMPOSE) up -d --build postgres migrate

run-local: build .env
	POSTGRES_PASSWORD=$(POSTGRES_PASSWORD) POSTGRES_PORT=$(POSTGRES_EXPOSE_PORT) \
		$(BIN) -config ./configs/config.yaml

down: .env
	$(COMPOSE) down

logs: .env
	$(COMPOSE) logs -f

test:
	go test -race -count 100 ./...

COMPOSE_TEST := docker compose -p anti-bruteforce-test -f deployments/docker-compose.yaml \
	-f deployments/docker-compose.test.yaml --env-file .env

test-integration: .env
	$(COMPOSE_TEST) build
	$(COMPOSE_TEST) run --rm -T integration-tests; \
	code=$$?; \
	if [ $$code -ne 0 ]; then $(COMPOSE_TEST) logs anti-bruteforce; fi; \
	$(COMPOSE_TEST) down -v --remove-orphans; \
	exit $$code

test-db:
	TEST_DSN="$(DB_DSN)" go test -race -count 1 ./internal/storage/...

$(LINT):
	GOBIN=$(abspath $(BIN_DIR)) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest

lint: $(LINT)
	$(LINT) run ./...

generate:
	go generate ./...

clean:
	rm -rf $(BIN_DIR)

.PHONY: build version build-img run db-up down logs test test-integration test-db lint generate clean run-local
