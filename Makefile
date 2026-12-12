SHELL := /bin/bash
APP := itsaplan
PKG := ./cmd/itsaplan

.PHONY: all build run test test-integration vet fmt css docker up down logs clean

all: build

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/$(APP) $(PKG)

run:
	go run $(PKG)

test:
	go test ./...

# Requires a Postgres. Example:
#   docker run -d --rm --name itsaplan-test-pg -p 55432:5432 \
#     -e POSTGRES_USER=itsaplan -e POSTGRES_PASSWORD=secret -e POSTGRES_DB=itsaplan \
#     postgres:17-alpine
test-integration:
	TEST_DATABASE_URL=postgres://itsaplan:secret@127.0.0.1:55432/itsaplan?sslmode=disable go test ./... -count=1

vet:
	go vet ./...

fmt:
	gofmt -w ./cmd ./internal

docker:
	docker build -t itsaplan-go:latest .

up:
	docker compose up -d --build

down:
	docker compose down

logs:
	docker compose logs -f --tail=100

clean:
	rm -rf bin
