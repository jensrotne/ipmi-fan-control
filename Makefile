APP := ipmi-fan-control
CMD := ./cmd/$(APP)
BIN_DIR ?= bin
BINARY ?= $(BIN_DIR)/$(APP)
CONFIG ?= config.example.yaml

.PHONY: all help test vet fmt build check-config dry-run clean

all: build

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './.git/*')

build:
	mkdir -p $(BIN_DIR)
	go build -trimpath -buildvcs=false -o $(BINARY) $(CMD)

check-config: build
	$(BINARY) --config $(CONFIG) --check-config

dry-run: build
	$(BINARY) --config $(CONFIG) --dry-run

clean:
	rm -f $(BINARY)
