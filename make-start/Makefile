.DEFAULT_GOAL := help
SDK_DIR ?= .playnux-sdk
CORE_DIR ?= Playnux/core
SDK_REF ?= main
CORE_REF ?= main
RELEASE_KEY_ID ?= official-2026-2
PKG ?=
PKG_ARG = $(if $(strip $(PKG)),--pkg "$(PKG)",)
OFFLINE ?=

.PHONY: help check test release verify-release catalog sdk-update update
help: ## Show the project commands
	@grep -E '^[a-zA-Z0-9_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS=":.*## "} {printf "  make %-14s %s\n", $$1, $$2}'

check: ## Validate manifests and compare the Core API with the SDK contract
	@$(MAKE) -C "$(SDK_DIR)" check PROJECT=.. CORE_DIR="$(abspath $(CORE_DIR))"

test: ## Sync SDK/Core refs, then run project and SDK contract tests
	@$(MAKE) -C "$(SDK_DIR)" test PROJECT=.. CORE_DIR="$(abspath $(CORE_DIR))" OFFLINE="$(OFFLINE)"

release: ## Build and package only packages with a new version (writes dist/)
	@go -C "$(SDK_DIR)" run ./cmd/playnux-sdk release --project .. --core "$(abspath $(CORE_DIR))" --key-id "$(RELEASE_KEY_ID)"

verify-release: ## Re-verify archives from dist/release-plan.json before publishing
	@go -C "$(SDK_DIR)" run ./cmd/playnux-sdk verify-release --project .. --core "$(abspath $(CORE_DIR))"

catalog: ## Print Playnux-catalog registry.json entries from published GitHub Releases
	@go -C "$(SDK_DIR)" run ./cmd/playnux-sdk catalog --project .. $(PKG_ARG)

sdk-update: ## Update the ignored SDK and Core copies to SDK_REF/CORE_REF
	@go -C "$(SDK_DIR)" run ./cmd/playnux-sdk update --project .. --ref "$(SDK_REF)" --core-ref "$(CORE_REF)"

update: sdk-update
