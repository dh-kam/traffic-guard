# Project configuration
BINARY_NAME := traffic-guard
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
BUILD_TIME := $(shell date -u '+%Y-%m-%d_%H:%M:%S')
GO_MODULE := $(shell head -1 go.mod | cut -d' ' -f2)

# Build directories
BUILD_DIR := build

# Target platforms (Linux only - requires /sys/class/net)
PLATFORMS := linux-amd64 linux-arm64

# Recursive wildcard function
rwildcard = $(foreach d,$(wildcard $1*),$(call rwildcard,$d/,$2) $(filter $(subst *,%,$2),$d))

# Find all Go source files
GO_SOURCES := $(call rwildcard,,*.go)

# Go compiler flags
GO_BUILD := go build
LDFLAGS_VERSION := -X '$(GO_MODULE)/cmd.Version=$(VERSION)' -X '$(GO_MODULE)/cmd.BuildTime=$(BUILD_TIME)'
DEBUG_FLAGS := -gcflags="all=-N -l" -ldflags="$(LDFLAGS_VERSION)"
RELEASE_FLAGS := -ldflags="-s -w $(LDFLAGS_VERSION)" -tags netgo -a -installsuffix cgo
RELEASE_ENV := CGO_ENABLED=0

# Color output
BLUE := \033[34m
GREEN := \033[32m
YELLOW := \033[33m
RESET := \033[0m

# Targets
.PHONY: all debug release clean help version
.PHONY: linux-amd64 linux-arm64
.PHONY: debug-linux-amd64 debug-linux-arm64
.PHONY: release-linux-amd64 release-linux-arm64

all: debug release

# Platform-specific targets (build both debug and release)
linux-amd64: debug-linux-amd64 release-linux-amd64
	@echo "$(GREEN)✓ Completed all builds for linux-amd64$(RESET)"

linux-arm64: debug-linux-arm64 release-linux-arm64
	@echo "$(GREEN)✓ Completed all builds for linux-arm64$(RESET)"

# Debug builds (with debug symbols)
debug: debug-linux-amd64 debug-linux-arm64

debug-linux-amd64: $(BUILD_DIR)/linux-amd64/debug/$(BINARY_NAME)
debug-linux-arm64: $(BUILD_DIR)/linux-arm64/debug/$(BINARY_NAME)

$(BUILD_DIR)/linux-amd64/debug/$(BINARY_NAME): $(GO_SOURCES)
	@echo "$(BLUE)Building debug binary for linux/amd64...$(RESET)"
	@mkdir -p $(BUILD_DIR)/linux-amd64/debug
	GOOS=linux GOARCH=amd64 $(GO_BUILD) $(DEBUG_FLAGS) -o $@ .
	@echo "$(GREEN)✓ Built: $@$(RESET)"

$(BUILD_DIR)/linux-arm64/debug/$(BINARY_NAME): $(GO_SOURCES)
	@echo "$(BLUE)Building debug binary for linux/arm64...$(RESET)"
	@mkdir -p $(BUILD_DIR)/linux-arm64/debug
	GOOS=linux GOARCH=arm64 $(GO_BUILD) $(DEBUG_FLAGS) -o $@ .
	@echo "$(GREEN)✓ Built: $@$(RESET)"

# Release builds (stripped, static linking)
release: release-linux-amd64 release-linux-arm64

release-linux-amd64: $(BUILD_DIR)/linux-amd64/release/$(BINARY_NAME)
release-linux-arm64: $(BUILD_DIR)/linux-arm64/release/$(BINARY_NAME)

$(BUILD_DIR)/linux-amd64/release/$(BINARY_NAME): $(GO_SOURCES)
	@echo "$(BLUE)Building release binary for linux/amd64 (static)...$(RESET)"
	@mkdir -p $(BUILD_DIR)/linux-amd64/release
	GOOS=linux GOARCH=amd64 $(RELEASE_ENV) $(GO_BUILD) $(RELEASE_FLAGS) -o $@ .
	@echo "$(GREEN)✓ Built: $@ ($(shell ls -lh $@ 2>/dev/null | awk '{print $$5}' || echo 'pending'))$(RESET)"

$(BUILD_DIR)/linux-arm64/release/$(BINARY_NAME): $(GO_SOURCES)
	@echo "$(BLUE)Building release binary for linux/arm64 (static)...$(RESET)"
	@mkdir -p $(BUILD_DIR)/linux-arm64/release
	GOOS=linux GOARCH=arm64 $(RELEASE_ENV) $(GO_BUILD) $(RELEASE_FLAGS) -o $@ .
	@echo "$(GREEN)✓ Built: $@ ($(shell ls -lh $@ 2>/dev/null | awk '{print $$5}' || echo 'pending'))$(RESET)"

# Utility targets
version:
	@echo "Version: $(VERSION)"
	@echo "Build Time: $(BUILD_TIME)"

clean:
	@echo "$(YELLOW)Cleaning build directory...$(RESET)"
	rm -rf $(BUILD_DIR)
	@echo "$(GREEN)✓ Clean complete$(RESET)"

# Development shortcuts
dev: debug-linux-amd64
	@ln -sf $(BUILD_DIR)/linux-amd64/debug/$(BINARY_NAME) ./$(BINARY_NAME)
	@echo "$(GREEN)✓ Created symlink: ./$(BINARY_NAME) -> $(BUILD_DIR)/linux-amd64/debug/$(BINARY_NAME)$(RESET)"

install: release-linux-amd64
	@echo "$(BLUE)Installing to /usr/local/bin...$(RESET)"
	@sudo cp $(BUILD_DIR)/linux-amd64/release/$(BINARY_NAME) /usr/local/bin/$(BINARY_NAME)
	@sudo chmod +x /usr/local/bin/$(BINARY_NAME)
	@echo "$(GREEN)✓ Installed: /usr/local/bin/$(BINARY_NAME)$(RESET)"

help:
	@echo "$(BLUE)Traffic Guard - Build System$(RESET)"
	@echo ""
	@echo "$(GREEN)Main Targets:$(RESET)"
	@echo "  all                    - Build all debug and release binaries (default)"
	@echo "  debug                  - Build all debug variants"
	@echo "  release                - Build all release variants (static, stripped)"
	@echo ""
	@echo "$(GREEN)Platform Targets (build debug + release):$(RESET)"
	@echo "  linux-amd64            - Build both debug and release for Linux AMD64"
	@echo "  linux-arm64            - Build both debug and release for Linux ARM64"
	@echo ""
	@echo "$(GREEN)Debug Builds:$(RESET)"
	@echo "  debug-linux-amd64      - Build debug binary for Linux AMD64"
	@echo "  debug-linux-arm64      - Build debug binary for Linux ARM64"
	@echo ""
	@echo "$(GREEN)Release Builds (Static):$(RESET)"
	@echo "  release-linux-amd64    - Build release binary for Linux AMD64"
	@echo "  release-linux-arm64    - Build release binary for Linux ARM64"
	@echo ""
	@echo "$(GREEN)Utility:$(RESET)"
	@echo "  dev                    - Build debug Linux AMD64 + create symlink"
	@echo "  install                - Install release Linux AMD64 to /usr/local/bin"
	@echo "  version                - Show version information"
	@echo "  clean                  - Remove build directory"
	@echo "  help                   - Show this help message"
	@echo ""
	@echo "$(YELLOW)Build Configuration:$(RESET)"
	@echo "  Version:    $(VERSION)"
	@echo "  Platforms:  $(PLATFORMS)"
	@echo "  Build Dir:  $(BUILD_DIR)/<platform>/<variant>/"
	@echo ""
	@echo "$(YELLOW)Note:$(RESET) Windows is not supported (requires Linux /sys/class/net)"

