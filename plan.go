package mixroute

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// ErrFeedbackLoop marks a plan that cannot be executed safely.
var ErrFeedbackLoop = errors.New("feedback loop detected")

// FeedbackLoopError lists every feedback loop found in the graph.
type FeedbackLoopError struct {
	Loops [][]string
}

func (e *FeedbackLoopError) Error() string {
	rendered := make([]string, 0, len(e.Loops))
	for _, loop := range e.Loops {
		rendered = append(rendered, strings.Join(loop, " -> "))
	}
	return fmt.Sprintf("%s: %s", ErrFeedbackLoop, strings.Join(rendered, "; "))
}

func (e *FeedbackLoopError) Unwrap() error {
	return ErrFeedbackLoop
}

// Plan is a pre-execution snapshot of a processing graph.
type Plan struct {
	Nodes    []Node
	Sends    []Send
	Analysis Analysis
}

// NewPlan analyzes a graph and snapshots its nodes and sends.
func NewPlan(graph *Graph) *Plan {
	return &Plan{
		Nodes:    graph.Nodes(),
		Sends:    graph.Sends(),
		Analysis: graph.Analyze(),
	}
}

// Validate blocks execution when a feedback loop exists.
func (p *Plan) Validate() error {
	if len(p.Analysis.FeedbackLoops) == 0 {
		return nil
	}
	return &FeedbackLoopError{Loops: cloneLoops(p.Analysis.FeedbackLoops)}
}

// Execute validates the plan, then applies each send in stable declaration
// order. Validation happens before the first callback invocation.
func (p *Plan) Execute(apply func(Step) error) error {
	if err := p.Validate(); err != nil {
		return err
	}
	for _, step := range p.Analysis.Steps {
		if apply != nil {
			if err := apply(step); err != nil {
				return fmt.Errorf("apply send %d (%s -> %s): %w", step.Order, step.Send.From, step.Send.To, err)
			}
		}
	}
	return nil
}

// ExecuteWithPreview renders the complete plan before performing validation
// and execution. An invalid plan is still fully rendered first.
func (p *Plan) ExecuteWithPreview(w io.Writer, apply func(Step) error) error {
	if err := p.Render(w); err != nil {
		return err
	}
	return p.Execute(apply)
}

// Render writes the complete routing plan in a stable, human-readable form.
func (p *Plan) Render(w io.Writer) error {
	var b strings.Builder
	fmt.Fprintln(&b, "Routing plan (pre-execution)")
	fmt.Fprintln(&b, "============================")
	fmt.Fprintf(&b, "Graph: %d nodes, %d sends\n\n", len(p.Nodes), len(p.Sends))

	fmt.Fprintln(&b, "Effect order:")
	if len(p.Analysis.ProcessingOrder) == 0 {
		fmt.Fprintln(&b, "  (none)")
	} else {
		for index, id := range p.Analysis.ProcessingOrder {
			node, _ := findNode(p.Nodes, id)
			fmt.Fprintf(&b, "  %d. %s [%s]\n", index+1, id, node.Kind)
		}
	}
	if !p.Analysis.OrderComplete && len(p.Analysis.FeedbackLoops) > 0 {
		fmt.Fprintln(&b, "  (incomplete: feedback loop detected)")
	}
	fmt.Fprintln(&b)

	fmt.Fprintln(&b, "Send order (stable):")
	if len(p.Analysis.Steps) == 0 {
		fmt.Fprintln(&b, "  (none)")
	} else {
		for _, step := range p.Analysis.Steps {
			fmt.Fprintf(&b, "  %02d. %s -> %s\n", step.Order, step.Send.From, step.Send.To)
		}
	}
	fmt.Fprintln(&b)

	fmt.Fprintln(&b, "Signal paths:")
	sourceFound := false
	for _, node := range p.Nodes {
		if node.Kind != KindSource {
			continue
		}
		sourceFound = true
		fmt.Fprintf(&b, "  [%s]\n", node.ID)
		found := false
		for _, path := range p.Analysis.Paths {
			if path.Source != node.ID {
				continue
			}
			found = true
			fmt.Fprintf(&b, "    %s\n", path.String())
		}
		if !found {
			fmt.Fprintln(&b, "    (no complete path to output)")
		}
	}
	if !sourceFound {
		fmt.Fprintln(&b, "  (no source nodes)")
	}
	fmt.Fprintln(&b)

	fmt.Fprintln(&b, "Feedback loops:")
	if len(p.Analysis.FeedbackLoops) == 0 {
		fmt.Fprintln(&b, "  (none)")
	} else {
		for _, loop := range p.Analysis.FeedbackLoops {
			fmt.Fprintf(&b, "  %s\n", strings.Join(loop, " -> "))
		}
	}

	if len(p.Analysis.Warnings) > 0 {
		fmt.Fprintln(&b)
		fmt.Fprintln(&b, "Warnings:")
		for _, warning := range p.Analysis.Warnings {
			fmt.Fprintf(&b, "  - %s\n", warning)
		}
	}

	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "Validation:")
	if len(p.Analysis.FeedbackLoops) > 0 {
		fmt.Fprintln(&b, "  BLOCKED: feedback loop detected; execution is not allowed")
	} else {
		fmt.Fprintln(&b, "  ready to execute")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func findNode(nodes []Node, id string) (Node, bool) {
	for _, node := range nodes {
		if node.ID == id {
			return node, true
		}
	}
	return Node{}, false
}

func cloneLoops(loops [][]string) [][]string {
	cloned := make([][]string, 0, len(loops))
	for _, loop := range loops {
		cloned = append(cloned, append([]string(nil), loop...))
	}
	return cloned
}
