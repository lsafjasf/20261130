package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func makeJPEG(body []byte) []byte {
	var b bytes.Buffer
	b.Write([]byte{0xff, 0xd8}) // SOI
	b.Write([]byte{0xff, 0xe0, 0x00, 0x10})
	b.Write([]byte("JFIF\x00"))
	b.Write(make([]byte, 9))
	b.Write([]byte{0xff, 0xda, 0x00, 0x02}) // SOS 头
	b.Write(body)
	b.Write([]byte{0xff, 0xd9}) // EOI
	return b.Bytes()
}

func makePNG() []byte {
	var b bytes.Buffer
	b.Write(pngSig)
	// 一个最小 IHDR 与 IEND。
	writeChunk := func(typ string, payload []byte) {
		var l [4]byte
		binary.BigEndian.PutUint32(l[:], uint32(len(payload)))
		b.Write(l[:])
		b.WriteString(typ)
		b.Write(payload)
		b.Write([]byte{0, 0, 0, 0}) // 测试夹具中 CRC 置零
	}
	writeChunk("IHDR", make([]byte, 13))
	writeChunk("IEND", nil)
	return b.Bytes()
}

func makeMP4() []byte {
	box := func(typ string, payload []byte) []byte {
		var b bytes.Buffer
		var l [4]byte
		binary.BigEndian.PutUint32(l[:], uint32(8+len(payload)))
		b.Write(l[:])
		b.WriteString(typ)
		b.Write(payload)
		return b.Bytes()
	}
	var out bytes.Buffer
	out.Write(box("ftyp", []byte("isom")))
	out.Write(box("mdat", []byte("payload-bytes")))
	out.Write(box("moov", []byte("movie-header")))
	return out.Bytes()
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// buildFixture 构造三张卡与两个目标盘，并在磁盘副本上注入各类故障。
func buildFixture(t *testing.T) (cards []*Manifest, disks []*Manifest, cleanup func()) {
	t.Helper()
	root := t.TempDir()
	cardData := map[string]map[string][]byte{}
	for ci, card := range []string{"card-1", "card-2", "card-3"} {
		cardData[card] = map[string][]byte{
			"DCIM/photo.jpg": makeJPEG([]byte("photo-body-" + card)),
			"DCIM/shot.png":  makePNG(),
			"video/clip.mp4": makeMP4(),
			"notes.txt":      []byte("plain text " + string(rune('A'+ci))),
		}
	}

	cardRoots := map[string]string{}
	for _, card := range []string{"card-1", "card-2", "card-3"} {
		cr := filepath.Join(root, "cards", card)
		cardRoots[card] = cr
		for rel, data := range cardData[card] {
			writeFile(t, filepath.Join(cr, filepath.FromSlash(rel)), data)
		}
	}

	// disk-1：完整拷贝后，card-1 的 JPEG 被边界截断。
	d1 := filepath.Join(root, "disk-1")
	for card, files := range cardData {
		for rel, data := range files {
			writeFile(t, filepath.Join(d1, card, filepath.FromSlash(rel)), data)
		}
	}
	jpegPath := filepath.Join(d1, "card-1", "DCIM", "photo.jpg")
	full, err := os.ReadFile(jpegPath)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, jpegPath, full[:len(full)-6]) // 丢掉 EOI 尾部

	// disk-2：同长度字节篡改 + 缺失文件 + 多余文件。
	d2 := filepath.Join(root, "disk-2")
	for card, files := range cardData {
		for rel, data := range files {
			writeFile(t, filepath.Join(d2, card, filepath.FromSlash(rel)), data)
		}
	}
	tampered := make([]byte, len(full))
	copy(tampered, full)
	tampered[10] ^= 0xff // 同长度改字节，目录大小不受影响
	writeFile(t, filepath.Join(d2, "card-1", "DCIM", "photo.jpg"), tampered)
	if err := os.Remove(filepath.Join(d2, "card-2", "notes.txt")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(d2, "card-3", "DCIM", "rogue.jpg"),
		makeJPEG([]byte("not-on-any-card")))

	for _, card := range []string{"card-1", "card-2", "card-3"} {
		m, err := BuildManifest(ScanOptions{
			Volume: "card", Root: cardRoots[card], CardID: card,
			SectorSize: 512, Workers: 2,
		})
		if err != nil {
			t.Fatal(err)
		}
		cards = append(cards, m)
	}
	for _, spec := range []struct{ role, path string }{
		{"disk-1", d1}, {"disk-2", d2},
	} {
		cardDirs, err := os.ReadDir(spec.path)
		if err != nil {
			t.Fatal(err)
		}
		for _, cd := range cardDirs {
			m, err := BuildManifest(ScanOptions{
				Volume:     spec.role,
				Root:       filepath.Join(spec.path, cd.Name()),
				CardID:     cd.Name(),
				SectorSize: 512,
				Workers:    2,
			})
			if err != nil {
				t.Fatal(err)
			}
			disks = append(disks, m)
		}
	}
	return cards, disks, func() {}
}

