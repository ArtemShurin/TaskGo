-include .env
DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable
PROTO = ledger/v1/ledger.proto
GOOSE = goose -dir ./ledger/migrations postgres "$(DATABASE_URL)"

.PHONY: build test migrate-up migrate-down compose-up compose-down logs proto
build:
	cd ledger && go build -o ../bin/ledger$(shell go env GOEXE) .
	cd gateway && go build -o ../bin/gateway$(shell go env GOEXE) .

test:
	cd ledger && go test -count=1 ./...
	cd gateway && go test -count=1 ./...

migrate-up:
ifeq ($(USE_COMPOSE_DB),1)
	docker compose up -d --wait db
endif
	@$(GOOSE) up

migrate-down:
	@$(GOOSE) down

compose-up:
	docker compose up -d --build --wait

compose-down:
	docker compose down

logs:
	docker compose logs -f gateway ledger db

proto:
	protoc -I proto --go_out=ledger --go_opt=paths=source_relative --go-grpc_out=ledger --go-grpc_opt=paths=source_relative $(PROTO)
	protoc -I proto --go_out=gateway --go_opt=paths=source_relative --go-grpc_out=gateway --go-grpc_opt=paths=source_relative $(PROTO)
