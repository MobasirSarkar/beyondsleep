export GOEXPERIMENT := jsonv2

.PHONY: check test template mac lint vuln build

check: test template mac lint

test:
	go test -race ./...

template:
	python3 -I template/packs/starter/hooks/hooks_test.py

# The board and the owner's commands run on a Mac; beyond serve refuses there.
mac:
	GOOS=darwin GOARCH=arm64 go vet ./cmd/... ./internal/... ./pkg/...

lint:
	go vet ./...
	golangci-lint run
	go run ./tools/beyondlint ./...

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...

build:
	go build -o bin/beyond ./cmd/beyond
