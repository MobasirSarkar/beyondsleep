export GOEXPERIMENT := jsonv2

.PHONY: check test lint vuln build

check: test lint

test:
	go test -race ./...

lint:
	go vet ./...
	golangci-lint run
	go run ./tools/beyondlint ./...

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...

build:
	go build -o bin/beyond ./cmd/beyond
