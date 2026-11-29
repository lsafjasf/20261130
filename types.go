package main

// RefKind 表示引用类型：音轨或字幕。
type RefKind string

const (
	RefAudio    RefKind = "audio"
	RefSubtitle RefKind = "subtitle"
)

// Take 是某镜头（ShotID）的一个版本。
// VideoHash 为画面哈希，AudioFingerprint 为声音指纹，
// SupersededBy 指明显式替换它的新 take（可为空）。
type Take struct {
	ID               string `json:"id"`
	ShotID           string `json:"shot_id"`
	Version          int    `json:"version"`
	VideoHash        string `json:"video_hash"`
	AudioFingerprint string `json:"audio_fingerprint"`
	SupersededBy     string `json:"superseded_by,omitempty"`
}

// Reference 是音轨/字幕对某个 take 的引用。
type Reference struct {
	ID     string  `json:"id"`
	Kind   RefKind `json:"kind"`
	TakeID string  `json:"take_id"`
}

// Status 是一条引用的解析结果。
type Status string

const (
	StatusKept      Status = "kept"      // 引用已是最新 take，无需变更
	StatusReplaced  Status = "replaced"  // 找到唯一明确对应的新 take，已替换
	StatusBroken    Status = "broken"    // 旧 take 缺失或无对应后继，保留断链记录
	StatusAmbiguous Status = "ambiguous" // 多个候选，无法明确对应，保留原引用
)

// Resolution 记录一条引用的解析过程与结果。
type Resolution struct {
	ReferenceID string   `json:"reference_id"`
	Kind        RefKind  `json:"kind"`
	OldTakeID   string   `json:"old_take_id"`
	NewTakeID   string   `json:"new_take_id,omitempty"`
	Status      Status   `json:"status"`
	Reason      string   `json:"reason"`
	Candidates  []string `json:"candidates,omitempty"`
}

// Report 是整批解析的输出。
type Report struct {
	Resolutions []Resolution `json:"resolutions"`
	BrokenLinks []Resolution `json:"broken_links"`
	References  []Reference  `json:"references"` // 解析后的引用列表
}
