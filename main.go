package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"fanreducer/internal/fan"
	"fanreducer/internal/wavio"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("fanreducer", flag.ContinueOnError)
	fs.SetOutput(stderr)
	input := fs.String("in", "", "输入 PCM/float WAV 文件")
	output := fs.String("out", "-", "输出文件，- 表示标准输出")
	format := fs.String("format", "json", "输出格式：json 或 text")
	frameMS := fs.Float64("frame-ms", 0, "分析窗长毫秒，0 为自动")
	hopMS := fs.Float64("hop-ms", 0, "帧移毫秒，0 为窗长/4")
	minFanHz := fs.Float64("min-fan-hz", 40, "风扇基频搜索下限")
	maxFanHz := fs.Float64("max-fan-hz", 500, "风扇基频搜索上限")
	blades := fs.Int("blades", 0, "风扇叶片数；大于 0 时输出 RPM 估值")
	guardMS := fs.Int("speech-guard-ms", 120, "句子首尾保护带毫秒")
	vadMarginDB := fs.Float64("vad-margin-db", 7, "语音起始高于底噪的 dB 数")
	maxSegmentS := fs.Float64("max-segment-s", 4, "非语音建议最大分段秒数")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "用法: fanreducer -in interview.wav [-out report.json] [-format json|text]")
		fmt.Fprintln(stderr, "分析机头麦克风风扇谐波、转速周期与语音活动，输出分段降噪建议。")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *input == "" && fs.NArg() > 0 {
		*input = fs.Arg(0)
	}
	if *input == "" {
		fs.Usage()
		return errors.New("必须指定 -in")
	}
	if fs.NArg() > 1 {
		return errors.New("只接受一个输入文件")
	}
	if *format != "json" && *format != "text" {
		return fmt.Errorf("不支持的输出格式 %q", *format)
	}

	audio, err := wavio.ReadFile(*input)
	if err != nil {
		return err
	}
	opts := fan.Options{
		MinFanHz:    *minFanHz,
		MaxFanHz:    *maxFanHz,
		SpeechGuard: time.Duration(*guardMS) * time.Millisecond,
		VADMarginDB: *vadMarginDB,
		FanBlades:   *blades,
		MaxSegment:  time.Duration(*maxSegmentS * float64(time.Second)),
	}
	if *frameMS > 0 {
		opts.FrameSize = int(*frameMS * float64(audio.SampleRate) / 1000)
	}
	if *hopMS > 0 {
		opts.HopSize = int(*hopMS * float64(audio.SampleRate) / 1000)
	}
	report, err := fan.Analyze(audio.Samples, audio.SampleRate, opts)
	if err != nil {
		return err
	}
	report.Input = *input

	writer := stdout
	var file *os.File
	if *output != "-" {
		file, err = os.Create(*output)
		if err != nil {
			return fmt.Errorf("创建输出: %w", err)
		}
		defer file.Close()
		writer = file
	}

	switch *format {
	case "json":
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(report); err != nil {
			return fmt.Errorf("写 JSON: %w", err)
		}
	case "text":
		if err := fan.WriteText(writer, report); err != nil {
			return fmt.Errorf("写文本报告: %w", err)
		}
	}
	return nil
}
