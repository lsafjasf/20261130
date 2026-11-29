package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"vfxconform/internal/audit"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("vfxconform", flag.ContinueOnError)
	fs.SetOutput(stderr)
	input := fs.String("input", "", "回套清单 JSON；使用 - 从 stdin 读取")
	format := fs.String("format", "json", "输出格式：json 或 text")
	out := fs.String("out", "-", "输出文件；- 表示 stdout")
	failOnLoss := fs.Bool("fail-on-loss", false, "发现不可逆合并或不可逆参数丢失时返回 2")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "用法: vfxconform -input manifest.json [-format json|text] [-out report.json]")
		fmt.Fprintln(stderr, "")
		fmt.Fprintln(stderr, "比较层栈、输入源和渲染指纹，定位最早的不可逆压平/合并点。")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if *input == "" || fs.NArg() != 0 {
		fs.Usage()
		return 1
	}
	if *format != "json" && *format != "text" {
		fmt.Fprintf(stderr, "vfxconform: 未知格式 %q\n", *format)
		return 1
	}

	var reader io.Reader
	if *input == "-" {
		reader = stdin
	} else {
		f, err := os.Open(*input)
		if err != nil {
			fmt.Fprintf(stderr, "vfxconform: %v\n", err)
			return 1
		}
		defer f.Close()
		reader = f
	}
	m, err := audit.ReadManifest(reader)
	if err != nil {
		fmt.Fprintf(stderr, "vfxconform: %v\n", err)
		return 1
	}
	report, err := audit.Analyze(m)
	if err != nil {
		fmt.Fprintf(stderr, "vfxconform: %v\n", err)
		if strings.Contains(err.Error(), "invalid manifest") {
			return 3
		}
		return 1
	}

	var data []byte
	if *format == "text" {
		data = []byte(audit.FormatText(report))
	} else {
		data, err = json.MarshalIndent(report, "", "  ")
		if err != nil {
			fmt.Fprintf(stderr, "vfxconform: encode report: %v\n", err)
			return 1
		}
		data = append(data, '\n')
	}
	if *out == "-" {
		if _, err := stdout.Write(data); err != nil {
			fmt.Fprintf(stderr, "vfxconform: %v\n", err)
			return 1
		}
	} else if err := os.WriteFile(*out, data, 0o644); err != nil {
		fmt.Fprintf(stderr, "vfxconform: %v\n", err)
		return 1
	}
	if *failOnLoss && report.Summary.Irreversible {
		return 2
	}
	return 0
}
