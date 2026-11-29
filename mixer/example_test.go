package mixer_test

import (
	"fmt"

	"mixer"
)

// Example shows an automation layer latching a destructive solo after the
// operator leaves, then the desk restoring the last manual state while the
// program output remains unaffected throughout.
func Example() {
	eng := mixer.NewEngine("voc", "gtr", "drums")

	// Operator's last human action before walking away: mute gtr.
	if err := eng.SetManualMute("gtr", true); err != nil {
		panic(err)
	}

	// A snapshot/automation layer engages a destructive solo on voc.
	eng.PushFrame("automation")
	if err := eng.SetSolo("voc", true); err != nil {
		panic(err)
	}

	abandoned := eng.MonitorMix()
	fmt.Printf("abandoned monitor: solo=%v audible=%d\n",
		abandoned.SoloActive, abandoned.AudibleCount())

	// Program output is untouched by the monitor solo.
	onAir := eng.ProgramMix()
	fmt.Printf("program audible while solo latched: %d\n", onAir.AudibleCount())

	// Duty engineer clears every override, restoring the manual frame.
	eng.ClearOverrides()
	restored := eng.MonitorMix()
	fmt.Printf("restored monitor: solo=%v audible=%d\n",
		restored.SoloActive, restored.AudibleCount())

	// Output:
	// abandoned monitor: solo=true audible=1
	// program audible while solo latched: 2
	// restored monitor: solo=false audible=2
}
