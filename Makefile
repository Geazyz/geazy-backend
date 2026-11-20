.PHONY: run test sqlc swagger fmt docker-up migrate-up

run:
	go run ./cmd/api

test:
	go test ./...

sqlc:
	sqlc generate

swagger:
	swag init -g cmd/api/main.go -o docs

fmt:
	gofmt -w cmd internal

docker-up:
	docker-compose -f deploy/docker-compose.yaml up -d postgres redis

migrate-up:
	docker-compose -f deploy/docker-compose.yaml run --rm migrate
