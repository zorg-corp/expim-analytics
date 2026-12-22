.PHONY: run lint test build

run:
	go run ./cmd/server

lint:
	go vet ./...

test:
	go test -race ./...

build:
	go build -o bin/server ./cmd/server
