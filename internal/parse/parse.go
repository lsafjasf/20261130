// Package parse loads the three raw data sources (continuity report,
// sound files, camera clips) into typed records.
package parse

import (
	"encoding/csv"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"slatematch/internal/model"
)

var (
	sceneRe       = regexp.MustCompile(`^(\d+)([A-Za-z]*)$`)
	soundRe       = regexp.MustCompile(`^(?i:SCN|SCENE)?[ _-]?(\d+)([A-Za-z]*)[ _-]?T(?:ake)?[ _-]?(\d+)[A-Za-z]?(?:[ _-].*)?$`)
	pickupRe      = regexp.MustCompile(`(?i)pick\s*up|pickup|\bPU\b|补拍`)
	timestampFmts = []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
	}
)

// NormalizeScene canonicalizes a scene label: trim, uppercase,
// "2 a" -> "2A", "03" -> "3". The base number plus an optional letter
// suffix (used by some productions for pickups) is preserved.
func NormalizeScene(raw string) (string, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return "", fmt.Errorf("empty scene label")
	}
	m := sceneRe.FindStringSubmatch(s)
	if m == nil {
		return "", fmt.Errorf("unrecognized scene label %q", raw)
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return "", fmt.Errorf("bad scene number in %q", raw)
	}
	return strconv.Itoa(n) + strings.ToUpper(m[2]), nil
}

// SceneBase returns the numeric base of a canonical scene id.
func SceneBase(scene string) string {
	if m := sceneRe.FindStringSubmatch(scene); m != nil {
		return m[1]
	}
	return scene
}

func IsPickupNote(note string) bool {
	return pickupRe.MatchString(note)
}

func parseTime(raw string) (time.Time, bool, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false, nil
	}
	for _, f := range timestampFmts {
		if t, err := time.Parse(f, raw); err == nil {
			return t, true, nil
		}
	}
	return time.Time{}, false, fmt.Errorf("unrecognized timestamp %q", raw)
}

func parseInt(raw, field string, line int) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("line %d: empty %s", line, field)
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("line %d: bad %s %q", line, field, raw)
	}
	return n, nil
}

type header map[string]int

func readCSV(path string) (header, [][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.TrimLeadingSpace = true
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("%s: empty file", path)
	}
	h := header{}
	for i, name := range rows[0] {
		h[strings.ToLower(strings.TrimSpace(name))] = i
	}
	return h, rows[1:], nil
}

func (h header) get(row []string, key string) string {
	i, ok := h[key]
	if !ok || i >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[i])
}

func (h header) require(row []string, key, path string, line int) (string, error) {
	v := h.get(row, key)
	if v == "" {
		return "", fmt.Errorf("%s line %d: missing column %q", path, line, key)
	}
	return v, nil
}

// ParseSoundFilename extracts scene and take from names like
// "SCN12_T03.wav", "3A-T2_PU.wav", "12T04 ambient.wav".
func ParseSoundFilename(name string) (scene string, take int, err error) {
	base := name
	if i := strings.LastIndex(base, "."); i >= 0 {
		base = base[:i]
	}
	m := soundRe.FindStringSubmatch(base)
	if m == nil {
		return "", 0, fmt.Errorf("cannot parse scene/take from filename %q", name)
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return "", 0, fmt.Errorf("bad scene number in filename %q", name)
	}
	tk, err := strconv.Atoi(m[3])
	if err != nil {
		return "", 0, fmt.Errorf("bad take number in filename %q", name)
	}
	return strconv.Itoa(n) + strings.ToUpper(m[2]), tk, nil
}

// LoadSlates reads the continuity report CSV.
func LoadSlates(path string) ([]*model.SlateRow, error) {
	h, rows, err := readCSV(path)
	if err != nil {
		return nil, err
	}
	out := make([]*model.SlateRow, 0, len(rows))
	for idx, row := range rows {
		if isBlank(row) {
			continue
		}
		line := idx + 2
		rawScene, err := h.require(row, "scene", path, line)
		if err != nil {
			return nil, err
		}
		scene, err := NormalizeScene(rawScene)
		if err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, line, err)
		}
		take, err := parseInt(h.get(row, "take"), "take", line)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		at, hasTime, err := parseTime(h.get(row, "time"))
		if err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, line, err)
		}
		notes := h.get(row, "notes")
		out = append(out, &model.SlateRow{
			Line:     line,
			RawScene: rawScene,
			Scene:    scene,
			Take:     take,
			Shot:     h.get(row, "shot"),
			At:       at,
			HasTime:  hasTime,
			Notes:    notes,
			Pickup:   IsPickupNote(notes),
		})
	}
	return out, nil
}

