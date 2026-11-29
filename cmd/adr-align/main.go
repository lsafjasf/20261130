package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"adr-align/internal/adr"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "adr-align:", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		projectPath string
		jsonOut     bool
		outPath     string
		fps         string
		timecode    string
	)
	flag.StringVar(&projectPath, "project", "", "输入 project JSON 路径（也可作为唯一位置参数）")
	flag.BoolVar(&jsonOut, "json", false, "输出 JSON 而不是文本报告")
	flag.StringVar(&outPath, "out", "", "写入文件，默认写到 stdout")
	flag.StringVar(&fps, "fps", "", "覆盖 project 中的 fps")
	flag.StringVar(&timecode, "timecode", "", "覆盖时间码模式: auto, ndf, df")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "用法: adr-align -project project.json [-json] [-out report]\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if projectPath == "" && flag.NArg() == 1 {
		projectPath = flag.Arg(0)
	}
	if projectPath == "" {
		flag.Usage()
		return fmt.Errorf("缺少 -project")
	}
	if flag.NArg() > 1 || (flag.NArg() == 1 && flag.Arg(0) != projectPath) {
		return fmt.Errorf("只接受一个 project 路径")
	}
	project, err := adr.LoadProject(projectPath)
	if err != nil {
		return err
	}
	if fps != "" {
		project.FPS = adr.FrameRate(fps)
	}
	if timecode != "" {
		project.Timecode = timecode
	}
	report, err := adr.Analyze(project)
	if err != nil {
		return err
	}

	var w io.Writer = os.Stdout
	var file *os.File
	if outPath != "" {
		file, err = os.Create(outPath)
		if err != nil {
			return err
		}
		defer func() {
			if file != nil {
				_ = file.Close()
			}
		}()
		w = file
	}
	if jsonOut {
		err = adr.WriteJSON(w, report)
	} else {
		err = adr.WriteText(w, report)
	}
	if err != nil {
		return err
	}
	if file != nil {
		if err := file.Close(); err != nil {
			return err
		}
		file = nil
	}
	return nil
}
