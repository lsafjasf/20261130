package mixroute

import (
	"fmt"
	"strings"
)

// SignalPath is one complete simple route from a source to an output.
type SignalPath struct {
	Source string
	Output string
	Nodes  []string
}

// String renders the path using the same directional notation as the CLI.
func (p SignalPath) String() string {
	return strings.Join(p.Nodes, " -> ")
}

// Step is a declared send resolved to its source and destination nodes.
type Step struct {
	Order int
	Send  Send
	From  Node
	To    Node
}

// Analysis is the complete pre-execution view of a graph.
type Analysis struct {
	NodeOrder       []string
	ProcessingOrder []string
	OrderComplete   bool
	Paths           []SignalPath
	FeedbackLoops   [][]string
	Steps           []Step
	Warnings        []string
}

// Analyze computes stable effect ordering, all complete signal paths, and all
// elementary feedback loops. It never mutates the graph.
func (g *Graph) Analyze() Analysis {
	analysis := Analysis{}
	active := g.activeSends()

	analysis.FeedbackLoops = g.findFeedbackLoops(active)
	analysis.NodeOrder, analysis.OrderComplete = g.topologicalOrder(active)
	for _, id := range analysis.NodeOrder {
		node, _ := g.node(id)
		if node.Kind.IsProcessing() {
			analysis.ProcessingOrder = append(analysis.ProcessingOrder, id)
		}
	}

	analysis.Paths = g.findSignalPaths(active)
	for index, send := range g.sends {
		from, _ := g.node(send.From)
		to, _ := g.node(send.To)
		analysis.Steps = append(analysis.Steps, Step{
			Order: index + 1,
			Send:  send,
			From:  from,
			To:    to,
		})
	}
	analysis.Warnings = g.collectWarnings(analysis.Paths)
	return analysis
}

func (g *Graph) topologicalOrder(active map[string][]Send) ([]string, bool) {
	indegree := make(map[string]int, len(g.nodes))
	for _, node := range g.nodes {
		indegree[node.ID] = 0
	}
	for _, send := range g.sends {
		indegree[send.To]++
	}

	order := make([]string, 0, len(g.nodes))
	done := make(map[string]bool, len(g.nodes))
	for len(order) < len(g.nodes) {
		found := false
		for _, node := range g.nodes {
			if done[node.ID] || indegree[node.ID] != 0 {
				continue
			}
			done[node.ID] = true
			order = append(order, node.ID)
			for _, send := range active[node.ID] {
				indegree[send.To]--
			}
			found = true
			break
		}
		if !found {
			return order, false
		}
	}
	return order, true
}

func (g *Graph) activeSends() map[string][]Send {
	active := make(map[string][]Send, len(g.nodes))
	for _, send := range g.sends {
		active[send.From] = append(active[send.From], send)
	}
	return active
}

func (g *Graph) findSignalPaths(active map[string][]Send) []SignalPath {
	var paths []SignalPath
	for _, source := range g.nodes {
		if source.Kind != KindSource {
			continue
		}
		path := []string{source.ID}
		visited := map[string]bool{source.ID: true}
		var walk func(string)
		walk = func(current string) {
			node, _ := g.node(current)
			if node.Kind == KindOutput {
				paths = append(paths, SignalPath{
					Source: source.ID,
					Output: node.ID,
					Nodes:  append([]string(nil), path...),
				})
				return
			}
			for _, send := range active[current] {
				if visited[send.To] {
					continue
				}
				visited[send.To] = true
				path = append(path, send.To)
				walk(send.To)
				path = path[:len(path)-1]
				delete(visited, send.To)
			}
		}
		walk(source.ID)
	}
	return paths
}

// findFeedbackLoops enumerates each elementary directed cycle exactly once.
// The lowest insertion index in a cycle is used as its canonical start.
func (g *Graph) findFeedbackLoops(active map[string][]Send) [][]string {
	var loops [][]string
	for start := range g.nodes {
		startID := g.nodes[start].ID
		path := []string{startID}
		onPath := map[string]bool{startID: true}
		var walk func(string)
		walk = func(current string) {
			for _, send := range active[current] {
				next := g.nodeByID[send.To]
				if next == start {
					loops = append(loops, append(append([]string(nil), path...), startID))
					continue
				}
				if next < start || onPath[send.To] {
					continue
				}
				onPath[send.To] = true
				path = append(path, send.To)
				walk(send.To)
				path = path[:len(path)-1]
				delete(onPath, send.To)
			}
		}
		walk(startID)
	}
	return loops
}

func (g *Graph) collectWarnings(paths []SignalPath) []string {
	var warnings []string
	hasSource := false
	hasOutput := false
	sourceHasPath := make(map[string]bool)
	for _, node := range g.nodes {
		switch node.Kind {
		case KindSource:
			hasSource = true
		case KindOutput:
			hasOutput = true
		}
	}
	for _, path := range paths {
		sourceHasPath[path.Source] = true
	}
	for _, node := range g.nodes {
		if node.Kind == KindSource && !sourceHasPath[node.ID] {
			warnings = append(warnings, fmt.Sprintf("source %q has no complete path to an output", node.ID))
		}
	}
	if !hasSource {
		warnings = append(warnings, "graph has no source nodes")
	}
	if !hasOutput {
		warnings = append(warnings, "graph has no output nodes")
	}
	return warnings
}

func (g *Graph) node(id string) (Node, bool) {
	index, ok := g.nodeByID[id]
	if !ok {
		return Node{}, false
	}
	return g.nodes[index], true
}
