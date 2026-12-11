GO      ?= go
BIN     ?= bin/atask
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/kmk2t/atask/internal/cli.Version=$(VERSION)

.PHONY: test vet fmt build install

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

fmt:
	gofmt -w .

build:
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/atask

install:
	$(GO) install -ldflags "$(LDFLAGS)" ./cmd/atask

# The Claude Code plugin (plugins/atask). These only hand over to plugins/Makefile.
# ATASK picks the atask for plugin-test-integration (e.g. ATASK=bin/atask after make build).
.PHONY: plugin-test plugin-test-integration plugin-lint plugin-validate

plugin-test:
	$(MAKE) -C plugins test

plugin-test-integration:
	$(MAKE) -C plugins test-integration $(if $(filter command line,$(origin ATASK)),ATASK=$(if $(findstring /,$(ATASK)),$(abspath $(ATASK)),$(ATASK)))

plugin-lint:
	$(MAKE) -C plugins lint

plugin-validate:
	$(MAKE) -C plugins validate
