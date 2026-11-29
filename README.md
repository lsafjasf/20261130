# 20261130

Repository initialized for 20261130.

## unifiedclock

Reconciles three independent timing feeds (external timing events, graphics
layer, video frames) into one monotonic match clock. Duplicate or late data
never overwrites newer state, so a director switching to a lagging feed
cannot roll the on-screen stopwatch backwards. Every state transition is
printed as it happens.

### Rules

- Per source, `seq` is a high-water mark: replayed or out-of-order sequences
  are rejected as `duplicate`.
- The unified `match_time_ms` never regresses: older values are consumed but
  rejected as `stale`; equal values are `noop`.
- Every accepted change emits a `TRANSITION` record with old and new values.

### Usage

```sh
go run . -demo          # built-in director-switch scenario
go run . -json < events.jsonl
go test ./...
```

Input is one JSON event per line:

```json
{"source":"timing","seq":1,"match_time_ms":60000}
```

`source` is one of `timing`, `graphics`, `video`.
