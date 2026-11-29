// Command demo walks through the destructive-solo recovery scenario.
package main

import (
	"fmt"

	"mixer"
)

func main() {
	eng := mixer.NewEngine("voc", "gtr", "drums")

	_ = eng.SetManualMute("gtr", true)
	fmt.Printf("manual state set: gtr muted, depth=%d\n", eng.Depth())

	eng.PushFrame("automation")
	_ = eng.SetSolo("voc", true)
	mon := eng.MonitorMix()
	prog := eng.ProgramMix()
	fmt.Printf("override latched: monitor solo=%v (audible=%d), program audible=%d\n",
		mon.SoloActive, mon.AudibleCount(), prog.AudibleCount())

	removed := eng.ClearOverrides()
	restored := eng.MonitorMix()
	fmt.Printf("cleared %d override frame(s): monitor solo=%v (audible=%d), depth=%d\n",
		removed, restored.SoloActive, restored.AudibleCount(), eng.Depth())
}
