# 20261130

Repository initialized for 20261130.

## Mixer solo / mute / talkback state stack (`mixer/`)

The monitor section uses destructive solo, and an automation/snapshot layer
could leave a solo latched after the operator left the desk. The `mixer`
package replaces that behavior with a multi-level state stack.

- Frame 0 is a persistent **manual frame** holding the last operator-set
  state. Automation, snapshot previews, and talkback push override frames.
- `PopFrame` / `ClearOverrides` discard overrides and restore the last manual
  state; the manual frame itself can never be popped.
- Per-channel values are `*bool`, so an override can express an explicit
  `false` distinct from "inherit the layer below". Resolution is top-to-bottom,
  first non-nil wins.
- **Program isolation:** `ProgramMix` evaluates effective mute only. Solo and
  talkback are structurally absent from that path, so a monitor solo can never
  be mixed into the program output.
- Monitor supports destructive solo with `PFL` (pre-fade, ignores mute) and
  `AFL` (honors mute), plus solo-safe channels and talkback that never reaches
  program.

### Run

```sh
cd mixer
go test ./... -race   # unit + race tests and runnable example
go run ./cmd/demo     # end-to-end recovery scenario
```
