GO      ?= go
BIN     ?= bin/atask
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/kmk2t/atask/internal/cli.Version=$(VERSION)
# The toolchain line of go.mod is only a minimum: a newer installed Go would be used and its standard library checked.
GOVULNCHECK_VERSION ?= v1.11.0
VULN_GOTOOLCHAIN ?= $(shell awk '$$1 == "toolchain" { t = $$2 } $$1 == "go" { g = "go" $$2 } END { print (t ? t : g) }' go.mod)

.PHONY: test vet fmt build install vulncheck

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

fmt:
	gofmt -w .

vulncheck:
	GOTOOLCHAIN=$(VULN_GOTOOLCHAIN) $(GO) run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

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
