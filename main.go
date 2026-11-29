package main

import (
	"fmt"
	"sort"
	"strings"
)

// formatLit renders the lit-camera map as "cam1:RED cam2:GREEN".
func formatLit(lit map[int]Color) string {
	if len(lit) == 0 {
		return "(no lights)"
	}
	cams := make([]int, 0, len(lit))
	for c := range lit {
		cams = append(cams, c)
	}
	sort.Ints(cams)
	parts := make([]string, 0, len(cams))
	for _, c := range cams {
		parts = append(parts, fmt.Sprintf("cam%d:%s", c, lit[c]))
	}
	return strings.Join(parts, " ")
}

func printLog(log []Snapshot) {
	fmt.Printf("%8s  %-4s  %-22s  %-22s  %s\n", "t(ms)", "link", "buses", "tally lit", "event")
	for _, snap := range log {
		buses := fmt.Sprintf("PVW=%d PGM=%d AUX=%d REC=%d",
			snap.Buses[BusPreview], snap.Buses[BusProgram],
			snap.Buses[BusAux], snap.Buses[BusRecord])
		fmt.Printf("%8d  %-4s  %-22s  %-22s  %s\n",
			snap.At, snap.Link, buses, formatLit(snap.Lit), snap.Note)
	}
}

// Scenario reproduces the reported bug: the director cuts program from
// cam1 to cam2, but tally stays red on cam1 — first because of switch
// latency, then because the record bus is still on cam1 — so the camera
// operator keeps pushing in. It then exercises cutback, link loss and
// recovery.
func main() {
	sw := NewSwitcher(Config{Cameras: 4, Latency: 300, Hold: 1000})

	// t=0: director cuts PGM 1->2. Switch latency is 300ms, so cam1
	// stays red until t=300 even though the command is issued at t=0.
	sw.Cut(0, BusProgram, 2)
	// t=100: preview follows to cam2 (green moves).
	sw.Cut(100, BusPreview, 2)
	// t=500: record bus finally leaves cam1 for cam2. Only now does
	// cam1 go fully dark — this is the moment the operator may reframe.
	sw.Cut(500, BusRecord, 2)
	// t=1200: director cuts back to cam1 (回切).
	sw.Cutback(1200, BusProgram)
	// t=2000: control link drops; last tally is held for 1000ms, then
	// all lights drop because the true state is unknown.
	sw.Disconnect(2000)
	// t=3500: link returns; the switcher really is on PGM=1, REC=1.
	sw.Reconnect(3500, [numBuses]int{1, 1, 1, 1})

	printLog(sw.Run())
}
