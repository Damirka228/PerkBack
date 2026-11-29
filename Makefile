.DEFAULT_GOAL := help

GO ?= go
PROTOC ?= protoc
CONFIG ?= services/benefit-service/configs/local.yaml

.PHONY: help run demo build fmt fmt-check vet test test-postgres test-kafka check proto

help:
	@printf '%s\n' \
		'make run        - Run benefit-service (HTTP + gRPC)' \
		'make demo       - Demonstrate concurrent reservations on the running local stack' \
		'make build      - Check that all Go packages build' \
		'make fmt        - Format Go files' \
		'make fmt-check  - Check Go formatting without changing files' \
		'make vet        - Run go vet' \
		'make test       - Run Go tests' \
		'make test-postgres - Run PostgreSQL integration tests (requires TEST_DATABASE_URL)' \
		'make test-kafka    - Run Kafka integration tests (requires TEST_KAFKA_BROKERS)' \
		'make check      - Run formatting, vet, tests and build checks' \
		'make proto      - Generate Go code from benefit.proto and rules.proto'

run:
	$(GO) run ./services/benefit-service/cmd/server -config "$(CONFIG)"

demo:
	$(GO) run ./cmd/demo

build:
	$(GO) build ./...

fmt:
	gofmt -w .

fmt-check:
	@files=$$(gofmt -l .) || exit $$?; \
	if [ -n "$$files" ]; then \
		printf '%s\n' "$$files"; \
		exit 1; \
	fi

vet:
	$(GO) vet ./...

test:
	$(GO) test ./...

test-postgres:
	@: "$${TEST_DATABASE_URL:?Set TEST_DATABASE_URL to run PostgreSQL integration tests}"
	$(GO) test -race -count=1 -v \
		./services/benefit-service/internal/storage/tests \
		./services/rules-service/internal/storage/tests \
		./services/rules-service/internal/worker/tests \
		./services/user-service/internal/storage/tests

test-kafka:
	@: "$${TEST_KAFKA_BROKERS:?Set TEST_KAFKA_BROKERS to run Kafka integration tests}"
	$(GO) test -race -count=1 -v ./services/benefit-service/internal/consumer/kafka/tests

check: fmt-check vet test build

proto:
	mkdir -p gen/go
	$(PROTOC) -I api/proto \
		--go_out=gen/go --go_opt=paths=source_relative \
		--go-grpc_out=gen/go --go-grpc_opt=paths=source_relative \
		benefit/v1/benefit.proto \
		rules/v1/rules.proto \
		user/v1/user.proto

migrate-up:
	@. ./.env && \
		migrate -path services/rules-service/migrations \
			-database "$$RULES_DATABASE_URL" up

migrate-down:
	@. ./.env && \
		migrate -path services/rules-service/migrations \
			-database "$$RULES_DATABASE_URL" down 1
.PHONY: migrate-up migrate-down

benefit-migrate-up:
	@. ./.env && \
		migrate -path services/benefit-service/migrations \
			-database "$${BENEFIT_DATABASE_URL:?BENEFIT_DATABASE_URL is required}" up

benefit-migrate-down:
	@. ./.env && \
		migrate -path services/benefit-service/migrations \
			-database "$${BENEFIT_DATABASE_URL:?BENEFIT_DATABASE_URL is required}" down 1

.PHONY: benefit-migrate-up benefit-migrate-down

user-migrate-up:
	@. ./.env && \
		migrate -path services/user-service/migrations \
			-database "$${USER_DATABASE_URL:?USER_DATABASE_URL is required}" up

user-migrate-down:
	@. ./.env && \
		migrate -path services/user-service/migrations \
			-database "$${USER_DATABASE_URL:?USER_DATABASE_URL is required}" down 1

.PHONY: user-migrate-up user-migrate-down
