.PHONY: check pack

DIR ?=

check:
	@for dir in templates/*/; do \
		node scripts/pack.mjs "$$dir" --check-only || exit 1; \
	done
	@echo "✓ templates are valid"

pack:
	@test -n "$(DIR)" || (echo "usage: make pack DIR=templates/example-store" >&2; exit 1)
	@node scripts/pack.mjs "$(DIR)"
