// demo-gen materializes an offline-volume fixture that reproduces a camera
// restarting its clip counter at C0001 after a battery swap.
package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
)

func box(typ string, payload []byte) []byte {
	out := make([]byte, 8+len(payload))
	binary.BigEndian.PutUint32(out[0:4], uint32(8+len(payload)))
	copy(out[4:8], typ)
	copy(out[8:], payload)
	return out
}

func mvhd(created uint32) []byte {
	p := make([]byte, 100)
	binary.BigEndian.PutUint32(p[4:8], created)
	binary.BigEndian.PutUint32(p[8:12], created+60)
	binary.BigEndian.PutUint32(p[12:16], 48000)
	binary.BigEndian.PutUint32(p[16:20], 48000)
	return p
}

func writeMP4(path, udta string, created uint32) {
	var data []byte
	data = append(data, box("ftyp", []byte("mp42\x00\x00\x00\x00mp42isom"))...)
	data = append(data, box("mvhd", mvhd(created))...)
	data = append(data, box("udta", []byte(udta))...)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		panic(err)
	}
}

func writeXML(path, body string) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		panic(err)
	}
}

func main() {
	root := "demo-offline"
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	clipDir := func(day, name string) string {
		return filepath.Join(root, "A7S3-12AB3456", day, "PRIVATE", "M4ROOT", "CLIP", name)
	}
	// mvhd creation times in the 1904 Mac epoch.
	writeMP4(clipDir("2026-11-28", "C0001.MP4"),
		"SerialNumber A7S3-12AB3456 StartTimecode 09:00:00:00", 3878701200)
	writeMP4(clipDir("2026-11-29", "C0001.MP4"),
		"SerialNumber A7S3-12AB3456 StartTimecode 08:30:00:00", 3878785800)
	writeMP4(clipDir("2026-11-29", "C0002.MP4"),
		"SerialNumber A7S3-12AB3456 StartTimecode 08:31:10:00", 3878785870)
	writeXML(clipDir("2026-11-28", "C0001.XML"),
		"<clip><CameraId>A7S3-12AB3456</CameraId><Date>2026-11-28</Date><StartTimecode>09:00:00:00</StartTimecode></clip>")
	writeXML(clipDir("2026-11-29", "C0001.XML"),
		"<clip><CameraId>A7S3-12AB3456</CameraId><Date>2026-11-29</Date><StartTimecode>08:30:00:00</StartTimecode></clip>")
	fmt.Println("fixture written under", root)
}
