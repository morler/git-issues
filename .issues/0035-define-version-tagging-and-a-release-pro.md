---
id: 35
title: Define version tagging and a release process
status: closed
priority: low
labels:
    - docs
    - tooling
relations:
    related-to:
        - 51
created: "2026-11-20"
updated: "2026-12-03"
closed: "2026-12-03"
---

The repository has no git tags, so `go install github.com/steviee/git-issues/cmd/issues@latest` (README, install section) resolves to a pseudo-version: no pinning, no rollback, no way to say "1.0".

Pick one and write it down:

- semver `vX.Y.Z` tags, plus a short "Release" section in README and a CHANGELOG, or
- an explicit statement that the tool is pre-release and `@latest` tracks main.

If tags are wanted, `ci.yml` can create them (or at least fail a release PR without a changelog entry). No code changes required for the tag itself.

## Note 2026-12-03

Closed: decision is pre-release. The repository has no git tags and gets none yet, so `@latest` tracks `main` and `go install ...@latest` resolves to a pseudo-version: no pinning, no rollback, no way to say "1.0". That is recorded as accepted, not as a stable contract. Why not tags yet: the issue asks to pick one and write it down, and the cost of semver now is a release checklist, a CHANGELOG and a tag-driven CI path for a tool whose command set and schema are still moving; a tag would promise a stability the four-relation contract has not earned. The first `vX.Y.Z` tag is the point where a CHANGELOG and a tag-driven Release section become required, and that line is now in README. Version is still carried without a tag: #51's link step injects it via -X and falls back to `git describe --tags --always --dirty`, then `git rev-parse --short HEAD`, then `dev`, so `issues --version` names the commit behind a binary even though no tag exists. That is the honest form of "pre-release": the build is identifiable, the release is not promised. Pin a specific build by commit, e.g. `go install github.com/steviee/git-issues/cmd/issues@<sha>`; README says so. No CHANGELOG and no release checklist: there are no releases to note. No tag, no publish, no CI release job. Docs: README gains a Release section before License stating the decision, the pseudo-version caveat, the -X fallback chain, the commit-pin alternative, and the trigger for switching to semver. .issues/.agent.md and the skill Quick Reference stay aligned with the same wording. Verified: `git tag | wc -l` is 0; `make build` exits 0 and `./issues --version` prints `issues version 32b073c-dirty (32b073c)`, matching the documented fallback; make fmt-check, make lint (go vet + golangci-lint, 0 issues), go test ./... and issues check (No problems found, database consistent) all pass.
