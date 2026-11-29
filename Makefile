build:
	go build -o bin/api ./cmd/api

run:
	go run ./cmd/api

migrate-up:
	@go run ./cmd/migrate up

migrate-down:
	@go run ./cmd/migrate down

migrate-force:
	@go run ./cmd/migrate force $(v)

seed:
	@go run ./cmd/seed

db-up:
	docker-compose up -d --wait db

db-down:
	docker-compose down

db-reset:
	docker-compose down -v
	docker-compose up -d --wait db

# Remove everything this project created in Docker: container, volume, network and the postgres image
db-clean:
	docker-compose down -v --rmi all --remove-orphans

test:
	go test ./...
