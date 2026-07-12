.PHONY: up down test lint migrate-new

up:
	docker compose up --build

down:
	docker compose down

test:
	cd backend && go test ./...

lint:
	cd backend && golangci-lint run

migrate-new:
	migrate create -ext sql -dir backend/migrations -seq $(name)
