.PHONY: check fmt-check vet lint test

check: fmt-check vet lint test ## Everything CI runs, in the same order

fmt-check: ## Fail when a file is not gofmt'd
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo "gofmt needed"; exit 1; }

vet: ## go vet
	go vet ./...

lint: ## golangci-lint
	golangci-lint run ./...

test: ## All tests
	go test -count=1 ./...
