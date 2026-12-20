.PHONY: run build test check format up down logs compose-smoke
run:
	GATEWAY_MODE=fixture go run -buildvcs=false ./cmd/gateway
build:
	mkdir -p bin
	go build -buildvcs=false -o bin/gateway ./cmd/gateway
	go build -buildvcs=false -o bin/healthcheck ./cmd/healthcheck
	go build -buildvcs=false -o bin/migrate ./cmd/migrate
	go build -buildvcs=false -o bin/identity-bootstrap ./cmd/identity-bootstrap
test:
	go test -race -count=1 ./...
check:
	go mod verify
	go vet -tags=integration ./...
	go build -buildvcs=false ./...
	go test -race -count=1 ./...
format:
	gofmt -w cmd internal tests
up:
	docker compose up --build -d
down:
	docker compose down
logs:
	docker compose logs -f gateway
compose-smoke:
	bash deploy/docker/smoke.sh

.PHONY: sqlc identity-integration postgres-integration migrate-up migrate-down
sqlc:
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0 generate
identity-integration:
	bash tests/integration/run-postgres.sh --package identity --package tenant -- -race
postgres-integration:
	bash tests/integration/run-postgres.sh -- -race
migrate-up:
	go run -buildvcs=false ./cmd/migrate up
migrate-down:
	go run -buildvcs=false ./cmd/migrate down