// LoadSounds reads the sound-department CSV. Scene/take come from the
// filename; optional scene/take columns are used only for cross checks.
func LoadSounds(path string) ([]*model.SoundRecord, error) {
	h, rows, err := readCSV(path)
	if err != nil {
		return nil, err
	}
	out := make([]*model.SoundRecord, 0, len(rows))
	for idx, row := range rows {
		if isBlank(row) {
			continue
		}
		line := idx + 2
		file, err := h.require(row, "file", path, line)
		if err != nil {
			return nil, err
		}
		scene, take, perr := ParseSoundFilename(file)
		note := h.get(row, "notes")
		if perr != nil && !IsPickupNote(note) {
			return nil, fmt.Errorf("%s line %d: %w", path, line, perr)
		}
		// Explicit columns, if present, must agree with the filename.
		if raw := h.get(row, "scene"); raw != "" {
			col, err := NormalizeScene(raw)
			if err != nil {
				return nil, fmt.Errorf("%s line %d: %w", path, line, err)
			}
			if perr == nil && col != scene {
				return nil, fmt.Errorf("%s line %d: scene column %q disagrees with filename %q",
					path, line, col, scene)
			}
			scene = col
		}
		if raw := h.get(row, "take"); raw != "" {
			col, err := parseInt(raw, "take", line)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			if perr == nil && col != take {
				return nil, fmt.Errorf("%s line %d: take column %d disagrees with filename %d",
					path, line, col, take)
			}
			take = col
		}
		if perr != nil && scene == "" {
			return nil, fmt.Errorf("%s line %d: %w", path, line, perr)
		}
		at, hasTime, err := parseTime(h.get(row, "time"))
		if err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, line, err)
		}
		dur, _ := strconv.Atoi(h.get(row, "duration_sec"))
		out = append(out, &model.SoundRecord{
			Line:        line,
			File:        file,
			RawScene:    h.get(row, "scene"),
			Scene:       scene,
			Take:        take,
			At:          at,
			HasTime:     hasTime,
			DurationSec: dur,
			Pickup:      IsPickupNote(note),
		})
	}
	return out, nil
}

// LoadCamera reads the camera-department CSV.
func LoadCamera(path string) ([]*model.CameraClip, error) {
	h, rows, err := readCSV(path)
	if err != nil {
		return nil, err
	}
	out := make([]*model.CameraClip, 0, len(rows))
	for idx, row := range rows {
		if isBlank(row) {
			continue
		}
		line := idx + 2
		clip, err := h.require(row, "clip", path, line)
		if err != nil {
			return nil, err
		}
		shot, err := h.require(row, "shot", path, line)
		if err != nil {
			return nil, err
		}
		rawScene := h.get(row, "scene")
		var scene string
		if rawScene != "" {
			scene, err = NormalizeScene(rawScene)
			if err != nil {
				return nil, fmt.Errorf("%s line %d: %w", path, line, err)
			}
		}
		var take int
		hasTake := false
		if raw := h.get(row, "take"); raw != "" {
			take, err = parseInt(raw, "take", line)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			hasTake = true
		}
		at, hasTime, err := parseTime(h.get(row, "time"))
		if err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, line, err)
		}
		notes := h.get(row, "notes")
		out = append(out, &model.CameraClip{
			Line:     line,
			Clip:     clip,
			Shot:     shot,
			Camera:   h.get(row, "camera"),
			RawScene: rawScene,
			Scene:    scene,
			Take:     take,
			HasTake:  hasTake,
			At:       at,
			HasTime:  hasTime,
			Pickup:   IsPickupNote(notes),
		})
	}
	return out, nil
}

func isBlank(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// LoadAll is a convenience helper loading all three sources at once.
func LoadAll(slatePath, soundPath, cameraPath string) (
	[]*model.SlateRow, []*model.SoundRecord, []*model.CameraClip, error) {
	slates, err := LoadSlates(slatePath)
	if err != nil {
		return nil, nil, nil, err
	}
	sounds, err := LoadSounds(soundPath)
	if err != nil {
		return nil, nil, nil, err
	}
	clips, err := LoadCamera(cameraPath)
	if err != nil {
		return nil, nil, nil, err
	}
	return slates, sounds, clips, nil
}
