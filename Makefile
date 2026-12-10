export GOEXPERIMENT := jsonv2

.PHONY: check test lint build

check: test lint

test:
	go test -race ./...

lint:
	go vet ./...
	golangci-lint run

build:
	go build -o bin/beyond ./cmd/beyond
