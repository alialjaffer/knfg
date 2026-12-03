BINARY  := knfg
BIN_DIR := bin

VERSION := $(shell git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//')
ifeq ($(VERSION),)
VERSION := dev
endif

PKG   := github.com/alialjaffer/knfg/internal/knfg
BIN   := $(HOME)/.local/bin
SHARE := $(HOME)/.local/share
TAP   := alialjaffer/tap

.PHONY: all build vet test completions install brew clean

all: build

vet:
	go vet ./...

test:
	go test ./...

completions:
	mkdir -p completions
	go run ./cmd/knfg completion bash > completions/knfg.bash
	go run ./cmd/knfg completion zsh > completions/_knfg

build: vet test
	go build -trimpath -ldflags "-s -w -X $(PKG).version=$(VERSION)" -o $(BIN_DIR)/$(BINARY) ./cmd/knfg

install: build
	mkdir -p $(BIN) $(SHARE)/bash-completion/completions $(SHARE)/zsh/site-functions
	ln -sf $(CURDIR)/$(BIN_DIR)/$(BINARY) $(BIN)/$(BINARY)
	ln -sf $(CURDIR)/completions/knfg.bash $(SHARE)/bash-completion/completions/knfg
	ln -sf $(CURDIR)/completions/_knfg $(SHARE)/zsh/site-functions/_knfg
	@echo "Installed $(BIN)/$(BINARY)"

brew:
	@if brew tap-info $(TAP) 2>/dev/null | grep -q Untrusted; then \
		printf 'Trust tap $(TAP)? [y/N] '; read a; \
		case "$$a" in y|Y|yes) brew trust --tap $(TAP) ;; *) echo aborted; exit 1 ;; esac; \
	fi
	rm -f $(BIN)/$(BINARY) $(SHARE)/bash-completion/completions/knfg $(SHARE)/zsh/site-functions/_knfg
	brew install $(TAP)/knfg

clean:
	rm -rf $(BIN_DIR)
