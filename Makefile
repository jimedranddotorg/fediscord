BINARY       := fediscord
CMD_PATH     := ./cmd/fediscord
PREFIX       ?= /usr/local
COMMIT_SHORT := $(shell git rev-parse --short=6 HEAD 2>/dev/null)
COMMIT_DATE  := $(shell TZ=UTC0 git show -s --format=%cd --date=format:%y%m%d HEAD 2>/dev/null)
EXACT_TAG    := $(shell git describe --tags --exact-match 2>/dev/null)
VERSION      := $(if $(EXACT_TAG),$(EXACT_TAG),$(if $(and $(COMMIT_SHORT),$(COMMIT_DATE)),$(COMMIT_SHORT)-$(COMMIT_DATE)-dirty,dev))
LDFLAGS      := -ldflags "-X main.version=$(VERSION) -s -w"
GO         := go
HOST_GOOS  := $(shell $(GO) env GOOS)
EXE_EXT    := $(if $(filter windows,$(HOST_GOOS)),.exe,)
HOST_BIN   := ./$(BINARY)$(EXE_EXT)

.PHONY: all build install uninstall clean deps tidy fmt vet test test-race lint audit release help \
	linux-amd64 linux-arm64 linux-arm linux-386 \
	darwin-amd64 darwin-arm64 \
	windows-amd64 windows-arm64 windows-386 \
	freebsd-amd64 freebsd-arm64 freebsd-arm freebsd-386 \
	openbsd-amd64 openbsd-arm64 openbsd-arm openbsd-386 openbsd-ppc64 openbsd-riscv64 \
	netbsd-amd64 netbsd-arm64 netbsd-arm netbsd-386 \
	dragonfly-amd64

all: help

help:
	@printf "\n"
	@printf "  fediscord — Fediverse to Discord Connection Tool\n"
	@printf "  Version : %s\n\n" "$(VERSION)"
	@printf "  ── Host (current OS/arch) ─────────────────────────────────\n\n"
	@printf "    make build          Build $(HOST_BIN)\n"
	@printf "    make test           Run unit tests\n"
	@printf "    make test-race      Run tests with race detector & shuffled order\n"
	@printf "    make vet            Run go vet across Linux, Windows, macOS, and all BSDs\n"
	@printf "    make lint           Run golangci-lint\n"
	@printf "    make fmt            Format source files with gofmt\n"
	@printf "    make audit          Run govulncheck vulnerability scan\n"
	@printf "    make install        Install to $(DESTDIR)$(PREFIX)/bin/$(BINARY)\n"
	@printf "    make uninstall      Remove from $(DESTDIR)$(PREFIX)/bin/$(BINARY)\n"
	@printf "    make clean          Remove $(HOST_BIN), coverage files, and ./dist/\n"
	@printf "    make deps           Download module dependencies\n"
	@printf "    make tidy           Run go mod tidy\n\n"
	@printf "  ── Cross-compile into ./dist/ ──────────────────────────────\n\n"
	@printf "    Linux     : make linux-amd64 linux-arm64 linux-arm linux-386\n"
	@printf "    macOS     : make darwin-amd64 darwin-arm64\n"
	@printf "    Windows   : make windows-amd64 windows-arm64 windows-386\n"
	@printf "    FreeBSD   : make freebsd-amd64 freebsd-arm64 freebsd-arm freebsd-386\n"
	@printf "    OpenBSD   : make openbsd-amd64 openbsd-arm64 openbsd-arm openbsd-386 openbsd-ppc64 openbsd-riscv64\n"
	@printf "    NetBSD    : make netbsd-amd64 netbsd-arm64 netbsd-arm netbsd-386\n"
	@printf "    DragonFly : make dragonfly-amd64\n"
	@printf "    All       : make release\n\n"

deps:
	$(GO) mod download

tidy:
	$(GO) mod tidy

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...
	GOOS=windows $(GO) vet ./...
	GOOS=darwin $(GO) vet ./...
	GOOS=freebsd $(GO) vet ./...
	GOOS=openbsd $(GO) vet ./...
	GOOS=netbsd $(GO) vet ./...
	GOOS=dragonfly $(GO) vet ./...

test:
	$(GO) test -shuffle=on ./...

test-race:
	$(GO) test -v -race -shuffle=on -coverprofile=coverage.out ./...

lint:
	golangci-lint run ./...

audit:
	govulncheck ./...

build: vet
	$(GO) build $(LDFLAGS) -o $(HOST_BIN) $(CMD_PATH)

