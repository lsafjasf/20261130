package mixer

import "sort"

// MixFrame renders one frame for every endpoint and advances the mixer
// timeline by one frame. The returned map is keyed by endpoint ID; each
// slice has FrameSize() samples.
//
// Routing rules per endpoint:
//   - mix-minus: the endpoint's OwnSource is excluded (no self-echo);
//   - priority: while any connected emergency source has audio this frame,
//     normal sources are attenuated by duckGain and the emergency source is
//     mixed at full gain into every endpoint (including the local monitor);
//   - disconnected sources contribute silence and accrue dropped frames.
func (m *Mixer) MixFrame() map[string][]float64 {
	m.mu.Lock()
	defer m.mu.Unlock()

	index := m.frame
	n := m.frameSize

	type rendered struct {
		samples  []float64
		priority Priority
		active   bool
	}
	frames := make(map[string]rendered, len(m.sources))

	ids := make([]string, 0, len(m.sources))
	for id := range m.sources {
		ids = append(ids, id)
	}
	sort.Strings(ids) // deterministic pull order

	emergencyActive := false
	for _, id := range ids {
		st := m.sources[id]
		r := rendered{priority: st.src.Priority()}
		if st.connected {
			buf := make([]float64, n)
			if st.src.ReadFrame(index, buf) {
				r.samples = buf
				r.active = true
				if r.priority == PriorityEmergency {
					emergencyActive = true
				}
			}
		}
		if !r.active && !st.connected {
			st.stats.DroppedFrames++
			if st.stats.DroppedFrames == 1 {
				st.stats.FirstDropFrame = index
			}
		}
		frames[id] = r
	}

	out := make(map[string][]float64, len(m.endpoints))
	for epID, ep := range m.endpoints {
		mix := make([]float64, n)
		for _, id := range ids {
			r := frames[id]
			if !r.active || id == ep.OwnSource {
				continue // mix-minus: never feed a listener their own source
			}
			gain := 1.0
			if emergencyActive && r.priority != PriorityEmergency {
				gain = m.duckGain
			}
			for i, s := range r.samples {
				mix[i] += s * gain
			}
		}
		out[epID] = mix
	}

	m.frame++
	return out
}
