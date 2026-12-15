BIN        := hutch
SKILL      := hutch-review
PKG        := ./cmd/hutch
MODULE     := github.com/ernilambar/hutch
DATA_DIR   := $(if $(HUTCH_HOME),$(HUTCH_HOME)/data,$(or $(XDG_DATA_HOME),$(HOME)/.local/share)/hutch)
SKILL_LINK := $(HOME)/.claude/skills/$(SKILL)

# Paths where the literal app name is allowed.
NAME_ALLOWED := ^(go\.mod|go\.sum|Makefile|AGENTS\.md|CONTRIBUTING\.md|README\.md|CHANGELOG\.md|LICENSE|cmd/hutch/|internal/app/|skill/hutch-review/)|(^|/)testdata/

.PHONY: build test lint lint-exec lint-name lint-root install

build:
	go build -o bin/$(BIN) $(PKG)

test:
	go test -race ./...

lint: lint-root lint-name lint-exec
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	go vet ./...
	golangci-lint run

lint-name:
	@out=$$(git ls-files -co --exclude-standard | grep -vE '$(NAME_ALLOWED)' \
		| xargs grep -nIiw '$(BIN)' /dev/null | sed 's#$(MODULE)##g' | grep -iw '$(BIN)'); \
	if [ -n "$$out" ]; then echo "literal app name outside allowed paths:"; echo "$$out"; exit 1; fi

lint-root:
	@out=$$(ls *.go 2>/dev/null); if [ -n "$$out" ]; then echo "no .go files allowed in root:"; echo "$$out"; exit 1; fi

lint-exec:
	@out=$$(grep -rn 'os/exec' --include='*.go' . | grep -v '^\./internal/run/' | grep -v '_test\.go:'); \
	if [ -n "$$out" ]; then echo "os/exec is only allowed in internal/run:"; echo "$$out"; exit 1; fi

install:
	go install $(PKG)
	mkdir -p $(dir $(SKILL_LINK))
	ln -sfn $(DATA_DIR)/skill/$(SKILL) $(SKILL_LINK)
