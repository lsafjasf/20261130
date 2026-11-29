package main

import (
	"os"
	"regexp"
	"strconv"
	"strings"
)

type Cue struct {
	Start, End float64
	Text       string
}

var srtTimeRe = regexp.MustCompile(`(\d+):(\d+):(\d+)[,.](\d+)\s*-` + `->\s*(\d+):(\d+):(\d+)[,.](\d+)`)

func parseSRT(path string) ([]Cue, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	blocks := regexp.MustCompile(`\r?\n\r?\n`).Split(strings.TrimSpace(string(raw)), -1)
	var cues []Cue
	for _, b := range blocks {
		m := srtTimeRe.FindStringSubmatch(b)
		if m == nil {
			continue
		}
		toSec := func(h, mnt, s, ms string) float64 {
			hh, _ := strconv.Atoi(h)
			mm, _ := strconv.Atoi(mnt)
			ss, _ := strconv.Atoi(s)
			msv, _ := strconv.Atoi(ms)
			return float64(hh*3600+mm*60+ss) + float64(msv)/1000.0
		}
		text := ""
		if idx := strings.Index(b, "-"+">"); idx >= 0 {
			if nl := strings.Index(b[idx:], "\n"); nl >= 0 {
				text = strings.TrimSpace(b[idx+nl:])
			}
		}
		text = strings.Join(strings.Fields(text), " ")
		cues = append(cues, Cue{
			Start: toSec(m[1], m[2], m[3], m[4]),
			End:   toSec(m[5], m[6], m[7], m[8]),
			Text:  text,
		})
	}
	return cues, nil
}

func normalizeText(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}
