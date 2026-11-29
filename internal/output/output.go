package output

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"vfxpull/internal/pull"
)

func WriteJSON(w io.Writer, report pull.Report) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(report)
}

// WriteCSV writes one of three audit views: timeline, pull, or keys.
func WriteCSV(w io.Writer, report pull.Report, view string) error {
	writer := csv.NewWriter(w)
	defer writer.Flush()

	switch view {
	case "timeline-csv":
		if err := writeTimelineCSV(writer, report); err != nil {
			return err
		}
	case "pull-csv":
		if err := writePullCSV(writer, report); err != nil {
			return err
		}
	case "keys-csv":
		if err := writeKeysCSV(writer, report); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown CSV view %q", view)
	}
	return writer.Error()
}

func writeTimelineCSV(writer *csv.Writer, report pull.Report) error {
	if err := writer.Write([]string{
		"shot_id", "source_file", "source_fps", "timeline_fps",
		"timeline_frame", "timeline_timecode", "timeline_seconds",
		"source_position", "source_frame", "source_timecode", "source_phase", "playback_speed",
		"source_window_start", "source_window_end", "source_window_frames",
		"mapping", "equivalent", "reasons", "must_keep_frames",
	}); err != nil {
		return err
	}
	for _, shot := range report.Shots {
		for _, row := range shot.Frames {
			record := []string{
				shot.ShotID,
				shot.SourceFile,
				formatFloat(shot.SourceFPS),
				formatFloat(report.TimelineFPS),
				strconv.FormatInt(row.TimelineFrame, 10),
				row.TimelineTimecode,
				formatFloat(row.TimelineSeconds),
				formatFloat(row.SourcePosition),
				strconv.FormatInt(row.SourceFrame, 10),
				row.SourceTimecode,
				formatFloat(row.SourcePhase),
				formatFloat(row.PlaybackSpeed),
				strconv.FormatInt(row.SourceWindow.StartInclusive, 10),
				strconv.FormatInt(row.SourceWindow.EndInclusive, 10),
				strconv.Itoa(row.SourceWindow.FrameCount),
				row.Mapping,
				strconv.FormatBool(row.Equivalent),
				strings.Join(row.Reasons, "; "),
				joinInt64(row.MustKeepFrames),
			}
			if err := writer.Write(record); err != nil {
				return err
			}
		}
	}
	return nil
}

func writePullCSV(writer *csv.Writer, report pull.Report) error {
	if err := writer.Write([]string{
		"shot_id", "source_file", "source_fps", "timeline_fps",
		"source_frame", "source_timecode", "timeline_position",
		"nearest_timeline_frame", "timeline_delta_frames", "playback_speed",
		"must_keep", "label", "equivalent", "exact_boundary", "mapping",
	}); err != nil {
		return err
	}
	for _, shot := range report.Shots {
		for _, row := range shot.PullFrames {
			record := []string{
				shot.ShotID,
				shot.SourceFile,
				formatFloat(shot.SourceFPS),
				formatFloat(report.TimelineFPS),
				strconv.FormatInt(row.SourceFrame, 10),
				row.SourceTimecode,
				formatFloat(row.TimelinePosition),
				strconv.FormatInt(row.NearestTimelineFrame, 10),
				formatFloat(row.TimelineDeltaFrames),
				formatFloat(row.PlaybackSpeed),
				strconv.FormatBool(row.MustKeep),
				row.Label,
				strconv.FormatBool(row.Equivalent),
				strconv.FormatBool(row.ExactBoundary),
				row.Mapping,
			}
			if err := writer.Write(record); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeKeysCSV(writer *csv.Writer, report pull.Report) error {
	if err := writer.Write([]string{
		"shot_id", "source_frame", "source_timecode", "label",
		"timeline_position", "nearest_timeline_frame", "nearest_timeline_timecode",
		"nearest_source_frame", "nearest_source_position",
		"delta_timeline_frames", "delta_source_frames", "playback_speed", "equivalent",
		"selected_by_timeline", "exact_boundary", "selection_status", "reason",
	}); err != nil {
		return err
	}
	for _, shot := range report.Shots {
		for _, row := range shot.MustKeep {
			record := []string{
				shot.ShotID,
				strconv.FormatInt(row.SourceFrame, 10),
				row.SourceTimecode,
				row.Label,
				formatFloat(row.TimelinePosition),
				strconv.FormatInt(row.NearestTimelineFrame, 10),
				row.NearestTimelineTimecode,
				strconv.FormatInt(row.NearestSourceFrame, 10),
				formatFloat(row.NearestSourcePosition),
				formatFloat(row.DeltaTimelineFrames),
				formatFloat(row.DeltaSourceFrames),
				formatFloat(row.PlaybackSpeed),
				strconv.FormatBool(row.Equivalent),
				strconv.FormatBool(row.Selected),
				strconv.FormatBool(row.ExactBoundary),
				row.SelectionStatus,
				row.Reason,
			}
			if err := writer.Write(record); err != nil {
				return err
			}
		}
	}
	return nil
}

func formatFloat(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func joinInt64(values []int64) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, strconv.FormatInt(value, 10))
	}
	return strings.Join(parts, ";")
}
