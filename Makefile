.PHONY: run build test generate

run:
	go run .

build:
	go build ./...

test:
	go test ./...

generate:
	go generate ./...
