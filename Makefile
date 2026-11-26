BIN_DIR    := ./bin
GOEXE      := $(shell go env GOEXE)
BIN        := $(BIN_DIR)/anti-bruteforce$(GOEXE)
CLI_BIN    := $(BIN_DIR)/abf-cli$(GOEXE)
LINT       := $(BIN_DIR)/golangci-lint$(GOEXE)
DOCKER_IMG := anti-bruteforce:develop
COMPOSE    := docker compose -f deployments/docker-compose.yaml --env-file .env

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

run:
	$(COMPOSE) up -d --build

down: .env
	$(COMPOSE) down

logs: .env
	$(COMPOSE) logs -f

test:
	go test -race -count 100 ./...

test-integration:
	go test -tags integration -count 1 ./tests/integration/...

$(LINT):
	GOBIN=$(abspath $(BIN_DIR)) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest

lint: $(LINT)
	$(LINT) run ./...

generate:
	protoc --proto_path=api \
		--go_out=internal/pb --go_opt=paths=source_relative \
		--go-grpc_out=internal/pb --go-grpc_opt=paths=source_relative \
		api/*.proto

clean:
	rm -rf $(BIN_DIR)

.PHONY: build version build-img run down logs test test-integration lint generate clean
