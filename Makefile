# PURPOSE: Build, test, and lint targets for go-midi-keyboard (c100midi).
# PURPOSE: Targets follow service-noun-action naming; everything builds with CGO_ENABLED=0.

GO        ?= go
BUILD_DIR := build
BINARY    := $(BUILD_DIR)/c100midi

# Firmware: a QMK external userspace in firmware/, built against Keychron's QMK tree (tag 2025q3).
#   git clone --branch 2025q3 --depth 1 https://github.com/Keychron/qmk_firmware.git ~/qmk_keychron
#   cd ~/qmk_keychron && git submodule update --init --recursive --depth 1
QMK_HOME      ?= $(HOME)/qmk_keychron
FIRMWARE_DIR  := $(CURDIR)/firmware
FIRMWARE_KM   := $(FIRMWARE_DIR)/keyboards/keychron/c100_8k/keymaps/midi_layers
FIRMWARE_BIN  := $(BUILD_DIR)/c100_8k_midi_layers.bin
export CGO_ENABLED := 0

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this help
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z0-9_-]+:.*?## / {printf "  %-22s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: go-code-vet
go-code-vet: ## Run go vet
	@echo "vetting..."
	@$(GO) vet ./...

.PHONY: go-code-lint
go-code-lint: ## Run golangci-lint
	@echo "linting..."
	@golangci-lint run ./...

.PHONY: go-tests-run
go-tests-run: ## Run all unit tests (no hardware needed)
	@echo "testing..."
	@$(GO) test ./...

.PHONY: go-binaries-build
go-binaries-build: go-code-vet go-code-lint go-tests-run ## Build c100midi into build/
	@echo "building $(BINARY)..."
	@mkdir -p $(BUILD_DIR)
	@$(GO) build -o $(BINARY) ./cmd/c100midi

.PHONY: go-modules-tidy
go-modules-tidy: ## Tidy go.mod and go.sum
	@$(GO) mod tidy

.PHONY: go-modules-check
go-modules-check: ## List dependency updates available
	@$(GO) list -m -u all

.PHONY: firmware-logic-test
firmware-logic-test: ## Unit-test the layer indicator timing on the host (no QMK needed)
	@echo "testing layer indicator logic..."
	@mkdir -p $(BUILD_DIR)
	@$(CC) -std=c11 -Wall -Wextra -Werror -I$(FIRMWARE_KM) firmware/test/layer_indicator_test.c -o $(BUILD_DIR)/layer_indicator_test
	@$(BUILD_DIR)/layer_indicator_test

# QMK takes several seconds even with nothing to do, so it runs only when an input below is newer
# than the binary. Edits inside QMK_HOME and toolchain changes are not tracked: to force a rebuild,
# delete $(FIRMWARE_BIN) (not make -B, which leaks into QMK's makefiles and prints errors).
FIRMWARE_INPUTS := $(FIRMWARE_KM) $(wildcard $(FIRMWARE_KM)/*) $(FIRMWARE_DIR)/qmk.json Makefile $(wildcard $(QMK_HOME)/.git/HEAD)

.PHONY: firmware-binary-build
firmware-binary-build: firmware-logic-test $(FIRMWARE_BIN) ## Build the layer-indicator firmware into build/ (needs QMK_HOME)

$(FIRMWARE_BIN): $(FIRMWARE_INPUTS)
	@test -d "$(QMK_HOME)" || { echo "QMK_HOME=$(QMK_HOME) not found; see the clone steps at the top of this Makefile" >&2; exit 1; }
	@printf '#include <stdlib.h>\n' | arm-none-eabi-gcc -E -x c - >/dev/null 2>&1 || { echo "arm-none-eabi-gcc is missing or has no C library; put Arm's GNU toolchain first on PATH (README, BUILD ENVIRONMENT)" >&2; exit 1; }
	@echo "building firmware..."
	@$(MAKE) -C "$(QMK_HOME)" keychron/c100_8k:midi_layers QMK_USERSPACE="$(FIRMWARE_DIR)"
	@cp "$(QMK_HOME)/keychron_c100_8k_midi_layers.bin" "$(FIRMWARE_BIN)"
	@echo "wrote $(FIRMWARE_BIN)"
