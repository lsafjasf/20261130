package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	conform "shotconform"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	flags := flag.NewFlagSet("conform", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	manifestPath := flags.String("manifest", "conform.json", "manifest JSON path, or - for stdin")
	destination := flags.String("dest", "", "destination root (overrides manifest.destination)")
	apply := flags.Bool("apply", false, "publish after a successful preflight")
	jsonOutput := flags.Bool("json", false, "write a machine-readable JSON report")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "conform: unexpected positional arguments")
		return 2
	}

	manifest, err := conform.LoadManifest(*manifestPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "conform: %v\n", err)
		return 2
	}
	if *destination != "" {
		absolute, err := filepath.Abs(*destination)
		if err != nil {
			fmt.Fprintf(os.Stderr, "conform: resolve destination: %v\n", err)
			return 2
		}
		*destination = absolute
	}

	report, err := conform.Analyze(manifest, conform.Options{Destination: *destination})
	if err != nil {
		fmt.Fprintf(os.Stderr, "conform: %v\n", err)
		return 2
	}

	if !report.OK && *jsonOutput {
		writeJSON(report)
		fmt.Fprintln(os.Stderr, "conform: batch contains unmatched renders or conflicts; nothing written")
		return 1
	}
	if !report.OK {
		writeHuman(report, false)
		fmt.Fprintln(os.Stderr, "\nconform: batch contains unmatched renders or conflicts; nothing written")
		return 1
	}

	if !*apply {
		if *jsonOutput {
			writeJSON(report)
		} else {
			writeHuman(report, false)
			fmt.Println("\n预检通过，未写入文件；使用 -apply 发布。")
		}
		return 0
	}

	summary, err := conform.Apply(context.Background(), report)
	if err != nil {
		fmt.Fprintf(os.Stderr, "conform: publish aborted: %v\n", err)
		return 1
	}
	report.Apply = &summary
	if *jsonOutput {
		writeJSON(report)
	} else {
		writeHuman(report, true)
		fmt.Printf("\n发布完成：复制 %d 个，跳过 %d 个。\n", summary.Copied, summary.Skipped)
	}
	return 0
}

func writeJSON(value any) {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		fmt.Fprintf(os.Stderr, "conform: encode report: %v\n", err)
	}
}

func writeHuman(report *conform.Report, applied bool) {
	fmt.Printf("目标目录: %s\n", report.Destination)
	fmt.Printf(
		"渲染 %d；唯一 %d；歧义 %d；无效 %d；冲突 %d；待复制 %d；待跳过 %d\n",
		report.Summary.Renders,
		report.Summary.Unique,
		report.Summary.Ambiguous,
		report.Summary.Invalid,
		report.Summary.Conflicts,
		report.Summary.ToCopy,
		report.Summary.ToSkip,
	)

	if len(report.Unmatched) > 0 {
		fmt.Printf("\n未唯一匹配的渲染 (%d):\n", len(report.Unmatched))
		for _, item := range report.Unmatched {
			fmt.Printf(
				"  #%d %s [%s] %s  %d-%d  version=%s  source=%s\n    %s\n",
				item.Index,
				item.Label,
				item.Status,
				item.File,
				item.StartFrame,
				item.EndFrame,
				item.Version,
				item.SourceSHA256,
				item.Reason,
			)
		}
	}

	if len(report.Conflicts) > 0 {
		fmt.Printf("\n冲突 (%d):\n", len(report.Conflicts))
		for _, conflict := range report.Conflicts {
			fmt.Printf("  %s %v: %s\n", conflict.Kind, conflict.RenderIndexes, conflict.Message)
			if conflict.Destination != "" {
				fmt.Printf("    目标: %s\n", conflict.Destination)
			}
		}
	}

	if len(report.Actions) > 0 {
		fmt.Printf("\n计划 (%d):\n", len(report.Actions))
		for _, action := range report.Actions {
			fmt.Printf("  %-4s #%d %s -> %s\n", action.Kind, action.RenderIndex, action.Source, action.Destination)
		}
	}
	if applied && report.Apply != nil {
		fmt.Printf("\n实际执行：复制 %d 个，跳过 %d 个。\n", report.Apply.Copied, report.Apply.Skipped)
	}
}
