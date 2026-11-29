# Common tasks. Run `make help` to list them.
# Use locally-installed Go + tools even if your shell PATH isn't updated yet.
export PATH := $(HOME)/.local/go/bin:$(HOME)/go/bin:$(PATH)

.DEFAULT_GOAL := help
.PHONY: help tools gen lint test build up down logs ps smoke client

help: ## Show this help
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*## "}{printf "  make %-8s %s\n", $$1, $$2}'

tools: ## Install buf, protoc plugins and grpcurl into ~/go/bin
	go install github.com/bufbuild/buf/cmd/buf@latest
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
	go install github.com/fullstorydev/grpcurl/cmd/grpcurl@latest

gen: ## Regenerate Go code from proto/ into gen/go/
	buf generate

lint: ## Lint protos and Go code
	buf lint
	go vet ./...

test: ## Run unit tests
	go test ./...

build: ## Compile all Go programs (sanity check)
	go build ./...

up: ## Build images and start the stack in the background
	docker compose up -d --build

down: ## Stop and remove the stack
	docker compose down

logs: ## Follow logs from all containers
	docker compose logs -f

ps: ## Show running containers
	docker compose ps

smoke: ## End-to-end checks through the gateway (stack must be up)
	./scripts/smoke.sh

client: ## Run the demo Go client against the gateway
	go run ./cmd/client
