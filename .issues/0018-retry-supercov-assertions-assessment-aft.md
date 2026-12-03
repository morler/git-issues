---
id: 18
title: Retry supercov assertions assessment after HTTP 422
status: wontfix
priority: low
labels:
    - tooling
created: "2026-11-19"
updated: "2026-12-03"
closed: "2026-12-03"
---

supercov runs latest assertions assess stopped after 21 failed requests: openrouter.ai HTTP 422. The coverage run itself is complete (run_1e478e611d78d0d4, 79 tests passed), but assertion quality is unknown. Retry later (possibly --refresh or another model); do not wire into CI until stable.

## Retry 2026-11-20

Re-measured the current checkout and retried the assessment.

- Fresh run `run_794ec2fe98d35e89`: 280 tests passed, lines 85.69% (1527/1782), branches 79.98%, MC/DC 71.13%.
- `assertions assess` with the configured model (`liquid/d1.2` via openrouter.ai) still stops after 21 failed requests with HTTP 422. `--workers 2` and repeated runs fail identically.
- The key and model work for quality requests (a live `quality --refresh` call succeeded). The official TypeSafe endpoint rejects the key (HTTP 401), so OpenRouter is the only route.
- Scoped assessments succeed while prompts stay small: `internal/git`, `internal/tui`, `internal/issue`, `internal/config`, `cmd/board_cli_test.go`, `cmd/check_test.go`, `cmd/graph_test.go`.
- Deterministic failures: `cmd/batch_cli_test.go`, `cmd/check_cli_test.go`, `cmd/edit_cli_test.go`. A single test fails on its own (`--title TestBatchCloseDefaultsToOpenOnly`, ~21.5k input tokens).
- `liquid/lfm-40b` returns HTTP 400 "larger than the model accepts" for the same prompt, so this is a model context limit, not flakiness. `--refresh` cannot help because failing questions have no cached answer.
- `openai/gpt-4o-mini` is rejected by the systemone route (HTTP 400 even for a 2.2k-token quality prompt).

Conclusion: the full assertion assessment is blocked by the configured provider; assertion prompts for the CLI tests exceed the model's context. Do not wire into CI. Retry when a larger-context model is available.

## Note 2026-12-03

## Blocked

Not done: the full assertion assessment cannot complete against the configured provider. Retried 4 times on the current checkout (run run_da5424421fab5e72, 280 tests passed, lines 88.62%, branches 80.50%, MC/DC 68.95%): `supercov runs latest assertions assess --workers 2` twice and `assess --refresh` twice all stopped after 21 failed requests with `openrouter.ai HTTP 422: the request failed` and exit 2. `assess --dry-run` reports the first round alone is 3 requests, about 76,684 input tokens, and at most 664 requests; the CLI-test prompts exceed the model context, so this is a limit, not flakiness. `liquid/lfm-40b` returns HTTP 400 "larger than the model accepts" for the same prompt, `openai/gpt-4o-mini` is rejected by the systemone route, the official TypeSafe endpoint rejects the key (HTTP 401) with only OpenRouter as the route, and the bundled troubleshooting guide lists no 422 or model-switch recovery. Scoped assessments still succeed while prompts stay small (internal/git, internal/tui, internal/issue, internal/config and the cmd/board_cli_test.go, cmd/check_test.go, cmd/graph_test.go scopes), and deterministic failures stay confined to cmd/batch_cli_test.go, cmd/check_cli_test.go and cmd/edit_cli_test.go. Do not wire into CI until a larger-context model is available. No files were modified beyond this note, no test was added to chase a number, and no application code changed; git status is clean and HEAD is unchanged. Unblock when a provider model accepts the ~76k-token first round (or a smaller scoped assessment covers the three CLI test files); then rerun assess and record the figures.

## Closed
blocked: openrouter.ai HTTP 422 at ~76k input tokens per round, no larger-context model on the configured route; retried 4x, do not wire into CI until unblocked
