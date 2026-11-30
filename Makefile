PREFIX ?= /usr/local
DESTDIR ?=
BINDIR ?= $(PREFIX)/bin
GO ?= go

BINARY := zsvirt$(if $(filter windows,$(shell $(GO) env GOOS)),.exe)

.PHONY: build test verify install uninstall

build:
	$(GO) build -o .local/bin/$(BINARY) ./cmd/zsvirt

test:
	$(GO) test ./...

verify:
	$(GO) vet ./...
	$(GO) test -race -count=1 -v ./...
	$(GO) build -o ".local/verify/$(BINARY)" ./cmd/zsvirt
	python3 scripts/ci/check_install.py ".local/verify/$(BINARY)"

install: build
	sh scripts/install.sh install "$(DESTDIR)$(BINDIR)" ".local/bin/$(BINARY)"

uninstall:
	sh scripts/install.sh uninstall "$(DESTDIR)$(BINDIR)"
