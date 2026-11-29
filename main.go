package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// multiFlag 支持重复出现的命令行参数。
type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "manifest":
		err = cmdManifest(os.Args[2:])
	case "reconcile":
		err = cmdReconcile(os.Args[2:])
	case "copy":
		err = cmdCopy(os.Args[2:])
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "未知子命令: %s\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `cardaudit: 存储卡三卡两盘扇区级拷贝校验工具（仅用 Go 标准库）

用法:
  cardaudit manifest  --card 卡号=路径 [--card ...] [--disk 盘名=路径 ...]
                       --out 目录 [--sector 512] [--workers 4]
  cardaudit reconcile --card 清单.json [--card ...] --disk 清单.json [--disk ...]
                       [--quarantine 隔离目录] [--quarantine-extra] [--dry-run] --out 报告.json
  cardaudit copy      --card-manifest 清单.json [--card-manifest ...]
                       --disk 名称=根目录 [--disk 名称=根目录]
                       [--quarantine 隔离目录] [--sector 512] [--workers 6] [--out 结果.json]

裁决只依据 SHA-256 内容哈希与媒体容器结构，全程不读取/不比较文件时间。
`)
}

func cmdManifest(args []string) error {
	fs := flag.NewFlagSet("manifest", flag.ContinueOnError)
	var cards, disks multiFlag
	fs.Var(&cards, "card", "存储卡，格式 卡号=挂载路径，可重复（通常三个）")
	fs.Var(&disks, "disk", "目标盘，格式 盘名=挂载路径，可重复（通常两个）；盘内按卡号分子目录")
	outDir := fs.String("out", "manifests", "清单输出目录")
	sector := fs.Int("sector", DefaultSectorSize, "扇区读取块大小（字节）")
	workers := fs.Int("workers", 4, "每卷并发文件数")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if len(cards) == 0 && len(disks) == 0 {
		return fmt.Errorf("至少需要一个 --card 或 --disk")
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return err
	}
	for _, c := range cards {
		cardID, root, ok := strings.Cut(c, "=")
		if !ok || cardID == "" || root == "" {
			return fmt.Errorf("--card 格式应为 卡号=路径，收到 %q", c)
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			return err
		}
		m, err := BuildManifest(ScanOptions{
			Volume: "card", Root: abs, CardID: cardID,
			SectorSize: *sector, Workers: *workers,
		})
		if err != nil {
			return err
		}
		out := filepath.Join(*outDir, "card__"+cardID+".json")
		if err := WriteManifest(out, m); err != nil {
			return err
		}
		fmt.Printf("清单: %s（卡=%s，%d 个文件，%d 字节，扇区 %d）\n",
			out, cardID, m.FileCount, m.TotalBytes, *sector)
	}
	for _, d := range disks {
		diskName, root, ok := strings.Cut(d, "=")
		if !ok || diskName == "" || root == "" {
			return fmt.Errorf("--disk 格式应为 盘名=路径，收到 %q", d)
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			return err
		}
		entries, err := os.ReadDir(abs)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			cardID := e.Name()
			m, err := BuildManifest(ScanOptions{
				Volume:     diskName,
				Root:       filepath.Join(abs, cardID),
				CardID:     cardID,
				SectorSize: *sector,
				Workers:    *workers,
			})
			if err != nil {
				return err
			}
			out := filepath.Join(*outDir, "disk__"+diskName+"__"+cardID+".json")
			if err := WriteManifest(out, m); err != nil {
				return err
			}
			fmt.Printf("清单: %s（盘=%s 卡=%s，%d 个文件，%d 字节，扇区 %d）\n",
				out, diskName, cardID, m.FileCount, m.TotalBytes, *sector)
		}
	}
	return nil
}

func cmdCopy(args []string) error {
	fs := flag.NewFlagSet("copy", flag.ContinueOnError)
	var cardManifests, disks multiFlag
	fs.Var(&cardManifests, "card-manifest", "源卡清单路径，可重复")
	fs.Var(&disks, "disk", "目标盘，格式 名称=根目录，可重复（通常两个）")
	quarantine := fs.String("quarantine", "", "坏副本隔离目录")
	sector := fs.Int("sector", DefaultSectorSize, "扇区读取块大小（字节）")
	workers := fs.Int("workers", 6, "并行拷贝任务数")
	out := fs.String("out", "", "拷贝结果 JSON 输出路径（可选）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if len(cardManifests) == 0 || len(disks) == 0 {
		return fmt.Errorf("copy 需要至少一个 --card-manifest 与一个 --disk")
	}
	cards := make([]*Manifest, 0, len(cardManifests))
	for _, p := range cardManifests {
		m, err := ReadManifest(p)
		if err != nil {
			return err
		}
		cards = append(cards, m)
	}
	diskRoots := map[string]string{}
	for _, d := range disks {
		name, root, ok := strings.Cut(d, "=")
		if !ok {
			return fmt.Errorf("--disk 格式应为 名称=根目录，收到 %q", d)
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(abs, 0o755); err != nil {
			return err
		}
		diskRoots[name] = abs
	}
	tasks := PlanCopyTasks(cards, diskRoots)
	results := RunParallelCopy(tasks, CopyOptions{
		SectorSize:    *sector,
		Workers:       *workers,
		QuarantineDir: *quarantine,
	})
	failed := 0
	for _, r := range results {
		if r.Status != StatusOK {
			failed++
			fmt.Printf("[失败] %s %s %s: %s\n", r.CardID, r.RelPath, r.Status, r.Detail)
		}
	}
	fmt.Printf("拷贝任务 %d，成功 %d，失败 %d\n", len(results), len(results)-failed, failed)
	if *out != "" {
		data, err := json.MarshalIndent(results, "", "  ")
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(*out, data, 0o644); err != nil {
			return err
		}
	}
	if failed > 0 {
		return fmt.Errorf("存在 %d 个失败拷贝任务", failed)
	}
	return nil
}

func cmdReconcile(args []string) error {
	fs := flag.NewFlagSet("reconcile", flag.ContinueOnError)
	var cardPaths, diskPaths multiFlag
	fs.Var(&cardPaths, "card", "源卡清单路径，可重复（通常三个）")
	fs.Var(&diskPaths, "disk", "目标盘清单路径，可重复（通常两个）")
	quarantine := fs.String("quarantine", "", "坏副本隔离目录；为空则只报告不移动")
	quarantineExtra := fs.Bool("quarantine-extra", false, "同时隔离目标盘上的多余文件")
	dryRun := fs.Bool("dry-run", false, "只生成报告，不移动任何文件")
	out := fs.String("out", "reconcile-report.json", "对账报告输出路径")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if len(cardPaths) == 0 || len(diskPaths) == 0 {
		return fmt.Errorf("reconcile 需要至少一个 --card 与一个 --disk")
	}
	cards := make([]*Manifest, 0, len(cardPaths))
	for _, p := range cardPaths {
		m, err := ReadManifest(p)
		if err != nil {
			return fmt.Errorf("读取卡清单 %q: %w", p, err)
		}
		cards = append(cards, m)
	}
	disks := make([]*Manifest, 0, len(diskPaths))
	for _, p := range diskPaths {
		m, err := ReadManifest(p)
		if err != nil {
			return fmt.Errorf("读取盘清单 %q: %w", p, err)
		}
		disks = append(disks, m)
	}
	report, err := Reconcile(cards, disks, ReconcileOptions{
		QuarantineDir:   *quarantine,
		QuarantineExtra: *quarantineExtra,
		DryRun:          *dryRun,
	})
	if err != nil {
		return err
	}
	if err := WriteReport(*out, report); err != nil {
		return err
	}
	bad := report.Summary[StatusTruncated] + report.Summary[StatusCorrupt] +
		report.Summary[StatusMissing] + report.Summary[StatusSourceMediaInvalid]
	fmt.Printf("报告: %s\n", *out)
	for status, n := range report.Summary {
		fmt.Printf("  %-22s %d\n", status, n)
	}
	if bad > 0 {
		return fmt.Errorf("发现 %d 个异常裁决（见报告）", bad)
	}
	return nil
}
