BINARY     := storesubmit
INSTALL    := $(HOME)/.local/bin
CMD_DIR    := ./cmd/storesubmit
PKG_DIR    := ./pkg/storesubmit

# ── Build ─────────────────────────────────────────────────────────────────────

.PHONY: build
build:
	@echo "Building $(BINARY)..."
	cd $(CMD_DIR) && go build -o ../../bin/$(BINARY) .
	@echo "Binary at bin/$(BINARY)"

# ── Install ───────────────────────────────────────────────────────────────────

.PHONY: install
install: build
	@echo "Installing $(BINARY) to $(INSTALL)..."
	@mkdir -p $(INSTALL)
	cp bin/$(BINARY) $(INSTALL)/$(BINARY)
	@echo "Installed: $(INSTALL)/$(BINARY)"

# ── Test ──────────────────────────────────────────────────────────────────────

.PHONY: test
test:
	@echo "Running tests..."
	cd $(PKG_DIR) && go test ./...
	cd $(CMD_DIR) && go test ./...

# ── Lint / vet ────────────────────────────────────────────────────────────────

.PHONY: vet
vet:
	cd $(PKG_DIR) && go vet ./...
	cd $(CMD_DIR) && go vet ./...

# ── Clean ─────────────────────────────────────────────────────────────────────

.PHONY: clean
clean:
	@echo "Cleaning..."
	rm -rf bin/
	cd $(PKG_DIR) && go clean ./...
	cd $(CMD_DIR) && go clean ./...

# ── Tidy ──────────────────────────────────────────────────────────────────────

.PHONY: tidy
tidy:
	cd $(PKG_DIR) && go mod tidy
	cd $(CMD_DIR) && go mod tidy

# ── Help ──────────────────────────────────────────────────────────────────────

.PHONY: help
help:
	@echo "Targets:"
	@echo "  build    Compile storesubmit binary to bin/"
	@echo "  install  Build and copy to $(INSTALL)"
	@echo "  test     Run all tests"
	@echo "  vet      Run go vet on all packages"
	@echo "  tidy     Run go mod tidy on all modules"
	@echo "  clean    Remove build artifacts"
