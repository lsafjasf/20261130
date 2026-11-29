package main

import (
	"encoding/csv"
	"fmt"
	"math"
	"os"
)

func writeLens(path string) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	rows := [][]string{
		{"# default_tolerance_mm=0.3"},
		{"mark_index", "distance_m", "label", "expected_focal_mm", "focal_tolerance_mm"},
		{"0", "1.0", "1m", "35.0", "0.3"},
		{"1", "1.5", "1.5m", "34.6", "0.3"},
		{"2", "2.5", "2.5m", "34.3", "0.3"},
		{"3", "3.0", "3m", "34.1", "0.3"},
		{"4", "5.0", "5m", "33.9", "0.3"},
		{"5", "inf", "infinity", "33.7", "0.3"},
	}
	for _, row := range rows {
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	return writer.Error()
}

func writePulls(path string, pulls []pullSpec) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()
	if err := writer.Write([]string{"pull_id", "time_s", "from_distance_m", "to_distance_m"}); err != nil {
		return err
	}
	for _, pull := range pulls {
		row := []string{
			pull.id,
			fmt.Sprintf("%.2f", pull.time),
			distanceCell(pull.from),
			distanceCell(pull.to),
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	return writer.Error()
}

func writeFrames(path string, frames []frameSpec) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()
	if err := writer.Write([]string{"frame", "time_s", "focus_mark", "focal_length_mm"}); err != nil {
		return err
	}
	for _, frame := range frames {
		markCell := ""
		if frame.mark >= 0 {
			markCell = fmt.Sprintf("%d", frame.mark)
		}
		focalCell := ""
		if frame.focal != 0 {
			focalCell = fmt.Sprintf("%.2f", frame.focal)
		}
		row := []string{
			fmt.Sprintf("%d", frame.number),
			fmt.Sprintf("%.3f", float64(frame.number)/25.0),
			markCell,
			focalCell,
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	return writer.Error()
}

func distanceCell(distance float64) string {
	if math.IsInf(distance, 1) {
		return "inf"
	}
	return fmt.Sprintf("%.2f", distance)
}
