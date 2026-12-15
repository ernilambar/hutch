BIN        := hutch
PKG        := ./cmd/hutch
.PHONY: build test lint lint-exec lint-root

build:
	go build -o bin/$(BIN) $(PKG)

test:
	go test -race ./...

lint: lint-root lint-exec
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	go vet ./...
	golangci-lint run

lint-root:
	@out=$$(ls *.go 2>/dev/null); if [ -n "$$out" ]; then echo "no .go files allowed in root:"; echo "$$out"; exit 1; fi

lint-exec:
	@out=$$(grep -rn 'os/exec' --include='*.go' . | grep -v '^\./internal/run/' | grep -v '_test\.go:'); \
	if [ -n "$$out" ]; then echo "os/exec is only allowed in internal/run:"; echo "$$out"; exit 1; fi
