package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
)

func loadJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func run(takesPath, refsPath, outPath string) error {
	var takes []Take
	if err := loadJSON(takesPath, &takes); err != nil {
		return fmt.Errorf("读取 takes: %w", err)
	}
	var refs []Reference
	if err := loadJSON(refsPath, &refs); err != nil {
		return fmt.Errorf("读取 references: %w", err)
	}
	resolver, err := NewResolver(takes)
	if err != nil {
		return err
	}
	report := resolver.Resolve(refs)
	enc := json.NewEncoder(os.Stdout)
	if outPath != "" && outPath != "-" {
		f, err := os.Create(outPath)
		if err != nil {
			return err
		}
		defer f.Close()
		enc = json.NewEncoder(f)
	}
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}

func main() {
	takes := flag.String("takes", "takes.json", "take 列表 JSON 文件")
	refs := flag.String("refs", "refs.json", "音轨/字幕引用 JSON 文件")
	out := flag.String("out", "-", "报告输出文件，- 表示标准输出")
	flag.Parse()
	if err := run(*takes, *refs, *out); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}
