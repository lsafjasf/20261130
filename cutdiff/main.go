package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	proxyPath := flag.String("proxy", "", "代理审片版视频路径")
	masterPath := flag.String("master", "", "最终母版视频路径")
	workDir := flag.String("workdir", "", "中间产物目录(默认临时目录)")
	reportPath := flag.String("report", "cutdiff-report.json", "差异报告输出路径(JSON)")
	analyzeFPS := flag.Float64("analyze-fps", 2.0, "画面对齐分析帧率")
	flag.Parse()

	if *proxyPath == "" || *masterPath == "" {
		fmt.Fprintln(os.Stderr, "用法: cutdiff -proxy <审片版> -master <母版> [-workdir d] [-report r.json]")
		os.Exit(2)
	}
	if *workDir == "" {
		dir, err := os.MkdirTemp("", "cutdiff-*")
		if err != nil {
			fatal(err)
		}
		*workDir = dir
	} else {
		if err := os.MkdirAll(*workDir, 0o755); err != nil {
			fatal(err)
		}
	}

	rep, err := run(*proxyPath, *masterPath, *workDir, *analyzeFPS)
	if err != nil {
		fatal(err)
	}
	if err := rep.WriteJSON(*reportPath); err != nil {
		fatal(err)
	}
	abs, _ := filepath.Abs(*reportPath)
	rep.PrintSummary(os.Stdout)
	fmt.Printf("\n完整报告: %s\n", abs)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "错误:", err)
	os.Exit(1)
}
