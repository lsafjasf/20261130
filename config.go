package mixroute

import (
	"encoding/json"
	"fmt"
	"io"
)

// Config is the JSON input format used by the CLI. Sends, routes, and edges
// are aliases; exactly one may be used. Batches are applied in array order
// after the base sends.
type Config struct {
	Nodes   []Node  `json:"nodes"`
	Sends   []Send  `json:"sends,omitempty"`
	Routes  []Send  `json:"routes,omitempty"`
	Edges   []Send  `json:"edges,omitempty"`
	Batches []Batch `json:"batches,omitempty"`
}

// LoadGraph decodes a strict JSON config and builds its processing graph.
func LoadGraph(r io.Reader) (*Graph, error) {
	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()

	var config Config
	if err := decoder.Decode(&config); err != nil {
		return nil, fmt.Errorf("decode routing config: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("decode routing config: multiple JSON values")
		}
		return nil, fmt.Errorf("decode routing config: %w", err)
	}

	baseSends, err := config.baseSends()
	if err != nil {
		return nil, err
	}

	graph := NewGraph()
	if err := graph.AddBatch(Batch{Nodes: config.Nodes, Sends: baseSends}); err != nil {
		return nil, fmt.Errorf("base batch: %w", err)
	}
	for index, batch := range config.Batches {
		if err := graph.AddBatch(batch); err != nil {
			return nil, fmt.Errorf("batch %d: %w", index+1, err)
		}
	}
	return graph, nil
}

func (c Config) baseSends() ([]Send, error) {
	candidates := [][]Send{c.Sends, c.Routes, c.Edges}
	var sends []Send
	chosen := 0
	for _, candidate := range candidates {
		if candidate == nil {
			continue
		}
		chosen++
		sends = candidate
		if chosen > 1 {
			return nil, fmt.Errorf("use only one of sends, routes, or edges")
		}
	}
	return sends, nil
}
