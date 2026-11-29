package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"mixroute"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("mixroute", flag.ContinueOnError)
	flags.SetOutput(stderr)
	input := flags.String("input", "-", "routing JSON file (default: stdin)")
	execute := flags.Bool("execute", false, "apply sends after rendering the complete plan")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: mixroute [-input routing.json] [-execute]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() > 1 {
		flags.Usage()
		return 2
	}
	if flags.NArg() == 1 {
		if *input != "-" {
			fmt.Fprintln(stderr, "mixroute: use either -input or a positional file, not both")
			return 2
		}
		*input = flags.Arg(0)
	}

	reader := stdin
	if *input != "-" {
		file, err := os.Open(*input)
		if err != nil {
			fmt.Fprintf(stderr, "mixroute: open input: %v\n", err)
			return 1
		}
		defer file.Close()
		reader = file
	}

	graph, err := mixroute.LoadGraph(reader)
	if err != nil {
		fmt.Fprintf(stderr, "mixroute: %v\n", err)
		return 1
	}
	plan := mixroute.NewPlan(graph)
	if err := plan.Render(stdout); err != nil {
		fmt.Fprintf(stderr, "mixroute: render plan: %v\n", err)
		return 1
	}
	if err := plan.Validate(); err != nil {
		fmt.Fprintf(stderr, "mixroute: execution blocked: %v\n", err)
		return 1
	}
	if !*execute {
		fmt.Fprintln(stdout, "\nDry run: no sends were applied. Use -execute to apply them.")
		return 0
	}

	fmt.Fprintln(stdout, "\nExecuting:")
	err = plan.Execute(func(step mixroute.Step) error {
		_, err := fmt.Fprintf(stdout, "  apply %02d: %s -> %s\n", step.Order, step.Send.From, step.Send.To)
		return err
	})
	if err != nil {
		fmt.Fprintf(stderr, "mixroute: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "\nExecuted %d sends in stable order.\n", len(plan.Sends))
	return 0
}
