package mhl

// Snapshot is a manifest or copied-tree view of one file.
type Snapshot struct {
	Size    *int64   `json:"size,omitempty"`
	SHA256  string   `json:"sha256,omitempty"`
	Hashes  []Hash   `json:"hashes,omitempty"`
	Sources []string `json:"sources,omitempty"`
	Error   string   `json:"error,omitempty"`
}

// Finding describes a missing, extra, changed, or unverified path.
type Finding struct {
	RelativePath string     `json:"relativePath"`
	Expected     []Snapshot `json:"expected,omitempty"`
	Actual       *Snapshot  `json:"actual,omitempty"`
	Reasons      []string   `json:"reasons,omitempty"`
	CaseAliases  []string   `json:"caseAliases,omitempty"`
}

// CaseCollision groups exact paths that differ only by letter case. Paths are
// never folded for matching; this is diagnostic only.
type CaseCollision struct {
	FoldedPath    string   `json:"foldedPath"`
	Paths         []string `json:"paths"`
	ManifestPaths []string `json:"manifestPaths,omitempty"`
	CopyPaths     []string `json:"copyPaths,omitempty"`
}

// ManifestSummary reports raw and de-duplicated manifest counts.
type ManifestSummary struct {
	Files          []string `json:"files"`
	RawEntries     int      `json:"rawEntries"`
	UniquePaths    int      `json:"uniquePaths"`
	RawLinks       int      `json:"rawLinks"`
	UniqueLinks    int      `json:"uniqueLinks"`
	DuplicateLinks int      `json:"duplicateLinks"`
}

// CopySummary reports the scanned copied tree.
type CopySummary struct {
	Root      string `json:"root"`
	FileCount int    `json:"fileCount"`
}

// Summary contains the reconciliation counters.
type Summary struct {
	Verified       int `json:"verified"`
	Missing        int `json:"missing"`
	Extra          int `json:"extra"`
	Changed        int `json:"changed"`
	Unverified     int `json:"unverified"`
	Unreadable     int `json:"unreadable"`
	ScanIssues     int `json:"scanIssues"`
	CaseCollisions int `json:"caseCollisions"`
	Warnings       int `json:"warnings"`
}

// Report is deterministic for identical manifest and copied-tree content.
type Report struct {
	OK             bool             `json:"ok"`
	Status         string           `json:"status"`
	Manifest       ManifestSummary  `json:"manifest"`
	Copy           CopySummary      `json:"copy"`
	Summary        Summary          `json:"summary"`
	Missing        []Finding        `json:"missing"`
	Extra          []Finding        `json:"extra"`
	Changed        []Finding        `json:"changed"`
	Unverified     []Finding        `json:"unverified"`
	Unreadable     []Finding        `json:"unreadable"`
	CaseCollisions []CaseCollision  `json:"caseCollisions"`
	Chain          []TransferRecord `json:"chain"`
	Warnings       []string         `json:"warnings,omitempty"`
	ScanIssues     []ScanIssue      `json:"scanIssues,omitempty"`
}
