package audit

import (
	"fmt"
	"strings"
)

// validateManifest separates structural errors (the report cannot be trusted)
// from warnings about incomplete provenance that should still be audited.
func validateManifest(m *Manifest) ([]string, error) {
	var errs []string
	var warnings []string
	addErr := func(format string, args ...any) {
		errs = append(errs, fmt.Sprintf(format, args...))
	}
	addWarn := func(format string, args ...any) {
		warnings = append(warnings, fmt.Sprintf(format, args...))
	}

	if m.Version < 0 || m.Version > 1 {
		addErr("unsupported manifest version %d", m.Version)
	}
	if strings.TrimSpace(m.Shot.ID) == "" {
		addErr("shot.id is required")
	}
	if m.Shot.EndFrame < m.Shot.StartFrame {
		addErr("shot.end_frame (%d) is before shot.start_frame (%d)", m.Shot.EndFrame, m.Shot.StartFrame)
	}
	if strings.TrimSpace(m.Shot.FrameRate) == "" {
		addWarn("shot.frame_rate is empty; frame-based comparisons are still valid")
	}
	if m.Threshold.MAE < 0 || m.Threshold.ChangedFraction < 0 {
		addErr("threshold values cannot be negative")
	}

	sources := make(map[string]Source, len(m.Sources))
	for i, s := range m.Sources {
		if strings.TrimSpace(s.ID) == "" {
			addErr("sources[%d].id is required", i)
			continue
		}
		if _, ok := sources[s.ID]; ok {
			addErr("duplicate source id %q", s.ID)
		}
		sources[s.ID] = s
		if s.Path == "" {
			addWarn("source %q has no path; redo steps can only reference its id", s.ID)
		}
		if s.Kind == "" {
			addWarn("source %q has no kind; intermediate-source detection is limited", s.ID)
		}
	}

	if len(m.Stages) == 0 {
		addErr("at least one stage is required")
	}
	stageIDs := make(map[string]bool, len(m.Stages))
	for i, st := range m.Stages {
		label := fmt.Sprintf("stages[%d]", i)
		if strings.TrimSpace(st.ID) == "" {
			addErr("%s.id is required", label)
		} else {
			label = fmt.Sprintf("stage %q", st.ID)
			if stageIDs[st.ID] {
				addErr("duplicate stage id %q", st.ID)
			}
			stageIDs[st.ID] = true
		}
		if st.Operation == "" {
			addWarn("%s has no operation label", label)
		}
		if st.Render == nil {
			addWarn("%s has no render fingerprint; render equivalence is unknown", label)
		}
		if len(st.Layers) == 0 {
			addWarn("%s has an empty layer stack", label)
		}
		if st.Preserved != nil && st.Preserved.Project && st.Preserved.Path == "" {
			addWarn("%s claims a preserved project but has no path", label)
		}

		layerIDs := make(map[string]bool, len(st.Layers))
		for j, l := range st.Layers {
			ll := fmt.Sprintf("%s layers[%d]", label, j)
			if strings.TrimSpace(l.ID) == "" {
				addErr("%s.id is required", ll)
				continue
			}
			if layerIDs[l.ID] {
				addErr("%s has duplicate layer id %q", label, l.ID)
			}
			layerIDs[l.ID] = true
			if l.Source != "" {
				if _, ok := sources[l.Source]; !ok {
					addWarn("%s layer %q references unknown source %q", label, l.ID, l.Source)
				}
			}
			if l.InFrame != 0 && l.OutFrame != 0 && l.OutFrame < l.InFrame {
				addErr("%s layer %q has out_frame before in_frame", label, l.ID)
			}
			maskIDs := make(map[string]bool, len(l.Masks))
			for k, mask := range l.Masks {
				id := mask.ID
				if id == "" {
					addWarn("%s layer %q masks[%d] has no id; using positional identity", label, l.ID, k)
					id = maskID(mask, k)
				}
				if maskIDs[id] {
					addErr("%s layer %q has duplicate mask id %q", label, l.ID, id)
				}
				maskIDs[id] = true
			}
			effectIDs := make(map[string]bool, len(l.Effects))
			for k, effect := range l.Effects {
				id := effect.ID
				if id == "" {
					addWarn("%s layer %q effects[%d] has no id; using type/position identity", label, l.ID, k)
					id = effectID(effect, k)
				}
				if effectIDs[id] {
					addErr("%s layer %q has duplicate effect id %q", label, l.ID, id)
				}
				effectIDs[id] = true
			}
			for _, from := range append(append([]string(nil), l.FlattenedFrom...), l.MergedFrom...) {
				if from == "" {
					addErr("%s layer %q has an empty merge source id", label, l.ID)
				}
			}
		}
	}

	archiveIDs := make(map[string]bool, len(m.Archives))
	for i, a := range m.Archives {
		label := fmt.Sprintf("archives[%d]", i)
		if strings.TrimSpace(a.ID) == "" {
			addErr("%s.id is required", label)
			continue
		}
		if archiveIDs[a.ID] {
			addErr("duplicate archive id %q", a.ID)
		}
		archiveIDs[a.ID] = true
		if a.Stage != "" && !stageIDs[a.Stage] {
			addWarn("archive %q points at unknown stage %q", a.ID, a.Stage)
		}
		if a.Kind == "" {
			addWarn("archive %q has no kind", a.ID)
		}
		for _, c := range a.Captures {
			switch c {
			case "layers", "masks", "stabilizer", "effects", "sources":
			default:
				addWarn("archive %q has unknown capture category %q", a.ID, c)
			}
		}
	}

	if len(errs) > 0 {
		return warnings, fmt.Errorf("invalid manifest:\n- %s", strings.Join(errs, "\n- "))
	}
	return warnings, nil
}

func sourceKind(s Source) string {
	if s.Kind != "" {
		return s.Kind
	}
	return "unknown"
}

func isIntermediateSource(s Source) bool {
	switch strings.ToLower(s.Kind) {
	case "flattened_render", "pre_render", "comp_render", "intermediate", "baked", "bake":
		return true
	}
	return false
}
