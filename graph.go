package mixroute

import (
	"fmt"
	"strings"
)

// NodeKind describes how a node participates in the signal graph.
type NodeKind string

const (
	KindSource     NodeKind = "source"
	KindBus        NodeKind = "bus"
	KindEffect     NodeKind = "effect"
	KindCompressor NodeKind = "compressor"
	KindOutput     NodeKind = "output"
)

// IsProcessing reports whether the node transforms or mixes a signal.
func (k NodeKind) IsProcessing() bool {
	switch k {
	case KindBus, KindEffect, KindCompressor:
		return true
	default:
		return false
	}
}

func (k NodeKind) valid() bool {
	switch k {
	case KindSource, KindBus, KindEffect, KindCompressor, KindOutput:
		return true
	default:
		return false
	}
}

// Node is a mixer input, processing stage, or output.
type Node struct {
	ID    string   `json:"id"`
	Kind  NodeKind `json:"kind"`
	Label string   `json:"label,omitempty"`
}

// Send is one directed connection in the processing graph.
type Send struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Batch is an atomic graph update. Sends are applied in declaration order.
type Batch struct {
	Nodes []Node `json:"nodes,omitempty"`
	Sends []Send `json:"sends,omitempty"`
}

// Graph is a directed processing graph. Its slices, not maps, define the
// canonical order so applying a batch never reshuffles existing sends.
type Graph struct {
	nodes    []Node
	sends    []Send
	nodeByID map[string]int
	sendKeys map[sendKey]struct{}
}

type sendKey struct {
	from string
	to   string
}

// NewGraph returns an empty processing graph.
func NewGraph() *Graph {
	return &Graph{
		nodeByID: make(map[string]int),
		sendKeys: make(map[sendKey]struct{}),
	}
}

// AddBatch validates and atomically appends a batch to the graph.
func (g *Graph) AddBatch(batch Batch) error {
	nodes := append([]Node(nil), g.nodes...)
	sends := append([]Send(nil), g.sends...)
	nodeByID := make(map[string]int, len(g.nodeByID)+len(batch.Nodes))
	for id, index := range g.nodeByID {
		nodeByID[id] = index
	}
	sendKeys := make(map[sendKey]struct{}, len(g.sendKeys)+len(batch.Sends))
	for key := range g.sendKeys {
		sendKeys[key] = struct{}{}
	}

	for index, node := range batch.Nodes {
		if err := validateID("node", node.ID); err != nil {
			return fmt.Errorf("node %d: %w", index, err)
		}
		if !node.Kind.valid() {
			return fmt.Errorf("node %q: unknown kind %q", node.ID, node.Kind)
		}
		if _, exists := nodeByID[node.ID]; exists {
			return fmt.Errorf("node %q: duplicate id", node.ID)
		}
		nodeByID[node.ID] = len(nodes)
		nodes = append(nodes, node)
	}

	for index, send := range batch.Sends {
		if err := validateID("send source", send.From); err != nil {
			return fmt.Errorf("send %d: %w", index, err)
		}
		if err := validateID("send destination", send.To); err != nil {
			return fmt.Errorf("send %d: %w", index, err)
		}
		if _, exists := nodeByID[send.From]; !exists {
			return fmt.Errorf("send %d: unknown source node %q", index, send.From)
		}
		if _, exists := nodeByID[send.To]; !exists {
			return fmt.Errorf("send %d: unknown destination node %q", index, send.To)
		}
		key := sendKey{from: send.From, to: send.To}
		if _, exists := sendKeys[key]; exists {
			return fmt.Errorf("send %d: duplicate route %s -> %s", index, send.From, send.To)
		}
		sendKeys[key] = struct{}{}
		sends = append(sends, send)
	}

	g.nodes = nodes
	g.sends = sends
	g.nodeByID = nodeByID
	g.sendKeys = sendKeys
	return nil
}

// ReplaceSends atomically replaces all sends while preserving the order of the
// supplied slice.
func (g *Graph) ReplaceSends(sends []Send) error {
	next := append([]Send(nil), sends...)
	keys := make(map[sendKey]struct{}, len(next))
	for index, send := range next {
		if _, exists := g.nodeByID[send.From]; !exists {
			return fmt.Errorf("send %d: unknown source node %q", index, send.From)
		}
		if _, exists := g.nodeByID[send.To]; !exists {
			return fmt.Errorf("send %d: unknown destination node %q", index, send.To)
		}
		key := sendKey{from: send.From, to: send.To}
		if _, exists := keys[key]; exists {
			return fmt.Errorf("send %d: duplicate route %s -> %s", index, send.From, send.To)
		}
		keys[key] = struct{}{}
	}
	g.sends = next
	g.sendKeys = keys
	return nil
}

// Nodes returns a copy in insertion order.
func (g *Graph) Nodes() []Node {
	return append([]Node(nil), g.nodes...)
}

// Sends returns a copy in stable declaration order.
func (g *Graph) Sends() []Send {
	return append([]Send(nil), g.sends...)
}

func validateID(kind, id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("%s id is empty", kind)
	}
	if id != strings.TrimSpace(id) {
		return fmt.Errorf("%s id %q has surrounding whitespace", kind, id)
	}
	return nil
}
