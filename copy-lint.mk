# The plain-words check (banned words, sentences over 25 words) for an app that takes the platform under platform/.
# In the app's Makefile:   include platform/copy-lint.mk
# Then:                     make copy-lint
# Settings (set before the include, or on the command line):
#   COPY_LINT_PATHS   folders or files to read: .svelte, .ts, .js, .go     (default web/src)
#   COPY_LINT_FLAGS   e.g. --allow position  --max-words 25  --warn  --json
COPY_LINT_PATHS ?= web/src
COPY_LINT_FLAGS ?=
.PHONY: copy-lint
copy-lint: ## banned words and sentences over 25 words in what readers see, as file:line
	node platform/design/scripts/copy-lint.mjs $(COPY_LINT_FLAGS) $(COPY_LINT_PATHS)
