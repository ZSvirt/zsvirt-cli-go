PREFIX ?= /usr/local
DESTDIR ?=
BINDIR ?= $(PREFIX)/bin
GO ?= go
PYTHON ?= python3

BINARY := zsvirt$(if $(filter windows,$(shell $(GO) env GOOS)),.exe)

.PHONY: build test verify docs docs-check install uninstall

build:
	$(GO) build -o .local/bin/$(BINARY) ./cmd/zsvirt

test:
	$(GO) test ./...

verify:
	$(GO) vet ./...
	$(GO) test -race -count=1 -v ./...
	$(GO) build -o ".local/verify/$(BINARY)" ./cmd/zsvirt
	$(PYTHON) scripts/ci/check_install.py ".local/verify/$(BINARY)"
	$(PYTHON) scripts/generate_cli_docs.py --cli ".local/verify/$(BINARY)" --check
	$(PYTHON) scripts/check_documentation.py --cli ".local/verify/$(BINARY)"
	$(PYTHON) -B -m unittest discover -s scripts/package

docs: build
	$(PYTHON) scripts/generate_cli_docs.py --cli ".local/bin/$(BINARY)"

docs-check: build
	$(PYTHON) scripts/generate_cli_docs.py --cli ".local/bin/$(BINARY)" --check
	$(PYTHON) scripts/check_documentation.py --cli ".local/bin/$(BINARY)"

install: build
	sh scripts/install.sh install "$(DESTDIR)$(BINDIR)" ".local/bin/$(BINARY)"

uninstall:
	sh scripts/install.sh uninstall "$(DESTDIR)$(BINDIR)"
