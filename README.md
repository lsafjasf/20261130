# 20261130

Repository initialized for 20261130.

## mvdiag — multiviewer tile latency diagnostics

Simulates a multiviewer pipeline (source → frame sync → tile queue →
compositor → display queue) where each tile's clock comes from a different
frame sync, aligns all tile clocks onto the reference (genlock) timeline,
attributes latency per pipeline hop, and locates where late frames occur.

```sh
go run ./cmd/mvdiag -out artifacts/latency.md   # deterministic (seed=1)
go test ./...                                    # reproducibility checks
```

Flags: `-tiles`, `-frames`, `-rate`, `-sync-buf`, `-tile-service`,
`-display-queue`, `-seed`. Same flags + same seed ⇒ identical latency table.

Layout:
- `internal/pipeline/clock.go` — clock model + alignment estimation
- `internal/pipeline/run.go` — pipeline simulation with per-stage stamps
- `internal/pipeline/analyze.go` — clock alignment + per-hop attribution
- `internal/pipeline/report.go` — latency / clock tables
- `cmd/mvdiag` — CLI entry point
