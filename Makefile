APP := ghcrawl

.PHONY: test build run fmt fmt-check vet verify lint check

test:
	go test ./...

build:
	go build -o ./bin/$(APP) ./cmd/$(APP)

run:
	go run ./cmd/$(APP)

fmt:
	gofmt -w cmd internal

fmt-check:
	test -z "$$(gofmt -l cmd internal)"

vet:
	go vet ./...

verify:
	go mod verify

lint: fmt-check vet

check: verify lint test build
