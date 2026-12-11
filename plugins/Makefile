SHELL := bash
# The atask for the integration tests: a name on PATH or a path to a file named
# atask. A relative path is taken from this directory (the root Makefile passes
# an absolute one).
ATASK ?= atask
SHELL_FILES := atask/bin/atask-agent $(wildcard atask/lib/*.sh) \
	tests/run.sh tests/lib.sh tests/stub/atask tests/stub/gh $(wildcard tests/test_*.sh) \
	$(wildcard tests/integration/*.sh) scripts/check-forbidden.sh

.PHONY: test test-integration lint validate check

## test: unit tests with the atask stub (no real atask needed)
test:
	bash tests/run.sh

## test-integration: tests against a real atask CLI ($(ATASK)). Skipped only
## when ATASK is left at its default and atask is not on PATH.
test-integration:
	@path=$$(command -v "$(ATASK)") || { \
		if [ "$(origin ATASK)" = file ]; then echo "atask is not on PATH; skipping"; exit 0; fi; \
		echo "ATASK=$(ATASK) is not an executable"; exit 1; }; \
	[ "$$(basename "$$path")" = atask ] || { echo "ATASK must point to a file named atask: $$path"; exit 1; }; \
	echo "using $$path ($$("$$path" version 2>/dev/null))"; \
	ATASK="$$(cd "$$(dirname "$$path")" && pwd)/atask" \
		bash tests/run.sh $(patsubst tests/%,%,$(wildcard tests/integration/test_*.sh))

## lint: shellcheck (skipped when not installed) and the forbidden-word check
lint:
	@if command -v shellcheck >/dev/null; then \
		shellcheck --version | sed -n 's/^version: /shellcheck /p'; \
		shellcheck -x --source-path=SCRIPTDIR $(SHELL_FILES); \
	else echo "shellcheck is not installed; skipping"; fi
	bash scripts/check-forbidden.sh

## validate: claude plugin validate for the marketplace (repo root)
## and the plugin (skipped when claude is not installed)
validate:
	@if command -v claude >/dev/null; then \
		claude plugin validate .. && claude plugin validate atask; \
	else echo "claude is not installed; skipping"; fi

check: lint test validate