func TestReconcileDetectsFaultsAndQuarantines(t *testing.T) {
	cards, disks, _ := buildFixture(t)
	q := filepath.Join(t.TempDir(), "quarantine")
	report, err := Reconcile(cards, disks, ReconcileOptions{QuarantineDir: q})
	if err != nil {
		t.Fatal(err)
	}

	counts := map[string]int{}
	for _, v := range report.Verdicts {
		counts[v.Status]++
	}
	if counts[StatusTruncated] != 1 {
		t.Fatalf("truncated 计数=%d，期望 1", counts[StatusTruncated])
	}
	if counts[StatusCorrupt] != 1 {
		t.Fatalf("corrupt 计数=%d，期望 1", counts[StatusCorrupt])
	}
	if counts[StatusMissing] != 1 {
		t.Fatalf("missing 计数=%d，期望 1", counts[StatusMissing])
	}
	if counts[StatusExtra] != 1 {
		t.Fatalf("extra 计数=%d，期望 1", counts[StatusExtra])
	}

	// 截断与损坏副本必须被隔离，且原位置消失。
	var quarantined int
	for _, v := range report.Verdicts {
		if v.Quarantined {
			quarantined++
			if _, err := os.Stat(v.QuarantinePath); err != nil {
				t.Fatalf("隔离文件不存在: %v", err)
			}
		}
	}
	if quarantined != 2 {
		t.Fatalf("隔离文件数=%d，期望 2", quarantined)
	}
	if _, err := os.Stat(filepath.Join(disks[0].Root, "card-1", "DCIM", "photo.jpg")); !os.IsNotExist(err) {
		t.Fatal("截断副本未从原位移除")
	}
}

func TestDryRunKeepsFiles(t *testing.T) {
	cards, disks, _ := buildFixture(t)
	report, err := Reconcile(cards, disks, ReconcileOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range report.Verdicts {
		if v.Quarantined {
			t.Fatal("dry-run 不应移动文件")
		}
	}
}

func TestMediaValidators(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		data []byte
		kind MediaKind
		good bool
	}{
		{"jpeg-ok", makeJPEG([]byte("x")), MediaJPEG, true},
		{"jpeg-cut", makeJPEG([]byte("x"))[:4], MediaJPEG, false},
		{"png-ok", makePNG(), MediaPNG, true},
		{"png-cut", makePNG()[:16], MediaPNG, false},
		{"mp4-ok", makeMP4(), MediaBMFF, true},
		{"mp4-no-moov", makeMP4()[:22], MediaBMFF, false},
	}
	for _, tc := range cases {
		p := filepath.Join(dir, tc.name)
		writeFile(t, p, tc.data)
		if got := SniffMedia(tc.data); got != tc.kind {
			t.Fatalf("%s 识别=%q 期望 %q", tc.name, got, tc.kind)
		}
		err := ValidateMedia(p, tc.kind)
		if tc.good && err != nil {
			t.Fatalf("%s 期望通过，得到 %v", tc.name, err)
		}
		if !tc.good && err == nil {
			t.Fatalf("%s 期望校验失败", tc.name)
		}
	}
}

func TestSectorAccounting(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f.bin")
	writeFile(t, p, make([]byte, 1300)) // 512*2 + 276
	sum, sec, err := HashFile(p, 512)
	if err != nil {
		t.Fatal(err)
	}
	if sec.ReadCount != 3 || sec.SectorReadLen != 1536 || sec.ContentLength != 1300 {
		t.Fatalf("扇区计量异常: %+v", sec)
	}
	if len(sum) != 64 {
		t.Fatal("SHA-256 十六进制长度应为 64")
	}
}
