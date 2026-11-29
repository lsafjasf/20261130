package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
)

func digestValue(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func maskFingerprint(m Mask) string {
	m.Note = ""
	return digestValue(m)
}

func stabilizerFingerprint(s Stabilizer) string {
	s.Note = ""
	return digestValue(s)
}

func effectFingerprint(e Effect) string {
	e.Note = ""
	return digestValue(e)
}

func transformFingerprint(t *Transform) string {
	if t == nil {
		return ""
	}
	return digestValue(t)
}

func sourceBindingFingerprint(l Layer) string {
	return digestValue(struct {
		Source   string `json:"source"`
		InFrame  int    `json:"in_frame"`
		OutFrame int    `json:"out_frame"`
		Retime   string `json:"retime"`
	}{l.Source, l.InFrame, l.OutFrame, l.Retime})
}

func maskID(m Mask, index int) string {
	if m.ID != "" {
		return m.ID
	}
	return fmt.Sprintf("mask#%d", index+1)
}

func effectID(e Effect, index int) string {
	if e.ID != "" {
		return e.ID
	}
	if e.Type != "" {
		return fmt.Sprintf("%s#%d", e.Type, index+1)
	}
	return fmt.Sprintf("effect#%d", index+1)
}

func maskKey(layerID, id string) string   { return "mask|" + layerID + "|" + id }
func stabKey(layerID string) string       { return "stabilizer|" + layerID }
func effectKey(layerID, id string) string { return "effect|" + layerID + "|" + id }
func sourceKey(layerID, sourceID string) string {
	return "source|" + layerID + "|" + sourceID
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

func uniqueSorted(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
