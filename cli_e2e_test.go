package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var cardauditBin string

func TestMain(m *testing.M) {
	bin := filepath.Join(os.TempDir(), "cardaudit-e2e")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		os.Exit(1)
	}
	cardauditBin = bin
	os.Exit(m.Run())
}

func runCLI(t *testing.T, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(cardauditBin, args...)
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("启动 CLI 失败: %v", err)
		}
	}
	return string(out), code
}

func TestCLIEndToEnd(t *testing.T) {
	root := t.TempDir()
	cardsDir := filepath.Join(root, "cards")
	disksDir := filepath.Join(root, "disks")
	cardIDs := []string{"card-1", "card-2", "card-3"}

	// 1. 三张卡的源数据。
	for _, c := range cardIDs {
		base := filepath.Join(cardsDir, c)
		writeFile(t, filepath.Join(base, "DCIM", "a.jpg"), makeJPEG([]byte("photo-"+c)))
		writeFile(t, filepath.Join(base, "DCIM", "b.png"), makePNG())
		writeFile(t, filepath.Join(base, "video", "c.mp4"), makeMP4())
		writeFile(t, filepath.Join(base, "notes.txt"), []byte("note-"+c))
		// 故意打乱时间，证明裁决不依赖 mtime。
		_ = os.Chtimes(filepath.Join(base, "notes.txt"),
			time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC),
			time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC))
	}

	// 2. 两个盘做完整拷贝（模拟并行落盘后的初始状态）。
	for _, d := range []string{"disk-1", "disk-2"} {
		for _, c := range cardIDs {
			src := filepath.Join(cardsDir, c)
			dst := filepath.Join(disksDir, d, c)
			if err := copyTree(src, dst); err != nil {
				t.Fatal(err)
			}
		}
	}
	// 注入故障：截断、同长度篡改、缺失、多余文件。
	jp := filepath.Join(disksDir, "disk-1", "card-1", "DCIM", "a.jpg")
	full, err := os.ReadFile(jp)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, jp, full[:len(full)-2])

	note := filepath.Join(disksDir, "disk-2", "card-2", "notes.txt")
	nb, _ := os.ReadFile(note)
	nb[0] = 'X'
	writeFile(t, note, nb)
	if err := os.Remove(filepath.Join(disksDir, "disk-2", "card-3", "notes.txt")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(disksDir, "disk-2", "card-3", "DCIM", "rogue.jpg"),
		makeJPEG([]byte("extra")))

	// 3. 生成五份清单（三卡两盘，盘按卡号子目录拆分）。
	manDir := filepath.Join(root, "manifests")
	args := []string{"manifest", "--out", manDir, "--sector", "512"}
	for _, c := range cardIDs {
		args = append(args, "--card", c+"="+filepath.Join(cardsDir, c))
	}
	for _, d := range []string{"disk-1", "disk-2"} {
		args = append(args, "--disk", d+"="+filepath.Join(disksDir, d))
	}
	if out, code := runCLI(t, args...); code != 0 {
		t.Fatalf("manifest 退出码 %d: %s", code, out)
	}
	manFiles, err := filepath.Glob(filepath.Join(manDir, "*.json"))
	if err != nil || len(manFiles) != 9 { // 3 卡 + 2 盘 × 3 卡
		t.Fatalf("清单文件数量异常: %d (%v)", len(manFiles), err)
	}
	// 清单不得携带任何时间字段，且必须含扇区读取长度。
	for _, mf := range manFiles {
		raw, _ := os.ReadFile(mf)
		s := string(raw)
		if strings.Contains(s, "time") || strings.Contains(s, "mod") || strings.Contains(s, "Mod") {
			t.Fatalf("清单 %s 含时间相关字段", mf)
		}
		if !strings.Contains(s, "sector_read_len") {
			t.Fatalf("清单 %s 缺少 sector_read_len", mf)
		}
	}

	// 4. 对账并隔离坏副本。
	reportPath := filepath.Join(root, "report.json")
	qDir := filepath.Join(root, "quarantine")
	rargs := []string{"reconcile", "--out", reportPath, "--quarantine", qDir,
		"--quarantine-extra"}
	for _, c := range cardIDs {
		rargs = append(rargs, "--card", filepath.Join(manDir, "card__"+c+".json"))
	}
	diskMans, _ := filepath.Glob(filepath.Join(manDir, "disk__*.json"))
	for _, dm := range diskMans {
		rargs = append(rargs, "--disk", dm)
	}
	out, code := runCLI(t, rargs...)
	if code != 1 {
		t.Fatalf("reconcile 发现故障时应返回 1，实际 %d: %s", code, out)
	}
	reportRaw, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	var report ReconcileReport
	if err := json.Unmarshal(reportRaw, &report); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{
		StatusTruncated: 1, StatusCorrupt: 1, StatusMissing: 1, StatusExtra: 1,
	}
	for st, n := range want {
		if report.Summary[st] != n {
			t.Fatalf("状态 %s 计数=%d，期望 %d；报告: %s", st, report.Summary[st], n, reportRaw)
		}
	}
	qMoved, _ := filepath.Glob(filepath.Join(qDir, "**", "*"))
	if len(qMoved) < 3 { // 截断 + 损坏 + 多余
		t.Fatalf("隔离区文件数异常: %v", qMoved)
	}
	if _, err := os.Stat(jp); !os.IsNotExist(err) {
		t.Fatal("截断副本未从盘上移走")
	}

	// 5. 用 copy 子命令向两个全新空盘并行拷贝，再对账应全部健康。
	fresh := filepath.Join(root, "fresh")
	cargs := []string{"copy", "--sector", "512", "--workers", "6",
		"--disk", "disk-1=" + filepath.Join(fresh, "disk-1"),
		"--disk", "disk-2=" + filepath.Join(fresh, "disk-2")}
	for _, c := range cardIDs {
		cargs = append(cargs, "--card-manifest", filepath.Join(manDir, "card__"+c+".json"))
	}
	if out, code := runCLI(t, cargs...); code != 0 {
		t.Fatalf("copy 失败: %s", out)
	}
	fmanDir := filepath.Join(root, "fresh-manifests")
	fargs := []string{"manifest", "--out", fmanDir}
	for _, d := range []string{"disk-1", "disk-2"} {
		fargs = append(fargs, "--disk", d+"="+filepath.Join(fresh, d))
	}
	if out, code := runCLI(t, fargs...); code != 0 {
		t.Fatalf("fresh manifest 失败: %s", out)
	}
	cleanReport := filepath.Join(root, "clean-report.json")
	cleanArgs := []string{"reconcile", "--out", cleanReport}
	for _, c := range cardIDs {
		cleanArgs = append(cleanArgs, "--card", filepath.Join(manDir, "card__"+c+".json"))
	}
	cleanMans, _ := filepath.Glob(filepath.Join(fmanDir, "*.json"))
	for _, cm := range cleanMans {
		cleanArgs = append(cleanArgs, "--disk", cm)
	}
	if out, code := runCLI(t, cleanArgs...); code != 0 {
		t.Fatalf("干净拷贝对账应返回 0: %s", out)
	}
	cleanRaw, _ := os.ReadFile(cleanReport)
	var clean ReconcileReport
	json.Unmarshal(cleanRaw, &clean)
	if clean.Summary[StatusTruncated]+clean.Summary[StatusCorrupt]+clean.Summary[StatusMissing] != 0 {
		t.Fatalf("干净拷贝仍存在坏裁决: %s", cleanRaw)
	}
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}
