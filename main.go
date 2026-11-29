// Command unifiedclock merges timing events from three independent feeds
// (timing, graphics, video) into one monotonic match clock and prints every
// state transition. Duplicate or late data never overwrites newer state.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"unifiedclock/clock"
)

func main() {
	demo := flag.Bool("demo", false, "run built-in director-switch scenario")
	asJSON := flag.Bool("json", false, "emit records as JSON lines")
	flag.Parse()
	var events []clock.Event
	if *demo {
		events = demoEvents()
	} else {
		var err error
		events, err = readEvents(os.Stdin)
		if err != nil {
			fmt.Fprintln(os.Stderr, "read events:", err)
			os.Exit(1)
		}
	}
	uc := clock.New()
	for _, ev := range events {
		rec := uc.Apply(ev)
		if *asJSON {
			line, _ := json.Marshal(rec)
			fmt.Println(string(line))
		} else {
			fmt.Println(rec)
		}
	}
	st := uc.Snapshot()
	fmt.Fprintf(os.Stderr, "final: match_time=%dms version=%d last_seq=%v\n",
		st.MatchTimeMS, st.Version, st.LastSeq)
}

func readEvents(r io.Reader) ([]clock.Event, error) {
	var events []clock.Event
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var ev clock.Event
		if err := json.Unmarshal(line, &ev); err != nil {
			return nil, fmt.Errorf("bad event %q: %w", line, err)
		}
		events = append(events, ev)
	}
	return events, sc.Err()
}
