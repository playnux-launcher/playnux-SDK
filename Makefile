.DEFAULT_GOAL := help
PROJECT ?= .
CORE_DIR ?=
REF ?= main
OFFLINE ?=
CORE_ARG = $(if $(strip $(CORE_DIR)),--core "$(CORE_DIR)",)
OFFLINE_ARG = $(if $(strip $(OFFLINE)),--offline,)

.PHONY: help start check test refresh-contract
help: ## Show the SDK developer commands
	@grep -E '^[a-zA-Z0-9_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS=":.*## "} {printf "  make %-18s %s\n", $$1, $$2}'

start: ## Turn this SDK checkout into a plugin/theme development repository
	@go run ./cmd/playnux-sdk start --project "$(PROJECT)" $(CORE_ARG)

check: ## Validate SDK templates/manifests and compare the Core API with this devkit
	@go run ./cmd/playnux-sdk check --project "$(PROJECT)" $(CORE_ARG)

test: ## Run the SDK tool, template, and contract tests against the Core
	@go run ./cmd/playnux-sdk test --project "$(PROJECT)" $(CORE_ARG) $(OFFLINE_ARG)

refresh-contract: ## Maintainer only: refresh this SDK's contract snapshot from CORE_DIR
	@go run ./cmd/playnux-sdk refresh-contract $(CORE_ARG)