install: build
	install -d "$(DESTDIR)$(PREFIX)/bin"
	install -m 755 $(HOST_BIN) "$(DESTDIR)$(PREFIX)/bin/$(BINARY)"

uninstall:
	rm -f "$(DESTDIR)$(PREFIX)/bin/$(BINARY)"

clean:
	rm -f ./$(BINARY) ./$(BINARY).exe coverage.out coverage.html
	rm -rf ./dist ./bin

dist:
	mkdir -p dist

linux-amd64: dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-linux-amd64 $(CMD_PATH)

linux-arm64: dist
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-linux-arm64 $(CMD_PATH)

linux-arm: dist
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=6 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-linux-arm $(CMD_PATH)

linux-386: dist
	CGO_ENABLED=0 GOOS=linux GOARCH=386 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-linux-386 $(CMD_PATH)

darwin-amd64: dist
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-darwin-amd64 $(CMD_PATH)

darwin-arm64: dist
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-darwin-arm64 $(CMD_PATH)

windows-amd64: dist
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-windows-amd64.exe $(CMD_PATH)

windows-arm64: dist
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-windows-arm64.exe $(CMD_PATH)

windows-386: dist
	CGO_ENABLED=0 GOOS=windows GOARCH=386 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-windows-386.exe $(CMD_PATH)

freebsd-amd64: dist
	CGO_ENABLED=0 GOOS=freebsd GOARCH=amd64 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-freebsd-amd64 $(CMD_PATH)

freebsd-arm64: dist
	CGO_ENABLED=0 GOOS=freebsd GOARCH=arm64 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-freebsd-arm64 $(CMD_PATH)

freebsd-arm: dist
	CGO_ENABLED=0 GOOS=freebsd GOARCH=arm GOARM=6 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-freebsd-arm $(CMD_PATH)

freebsd-386: dist
	CGO_ENABLED=0 GOOS=freebsd GOARCH=386 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-freebsd-386 $(CMD_PATH)

openbsd-amd64: dist
	CGO_ENABLED=0 GOOS=openbsd GOARCH=amd64 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-openbsd-amd64 $(CMD_PATH)

openbsd-arm64: dist
	CGO_ENABLED=0 GOOS=openbsd GOARCH=arm64 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-openbsd-arm64 $(CMD_PATH)

openbsd-arm: dist
	CGO_ENABLED=0 GOOS=openbsd GOARCH=arm GOARM=6 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-openbsd-arm $(CMD_PATH)

openbsd-386: dist
	CGO_ENABLED=0 GOOS=openbsd GOARCH=386 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-openbsd-386 $(CMD_PATH)

openbsd-ppc64: dist
	CGO_ENABLED=0 GOOS=openbsd GOARCH=ppc64 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-openbsd-ppc64 $(CMD_PATH)

openbsd-riscv64: dist
	CGO_ENABLED=0 GOOS=openbsd GOARCH=riscv64 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-openbsd-riscv64 $(CMD_PATH)

netbsd-amd64: dist
	CGO_ENABLED=0 GOOS=netbsd GOARCH=amd64 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-netbsd-amd64 $(CMD_PATH)

netbsd-arm64: dist
	CGO_ENABLED=0 GOOS=netbsd GOARCH=arm64 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-netbsd-arm64 $(CMD_PATH)

netbsd-arm: dist
	CGO_ENABLED=0 GOOS=netbsd GOARCH=arm GOARM=6 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-netbsd-arm $(CMD_PATH)

netbsd-386: dist
	CGO_ENABLED=0 GOOS=netbsd GOARCH=386 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-netbsd-386 $(CMD_PATH)

dragonfly-amd64: dist
	CGO_ENABLED=0 GOOS=dragonfly GOARCH=amd64 $(GO) build $(LDFLAGS) -o dist/$(BINARY)-dragonfly-amd64 $(CMD_PATH)

release: vet \
	linux-amd64 linux-arm64 linux-arm linux-386 \
	darwin-amd64 darwin-arm64 \
	windows-amd64 windows-arm64 windows-386 \
	freebsd-amd64 freebsd-arm64 freebsd-arm freebsd-386 \
	openbsd-amd64 openbsd-arm64 openbsd-arm openbsd-386 openbsd-ppc64 openbsd-riscv64 \
	netbsd-amd64 netbsd-arm64 netbsd-arm netbsd-386 \
	dragonfly-amd64
	@ls -lh dist/
