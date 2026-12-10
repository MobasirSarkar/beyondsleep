export GOEXPERIMENT := jsonv2

.PHONY: check test lint build

check: test lint

test:
	go test -race ./...

lint:
	go vet ./...
	golangci-lint run
	go run ./tools/beyondlint ./...

build:
	go build -o bin/beyond ./cmd/beyond
