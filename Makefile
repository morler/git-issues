VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || git rev-parse --short HEAD 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)

# -X only takes effect on a variable, not a constant or an inlined copy, so
# cmd.version and cmd.commit must stay package-level vars assigned to
# rootCmd.Version; see cmd/version.go.
build:
	go build -ldflags "-X github.com/steviee/git-issues/cmd.version=$(VERSION) -X github.com/steviee/git-issues/cmd.commit=$(COMMIT) -s -w" -o issues ./cmd/issues

install: build
	cp issues /usr/local/bin/issues

test:
	go test ./...

fmt-check:
	@list() { \
		git ls-files --cached --others --exclude-standard -z '*.go' 2>/dev/null || \
		find . -name '*.go' -print0; \
	}; \
	if [ "$$(list | wc -c)" -eq 0 ]; then \
		echo "No Go files to check."; \
		exit 0; \
	fi; \
	unformatted=$$(list | xargs -0 gofmt -l) || { echo "gofmt failed"; exit 1; }; \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted files:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi

lint: fmt-check
	go vet ./...
	golangci-lint run ./...

# qlty is a local review tool: it is not in CI because its plugin downloads and
# cache make runs slow and machine-dependent. Only high/critical findings fail,
# so the triaged test-file style rules stay informational.
qlty:
	qlty check --all --fail-level high

clean:
	rm -f issues

setup-agent:
	@echo "Installing git-issues binary..."
	go install github.com/steviee/git-issues/cmd/issues@latest
	@echo "Installing Claude Code skill..."
	@mkdir -p ~/.claude/skills/git-issues
	@cp skills/git-issues/SKILL.md ~/.claude/skills/git-issues/SKILL.md
	@echo "Done. Skill available as /git-issues in Claude Code."

.PHONY: build install test fmt-check lint qlty clean setup-agent
