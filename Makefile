.PHONY: fmt test vet build check api worker migrate-up migrate-down sqlc docker-up

fmt:
	go fmt ./...

test:
	go test ./...

vet:
	go vet ./...

build:
	go build ./...

check: fmt test vet build

api:
	go run ./cmd/api

worker:
	go run ./cmd/worker

migrate-up:
	goose -dir bd/migrations postgres "$$DATABASE_URL" up

migrate-down:
	goose -dir bd/migrations postgres "$$DATABASE_URL" down

sqlc:
	sqlc generate

docker-up:
	docker compose -f deploiement/docker-compose.yml up --build
