# 20261130

Repository initialized for 20261130.

## mixer

`mixer/` implements a multi-endpoint audio mixer in Go:

- Per-endpoint mix-minus routing: each listener hears every source except
  their own, so a remote guest never gets their echo back.
- Monitor priority: emergency prompts (`PriorityEmergency`) reach every
  monitor at full gain and duck normal sources while active.
- Disconnect/reconnect: dropped sources contribute silence (with stats),
  and reconnected sources resume aligned to the mixer's shared timeline.

Run the tag/sample-position verification tests with:

```sh
go test ./...
```
