.PHONY: build test lint snapshot pre-commit pre-commit-install

build:
	go build -o bin/cairn ./cmd

test:
	go test ./... -count=1

lint:
	golangci-lint run ./... --timeout=5m

snapshot:
	goreleaser release --snapshot --clean

pre-commit-install: pre-commit

pre-commit:
	pre-commit install --install-hooks -t pre-commit -t commit-msg
