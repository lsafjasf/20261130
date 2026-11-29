// Package mixer implements a multi-level solo / mute / talkback state stack
// for a live-sound mixing console.
//
// A destructive monitor solo replaces the monitor mix with the soloed
// channels. The historical failure mode is that such a solo, applied by an
// automation or snapshot layer, stays latched after the operator leaves the
// desk, and on some desks can leak into the on-air signal.
//
// This package addresses both problems structurally:
//
//   - Frame 0 is a persistent "manual" frame holding the last operator-set
//     state. Temporary changes (automation, snapshot preview, talkback) live
//     on pushed override frames and are discarded on PopFrame or
//     ClearOverrides, restoring the last manual state exactly.
//   - The program bus is computed from effective mute state only; solo and
//     talkback inputs are not part of its evaluation, so they cannot be mixed
//     into the program output regardless of stack contents.
//
// Per-channel fields use *bool so that an override frame can express an
// explicit false distinctly from "leave the deeper frame's value untouched".
// Resolution walks frames top to bottom and the first non-nil value wins.
package mixer
