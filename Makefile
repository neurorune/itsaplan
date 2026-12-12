SHELL := /bin/bash
APP := itsaplan
PKG := ./cmd/itsaplan

.PHONY: all build run test vet fmt docker up down logs clean

all: build

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/$(APP) $(PKG)

run:
	go run $(PKG)

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w ./cmd ./internal

docker:
	docker build -t itsaplan-sqlite:latest .

up:
	docker compose up -d --build

down:
	docker compose down

logs:
	docker compose logs -f --tail=100

clean:
	rm -rf bin
