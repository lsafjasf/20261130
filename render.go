package main

import (
	"fmt"
	"io"
	"strings"

	"transitionguard/internal/engine"
)

func writeText(w io.Writer, report engine.Report) error {
	name := report.Scenario
	if name == "" {
		name = "(unnamed)"
	}
	if _, err := fmt.Fprintf(w, "transitionguard: %s\n", name); err != nil {
		return err
	}
	s := report.Summary
	if _, err := fmt.Fprintf(w,
		"fps=%d frames=%d requests=%d completed=%d cancelled=%d rejected=%d conflicts=%d black_frames=%d max_queue=%d\n\n",
		report.FPS, s.Frames, s.Requests, s.Completed, s.Cancelled, s.Rejected,
		s.QueuedConflicts, s.BlackFrames, s.MaxQueueDepth); err != nil {
		return err
	}
	fmt.Fprintln(w, "frame  buttons                      program  preview  engine  active       queue   output                    black")
	for _, frame := range report.Frames {
		active := "-"
		if frame.State.Active != nil {
			a := frame.State.Active
			active = fmt.Sprintf("%s %d/%d", a.RequestID, a.ElapsedFrames, a.DurationFrames)
		}
		queue := "-"
		if len(frame.State.Queue) > 0 {
			ids := make([]string, 0, len(frame.State.Queue))
			for _, item := range frame.State.Queue {
				ids = append(ids, item.RequestID)
			}
			queue = strings.Join(ids, ",")
		}
		output := string(frame.State.Output.Source)
		if frame.State.EngineState == "active" {
			output = fmt.Sprintf("%s->%s@%.0f%%", frame.State.Output.From,
				frame.State.Output.To, frame.State.Output.Mix*100)
		}
		if _, err := fmt.Fprintf(w, "%04d   %-27s %-8s %-8s %-7s %-12s %-7s %-25s %t\n",
			frame.Frame,
			pressedButtons(frame),
			frame.State.Program,
			frame.State.Preview,
			frame.State.EngineState,
			active,
			queue,
			output,
			frame.State.Black,
		); err != nil {
			return err
		}
		if err := writeFrameDetails(w, frame); err != nil {
			return err
		}
	}

	if len(report.Requests) == 0 {
		return nil
	}
	fmt.Fprintln(w, "\nrequests:")
	fmt.Fprintln(w, "id             bus      kind  submitted start finish status     resolved-to  detail")
	for _, req := range report.Requests {
		start := "-"
		if req.StartedFrame != nil {
			start = fmt.Sprintf("%d", *req.StartedFrame)
		}
		finish := "-"
		if req.FinishedFrame != nil {
			finish = fmt.Sprintf("%d", *req.FinishedFrame)
		}
		detail := req.RejectReason
		if req.CancelReason != "" {
			detail = req.CancelReason
		}
		if req.Operator != "" {
			detail = strings.TrimSpace(detail + " operator=" + req.Operator)
		}
		if _, err := fmt.Fprintf(w, "%-14s %-8s %-5s %-9d %-5s %-6s %-11s %-12s %s\n",
			req.ID, req.Bus, req.Kind, req.SubmittedFrame, start, finish,
			req.Status, req.ResolvedTo, detail); err != nil {
			return err
		}
	}
	return nil
}

func writeFrameDetails(w io.Writer, frame engine.FrameRecord) error {
	if len(frame.ButtonEvents) > 0 {
		parts := make([]string, 0, len(frame.ButtonEvents))
		for _, ev := range frame.ButtonEvents {
			part := fmt.Sprintf("%s:%s", ev.Button, ev.Result)
			if ev.RequestID != "" {
				part += "/" + ev.RequestID
			}
			if ev.Reason != "" {
				part += " (" + ev.Reason + ")"
			}
			parts = append(parts, part)
		}
		if _, err := fmt.Fprintf(w, "       buttons: %s\n", strings.Join(parts, " | ")); err != nil {
			return err
		}
	}
	var events []string
	if len(frame.Started) > 0 {
		events = append(events, "start="+strings.Join(frame.Started, ","))
	}
	if len(frame.Completed) > 0 {
		events = append(events, "complete="+strings.Join(frame.Completed, ","))
	}
	if len(frame.Cancelled) > 0 {
		events = append(events, "cancel="+strings.Join(frame.Cancelled, ","))
	}
	if len(frame.Rejected) > 0 {
		events = append(events, "reject="+strings.Join(frame.Rejected, ","))
	}
	for _, conflict := range frame.Conflicts {
		events = append(events, fmt.Sprintf("conflict=%s/%s", conflict.RequestID, conflict.Resolution))
	}
	if len(events) > 0 {
		_, err := fmt.Fprintf(w, "       events: %s\n", strings.Join(events, " "))
		return err
	}
	return nil
}

func pressedButtons(frame engine.FrameRecord) string {
	var names []string
	for _, button := range engine.AllButtons {
		if frame.Buttons[string(button)] {
			names = append(names, string(button))
		}
	}
	if len(names) == 0 {
		return "-"
	}
	return strings.Join(names, "+")
}
