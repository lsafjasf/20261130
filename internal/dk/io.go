package dk

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Load accepts a Report object, an array of frames, or an array of fields.
func Load(r io.Reader) (Report, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return Report{}, err
	}

	var report Report
	if err := json.Unmarshal(data, &report); err == nil && report.Frames != nil {
		normalize(&report)
		return report, nil
	}

	var frames []Frame
	if err := json.Unmarshal(data, &frames); err == nil && len(frames) != 0 {
		report = Report{Interlaced: true, Frames: frames}
		normalize(&report)
		return report, nil
	}

	var fields []Field
	if err := json.Unmarshal(data, &fields); err == nil && len(fields) != 0 {
		report = groupFields(fields)
		normalize(&report)
		return report, nil
	}

	return Report{}, errors.New("input must contain Frames, a frame array, or a field array")
}

// WriteJSON writes the canonical indented report representation.
func WriteJSON(w io.Writer, report Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}

// WriteText writes a compact per-field timeline followed by summary counts.
func WriteText(w io.Writer, report Report) error {
	if _, err := fmt.Fprintln(w, "frame  pts  verdict  flags"); err != nil {
		return err
	}
	for _, frame := range report.Frames {
		if _, err := fmt.Fprintf(w, "%5d %4d  %-10s%s\n",
			frame.FrameNo, frame.StartPTS, frame.Verdict,
			join(frame.Flags)); err != nil {
			return err
		}
		for _, f := range frame.Fields {
			if _, err := fmt.Fprintf(w,
				"  %s f%02d fillPTS=%3d keyPTS=%3d off=%+d crop=(%d,%d) cov=%.3f edge=%d",
				f.Parity, f.FieldNo, f.FillPTS, f.KeyPTS, f.TimingOffset,
				f.CropShift.X, f.CropShift.Y, f.AlphaCoverage, f.EdgePixels); err != nil {
				return err
			}
			if f.HasFillFG {
				if _, err := fmt.Fprintf(w, " fg=(%d,%d)-(%d,%d) key=",
					f.FillFGBBox.Min.X, f.FillFGBBox.Min.Y,
					f.FillFGBBox.Max.X, f.FillFGBBox.Max.Y); err != nil {
					return err
				}
				if f.HasKey {
					if _, err := fmt.Fprintf(w, "(%d,%d)-(%d,%d)",
						f.KeyBBox.Min.X, f.KeyBBox.Min.Y,
						f.KeyBBox.Max.X, f.KeyBBox.Max.Y); err != nil {
						return err
					}
				} else if _, err := fmt.Fprint(w, "-"); err != nil {
					return err
				}
			}
			if len(f.Flags) != 0 {
				if _, err := fmt.Fprintf(w, "  [%s]", join(f.Flags)); err != nil {
					return err
				}
			}
			if _, err := fmt.Fprintln(w); err != nil {
				return err
			}
		}
	}
	_, err := fmt.Fprintf(w,
		"\nsummary: halfframe=%d earlyrelease=%d edgeflicker=%d incoherent=%d cropdrift=%d held=%d missingkey=%d\n",
		report.HalfFrames, report.EarlyReleases, report.EdgeFlickers,
		report.Incoherent, report.CropDrift, report.HeldFields, report.MissingKeys)
	return err
}

func join(values []string) string {
	out := ""
	for i, value := range values {
		if i != 0 {
			out += ","
		}
		out += value
	}
	return out
}

func groupFields(fields []Field) Report {
	report := Report{Interlaced: true}
	for _, field := range fields {
		for len(report.Frames) <= field.FrameNo {
			n := len(report.Frames)
			report.Frames = append(report.Frames, Frame{FrameNo: n, StartPTS: n * 2})
		}
		frame := &report.Frames[field.FrameNo]
		frame.Fields = append(frame.Fields, field)
	}
	return report
}

func normalize(report *Report) {
	for fi := range report.Frames {
		frame := &report.Frames[fi]
		frame.Flags = make([]string, 0)
		for ki := range frame.Fields {
			field := &frame.Fields[ki]
			if len(frame.Fields) == 2 && field.FrameNo == 0 {
				field.FrameNo = frame.FrameNo
			}
			if frame.StartPTS == 0 && ki == 0 {
				frame.StartPTS = field.FillPTS
			}
			if ki == 0 && field.Parity == "" {
				field.Parity = "T"
			}
			if ki == 1 && field.Parity == "" {
				field.Parity = "B"
			}
		}
	}
	if !report.Interlaced {
		for _, frame := range report.Frames {
			if len(frame.Fields) == 2 {
				report.Interlaced = true
				break
			}
		}
	}
}
