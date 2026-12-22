.PHONY: build test vet race cover fmt run clean

GO ?= go

build:
	$(GO) build ./...

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

race:
	$(GO) test -race ./...

cover:
	$(GO) test -cover ./...

fmt:
	$(GO) fmt ./...

run:
	$(GO) run ./cmd/agent

clean:
	$(GO) clean
