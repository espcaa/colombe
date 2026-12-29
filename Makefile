.PHONY: all dev generate build test clean

all: dev

dev: generate
	air

generate:
	templ generate
	sqlc generate

build: generate
	go build -ldflags="-s -w" -o bin/server ./cmd/server

test:
	go test -v -short ./...

clean:
	rm -rf bin/ tmp/ db/sqlc/* *_templ.go
