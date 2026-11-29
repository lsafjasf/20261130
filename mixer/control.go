package mixer

import "fmt"

// AddSource registers a source and marks it connected.
func (m *Mixer) AddSource(src Source) error {
	if src == nil || src.ID() == "" {
		return fmt.Errorf("mixer: source must have a non-empty ID")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.sources[src.ID()]; exists {
		return fmt.Errorf("mixer: source %q already registered", src.ID())
	}
	m.sources[src.ID()] = &sourceState{
		src:       src,
		connected: true,
		stats:     SourceStats{Connected: true},
	}
	return nil
}

// RemoveSource unregisters a source entirely.
func (m *Mixer) RemoveSource(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sources, id)
}

// DisconnectSource simulates/marks a connection drop. While disconnected the
// source contributes silence and dropped frames are counted in its stats.
func (m *Mixer) DisconnectSource(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.sources[id]
	if !ok {
		return fmt.Errorf("mixer: unknown source %q", id)
	}
	st.connected = false
	st.stats.Connected = false
	return nil
}

// ReconnectSource marks a dropped source connected again. The source resumes
// on the mixer's current timeline position; audio missed during the outage
// is not recovered (it stayed silence).
func (m *Mixer) ReconnectSource(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.sources[id]
	if !ok {
		return fmt.Errorf("mixer: unknown source %q", id)
	}
	if !st.connected {
		st.connected = true
		st.stats.Connected = true
		st.stats.Reconnects++
	}
	return nil
}

// Stats returns a snapshot of connection stats per source ID.
func (m *Mixer) Stats() map[string]SourceStats {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]SourceStats, len(m.sources))
	for id, st := range m.sources {
		out[id] = st.stats
	}
	return out
}

// AddEndpoint registers a listener endpoint.
func (m *Mixer) AddEndpoint(ep Endpoint) error {
	if ep.ID == "" {
		return fmt.Errorf("mixer: endpoint must have a non-empty ID")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.endpoints[ep.ID]; exists {
		return fmt.Errorf("mixer: endpoint %q already registered", ep.ID)
	}
	m.endpoints[ep.ID] = ep
	return nil
}

// RemoveEndpoint unregisters an endpoint.
func (m *Mixer) RemoveEndpoint(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.endpoints, id)
}
