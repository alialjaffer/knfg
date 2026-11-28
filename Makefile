BINARY  := knfg
BIN_DIR := bin

VERSION := $(shell git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//')
ifeq ($(VERSION),)
VERSION := dev
endif

.PHONY: all build vet test completions clean

all: build

vet:
	go vet ./...

test:
	go test ./...

completions:
	mkdir -p completions
	go run . completion bash > completions/knfg.bash
	go run . completion zsh > completions/_knfg

build: vet test
	go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o $(BIN_DIR)/$(BINARY) .

clean:
	rm -rf $(BIN_DIR)
