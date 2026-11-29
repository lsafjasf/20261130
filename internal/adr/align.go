package adr

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

type Status string

const (
	StatusDub     Status = "dub"
	StatusRewrite Status = "rewrite"
	StatusDelete  Status = "delete"
)

func (s Status) Label() string {
	switch s {
	case StatusDub:
		return "仍可配音"
	case StatusRewrite:
		return "需要改写"
	case StatusDelete:
		return "必须删掉"
	default:
		return string(s)
	}
}

type Report struct {
	Title           string      `json:"title,omitempty"`
	FPS             string      `json:"fps"`
	Timecode        string      `json:"timecode"`
	OldRevision     string      `json:"old_revision,omitempty"`
	CurrentRevision string      `json:"current_revision,omitempty"`
	Options         Options     `json:"options"`
	Summary         Summary     `json:"summary"`
	Cues            []CueResult `json:"cues"`
	Warnings        []string    `json:"warnings,omitempty"`
}

type Summary struct {
	Total   int `json:"total"`
	Dub     int `json:"dub"`
	Rewrite int `json:"rewrite"`
	Delete  int `json:"delete"`
}

type CueResult struct {
	CueID          string            `json:"cue_id"`
	Character      string            `json:"character"`
	Status         Status            `json:"status"`
	StatusLabel    string            `json:"status_label"`
	OldLine        string            `json:"old_line"`
	CurrentLine    string            `json:"current_line,omitempty"`
	Match          *MatchEvidence    `json:"shot,omitempty"`
	Source         *SourceEvidence   `json:"source,omitempty"`
	Dialogue       *DialogueEvidence `json:"dialogue,omitempty"`
	Lip            *LipEvidence      `json:"lip,omitempty"`
	Findings       []Finding         `json:"findings"`
	SuggestedRange *RangeView        `json:"suggested_source_range,omitempty"`
	SuggestedText  string            `json:"suggested_text,omitempty"`
	Action         string            `json:"action"`
}

type Finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // ok, info, warn, fail
	Message  string `json:"message"`
}

type MatchEvidence struct {
	ShotID    string `json:"shot_id,omitempty"`
	Scene     string `json:"scene,omitempty"`
	Shot      string `json:"shot,omitempty"`
	SourceID  string `json:"source_id,omitempty"`
	Method    string `json:"method"`
	Ambiguous bool   `json:"ambiguous,omitempty"`
	OldShotID string `json:"old_shot_id,omitempty"`
}

type SourceEvidence struct {
	OldRange       RangeView  `json:"old_range"`
	OldShotRange   *RangeView `json:"old_shot_range,omitempty"`
	NewShotRange   RangeView  `json:"new_shot_range"`
	AlignedRange   RangeView  `json:"aligned_range"`
	RetainedFrames int64      `json:"retained_frames"`
	HeadTrim       int64      `json:"head_trim_frames"`
	TailTrim       int64      `json:"tail_trim_frames"`
	RetainedRatio  float64    `json:"retained_ratio"`
	Mapping        string     `json:"mapping"`
	OldSourceID    string     `json:"old_source_id,omitempty"`
	NewSourceID    string     `json:"new_source_id,omitempty"`
	Scale          float64    `json:"scale"`
	ScaleDelta     float64    `json:"scale_delta"`
	SourceChanged  bool       `json:"source_changed"`
}

type DialogueEvidence struct {
	Known      bool         `json:"known"`
	Found      bool         `json:"found"`
	Similarity float64      `json:"similarity"`
	Same       bool         `json:"same"`
	Related    bool         `json:"related"`
	Critical   []TextChange `json:"critical_changes,omitempty"`
	Diff       []DiffOp     `json:"diff,omitempty"`
}

type LipEvidence struct {
	Old          []RangeView `json:"old,omitempty"`
	Mapped       []RangeView `json:"mapped,omitempty"`
	Current      []RangeView `json:"current,omitempty"`
	Coverage     *float64    `json:"coverage,omitempty"`
	UsableFrames int64       `json:"usable_frames,omitempty"`
	MatchedLine  string      `json:"matched_line,omitempty"`
}

type RangeView struct {
	StartFrame int64   `json:"start_frame"`
	EndFrame   int64   `json:"end_frame"`
	StartTC    string  `json:"start_tc"`
	EndTC      string  `json:"end_tc"`
	Frames     int64   `json:"frames"`
	Seconds    float64 `json:"seconds"`
}

type preparedShot struct {
	shot    *Shot
	span    Span
	hasSpan bool
	lines   []preparedLine
}

type preparedLine struct {
	line *Line
	lips []Span
}

type analysis struct {
	project   *Project
	report    *Report
	rate      Rate
	drop      bool
	formatter formatter
	oldByID   map[string]*preparedShot
	oldByKey  map[string][]*preparedShot
	oldAll    []*preparedShot
	current   []*preparedShot
	curByID   map[string]*preparedShot
	curByKey  map[string][]*preparedShot
}

type formatter struct {
	rate Rate
	drop bool
}

func (f formatter) view(s Span) RangeView {
	return RangeView{
		StartFrame: s.Start,
		EndFrame:   s.End,
		StartTC:    FormatFrame(s.Start, f.rate, f.drop),
		EndTC:      FormatFrame(s.End, f.rate, f.drop),
		Frames:     s.Len(),
		Seconds:    math.Round(framesToSeconds(s.Len(), f.rate)*1000) / 1000,
	}
}

func Analyze(p *Project) (*Report, error) {
	if p == nil {
		return nil, fmt.Errorf("nil project")
	}
	p.Options.applyDefaults()
	if err := p.validate(); err != nil {
		return nil, err
	}
	rate, err := ParseRate(string(p.FPS))
	if err != nil {
		return nil, err
	}
	drop, mode, err := chooseDrop(p, rate)
	if err != nil {
		return nil, err
	}
	a := &analysis{
		project:   p,
		rate:      rate,
		drop:      drop,
		formatter: formatter{rate: rate, drop: drop},
		oldByID:   make(map[string]*preparedShot),
		oldByKey:  make(map[string][]*preparedShot),
		curByID:   make(map[string]*preparedShot),
		curByKey:  make(map[string][]*preparedShot),
	}
	a.report = &Report{
		Title:           p.Title,
		FPS:             rate.String(),
		Timecode:        mode,
		OldRevision:     p.Old.Revision,
		CurrentRevision: p.Current.Revision,
		Options:         p.Options,
	}
	if err := a.prepare(); err != nil {
		return nil, err
	}
	a.collectWarnings()
	for i := range p.Old.Cues {
		result, err := a.analyzeCue(&p.Old.Cues[i])
		if err != nil {
			return nil, fmt.Errorf("cue %q: %w", p.Old.Cues[i].ID, err)
		}
		a.report.Cues = append(a.report.Cues, result)
		switch result.Status {
		case StatusDub:
			a.report.Summary.Dub++
		case StatusRewrite:
			a.report.Summary.Rewrite++
		case StatusDelete:
			a.report.Summary.Delete++
		}
	}
	a.report.Summary.Total = len(a.report.Cues)
	return a.report, nil
}

func (a *analysis) collectWarnings() {
	hasCurrentLines := false
	missingCurrentSource := 0
	for _, ps := range a.current {
		if len(ps.lines) > 0 {
			hasCurrentLines = true
		}
		if strings.TrimSpace(ps.shot.SourceID) == "" {
			missingCurrentSource++
		}
	}
	if !hasCurrentLines {
		a.report.Warnings = append(a.report.Warnings,
			"current.shots 全部没有 lines，台词与口型只能按 source 区间判断")
	}
	if missingCurrentSource > 0 {
		a.report.Warnings = append(a.report.Warnings,
			fmt.Sprintf("%d 个当前镜头缺少 source_id，重定时只能按镜头相对位置估算", missingCurrentSource))
	}
	if len(a.project.Old.Shots) == 0 {
		a.report.Warnings = append(a.report.Warnings,
			"old.shots 为空，旧镜头范围按 cue 自身 source_range 估算")
	}
}

func chooseDrop(p *Project, rate Rate) (bool, string, error) {
	mode := strings.ToLower(strings.TrimSpace(p.Timecode))
	switch mode {
	case "df":
		if !rate.SupportsDrop() {
			return false, "", fmt.Errorf("timecode=df requires 29.97 or 59.94 fps")
		}
		return true, "df", nil
	case "ndf":
		return false, "ndf", nil
	case "", "auto":
		if detectDrop(p) {
			if !rate.SupportsDrop() {
				return false, "", fmt.Errorf("drop-frame marks found, but fps %.3f does not support drop frame", rate.Float())
			}
			return true, "df", nil
		}
		return false, "ndf", nil
	}
	return false, "", fmt.Errorf("unknown timecode mode %q", mode)
}

func detectDrop(p *Project) bool {
	check := func(r Range) bool {
		return strings.Contains(string(r.Start), ";") || strings.Contains(string(r.End), ";")
	}
	for _, s := range p.Old.Shots {
		if check(s.SourceRange) {
			return true
		}
		for _, l := range s.Lines {
			if marksUseDrop(l) {
				return true
			}
		}
	}
	for _, c := range p.Old.Cues {
		if check(c.SourceRange) || marksUseDropCue(c) {
			return true
		}
	}
	for _, s := range p.Current.Shots {
		if check(s.SourceRange) {
			return true
		}
		for _, l := range s.Lines {
			if marksUseDrop(l) {
				return true
			}
		}
	}
	return false
}

func marksUseDrop(l Line) bool {
	if l.LipRange != nil && (strings.Contains(string(l.LipRange.Start), ";") || strings.Contains(string(l.LipRange.End), ";")) {
		return true
	}
	for _, r := range l.LipRanges {
		if strings.Contains(string(r.Start), ";") || strings.Contains(string(r.End), ";") {
			return true
		}
	}
	return false
}

func marksUseDropCue(c Cue) bool {
	if c.LipRange != nil && (strings.Contains(string(c.LipRange.Start), ";") || strings.Contains(string(c.LipRange.End), ";")) {
		return true
	}
	for _, r := range c.LipRanges {
		if strings.Contains(string(r.Start), ";") || strings.Contains(string(r.End), ";") {
			return true
		}
	}
	return false
}

func (a *analysis) prepare() error {
	for i := range a.project.Old.Shots {
		ps, err := a.prepareShot(&a.project.Old.Shots[i], false)
		if err != nil {
			return fmt.Errorf("old.shots[%d]: %w", i, err)
		}
		if ps.shot.ID != "" {
			if _, exists := a.oldByID[ps.shot.ID]; exists {
				return fmt.Errorf("duplicate old shot id %q", ps.shot.ID)
			}
			a.oldByID[ps.shot.ID] = ps
		}
		if key := shotKey(ps.shot.Scene, ps.shot.Shot); key != "" {
			a.oldByKey[key] = append(a.oldByKey[key], ps)
		}
		a.oldAll = append(a.oldAll, ps)
	}
	for i := range a.project.Current.Shots {
		ps, err := a.prepareShot(&a.project.Current.Shots[i], true)
		if err != nil {
			return fmt.Errorf("current.shots[%d]: %w", i, err)
		}
		if ps.shot.ID != "" {
			if _, exists := a.curByID[ps.shot.ID]; exists {
				return fmt.Errorf("duplicate current shot id %q", ps.shot.ID)
			}
			a.curByID[ps.shot.ID] = ps
		}
		if key := shotKey(ps.shot.Scene, ps.shot.Shot); key != "" {
			a.curByKey[key] = append(a.curByKey[key], ps)
		}
		a.current = append(a.current, ps)
	}
	return nil
}

func (a *analysis) prepareShot(s *Shot, requireSpan bool) (*preparedShot, error) {
	ps := &preparedShot{shot: s}
	startEmpty := strings.TrimSpace(string(s.SourceRange.Start)) == ""
	endEmpty := strings.TrimSpace(string(s.SourceRange.End)) == ""
	switch {
	case startEmpty && endEmpty && !requireSpan:
	case startEmpty || endEmpty:
		return nil, fmt.Errorf("source_range need both start and end")
	default:
		span, err := a.parseRange(s.SourceRange)
		if err != nil {
			return nil, err
		}
		ps.span = span
		ps.hasSpan = true
	}
	for i := range s.Lines {
		l := &s.Lines[i]
		lips, err := a.lipSpans(l.LipRange, l.LipRanges)
		if err != nil {
			return nil, fmt.Errorf("line %q: %w", l.ID, err)
		}
		ps.lines = append(ps.lines, preparedLine{line: l, lips: lips})
	}
	return ps, nil
}

func (a *analysis) parseRange(r Range) (Span, error) {
	start, err := ParseMark(r.Start, a.rate)
	if err != nil {
		return Span{}, fmt.Errorf("start: %w", err)
	}
	end, err := ParseMark(r.End, a.rate)
	if err != nil {
		return Span{}, fmt.Errorf("end: %w", err)
	}
	if end <= start {
		return Span{}, fmt.Errorf("source range must be non-empty, got %d..%d", start, end)
	}
	return Span{Start: start, End: end}, nil
}

func (a *analysis) lipSpans(one *Range, many []Range) ([]Span, error) {
	var out []Span
	if one != nil {
		s, err := a.parseRange(*one)
		if err != nil {
			return nil, fmt.Errorf("lip_range: %w", err)
		}
		out = append(out, s)
	}
	for i := range many {
		s, err := a.parseRange(many[i])
		if err != nil {
			return nil, fmt.Errorf("lip_ranges[%d]: %w", i, err)
		}
		out = append(out, s)
	}
	return out, nil
}

func shotKey(scene, shot string) string {
	scene = strings.ToLower(strings.TrimSpace(scene))
	shot = strings.ToLower(strings.TrimSpace(shot))
	if scene == "" && shot == "" {
		return ""
	}
	return scene + "/" + shot
}

func sameCharacter(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

type resolvedOld struct {
	prepared *preparedShot
	method   string
}

func (a *analysis) resolveOld(c *Cue, cueSpan Span) resolvedOld {
	if c.ShotID != "" {
		if ps := a.oldByID[c.ShotID]; ps != nil {
			return resolvedOld{prepared: ps, method: "cue_shot_id"}
		}
	}
	if key := shotKey(c.Scene, c.Shot); key != "" {
		if list := a.oldByKey[key]; len(list) > 0 {
			return resolvedOld{prepared: bestOldBySource(list, c.SourceID, cueSpan), method: "cue_scene_shot"}
		}
	}
	if c.SourceID != "" {
		var best *preparedShot
		var bestOverlap int64
		for _, ps := range a.oldAll {
			if ps.shot.SourceID != c.SourceID {
				continue
			}
			n := Intersect(ps.span, cueSpan).Len()
			if n > bestOverlap {
				best, bestOverlap = ps, n
			}
		}
		if best != nil {
			return resolvedOld{prepared: best, method: "old_source_overlap"}
		}
	}
	s := &Shot{
		ID:          c.ShotID,
		Scene:       c.Scene,
		Shot:        c.Shot,
		SourceID:    c.SourceID,
		SourceRange: c.SourceRange,
	}
	return resolvedOld{
		prepared: &preparedShot{shot: s, span: cueSpan, hasSpan: false},
		method:   "cue_fallback",
	}
}

func bestOldBySource(list []*preparedShot, sourceID string, cueSpan Span) *preparedShot {
	if len(list) == 0 {
		return nil
	}
	best := list[0]
	bestOverlap := int64(-1)
	for _, ps := range list {
		overlap := int64(-1)
		if sourceID == "" || ps.shot.SourceID == sourceID {
			overlap = Intersect(ps.span, cueSpan).Len()
		}
		if overlap > bestOverlap {
			best, bestOverlap = ps, overlap
		}
	}
	return best
}

func (a *analysis) findCurrent(c *Cue, old *resolvedOld, cueSpan Span) (*preparedShot, string, bool) {
	oldShot := old.prepared
	if oldShot.shot.ID != "" {
		if ps := a.curByID[oldShot.shot.ID]; ps != nil {
			return ps, "shot_id", false
		}
	}
	key := shotKey(oldShot.shot.Scene, oldShot.shot.Shot)
	if key == "" {
		key = shotKey(c.Scene, c.Shot)
	}
	if key != "" {
		if list := a.curByKey[key]; len(list) > 0 {
			if len(list) == 1 {
				return list[0], "scene_shot", false
			}
			best, _, ambiguous := bestCurrentBySource(list, oldShot, cueSpan)
			return best, "scene_shot", ambiguous
		}
	}
	sourceID := oldShot.shot.SourceID
	if sourceID == "" {
		sourceID = c.SourceID
	}
	oldSpan := cueSpan
	if oldShot.hasSpan {
		oldSpan = oldShot.span
	}
	if sourceID != "" {
		var candidates []*preparedShot
		for _, ps := range a.current {
			if ps.shot.SourceID == sourceID && Intersect(ps.span, oldSpan).Len() > 0 {
				candidates = append(candidates, ps)
			}
		}
		if len(candidates) > 0 {
			best, _, ambiguous := bestCurrentBySource(candidates, oldShot, cueSpan)
			return best, "source_overlap", ambiguous
		}
		var sameSource []*preparedShot
		for _, ps := range a.current {
			if ps.shot.SourceID == sourceID {
				sameSource = append(sameSource, ps)
			}
		}
		if len(sameSource) == 1 {
			return sameSource[0], "source_unique", false
		}
	}
	scene := strings.ToLower(strings.TrimSpace(oldShot.shot.Scene))
	if scene == "" {
		scene = strings.ToLower(strings.TrimSpace(c.Scene))
	}
	if scene != "" {
		var sameScene []*preparedShot
		for _, ps := range a.current {
			if strings.ToLower(strings.TrimSpace(ps.shot.Scene)) == scene {
				sameScene = append(sameScene, ps)
			}
		}
		if len(sameScene) == 1 {
			return sameScene[0], "scene_unique", false
		}
	}
	return nil, "none", false
}

func bestCurrentBySource(list []*preparedShot, old *preparedShot, cueSpan Span) (*preparedShot, int64, bool) {
	if len(list) == 0 {
		return nil, 0, false
	}
	oldSpan := cueSpan
	if old.hasSpan {
		oldSpan = old.span
	}
	best := list[0]
	bestOverlap := int64(-1)
	ambiguous := false
	for _, ps := range list {
		n := Intersect(ps.span, oldSpan).Len()
		if n > bestOverlap {
			best, bestOverlap = ps, n
			ambiguous = false
		} else if n == bestOverlap && ps != best {
			ambiguous = true
		}
	}
	return best, bestOverlap, ambiguous
}

func mergeSpans(spans []Span) []Span {
	if len(spans) == 0 {
		return nil
	}
	sorted := append([]Span(nil), spans...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Start == sorted[j].Start {
			return sorted[i].End < sorted[j].End
		}
		return sorted[i].Start < sorted[j].Start
	})
	out := []Span{sorted[0]}
	for _, s := range sorted[1:] {
		last := &out[len(out)-1]
		if s.Start > last.End {
			out = append(out, s)
			continue
		}
		if s.End > last.End {
			last.End = s.End
		}
	}
	return out
}

func overlapWithAny(s Span, list []Span) int64 {
	total := int64(0)
	for _, other := range mergeSpans(list) {
		total += Intersect(s, other).Len()
	}
	return total
}

type sourceMapping struct {
	identity      bool
	oldRef        Span
	newRef        Span
	scale         float64
	method        string
	sourceChanged bool
}

func newSourceMapping(oldShot *preparedShot, cueSpan Span, current *preparedShot, oldSource, newSource string) sourceMapping {
	oldRef := cueSpan
	if oldShot.hasSpan {
		oldRef = oldShot.span
	}
	newRef := current.span
	identity := oldSource != "" && newSource == oldSource
	m := sourceMapping{
		identity:      identity,
		oldRef:        oldRef,
		newRef:        newRef,
		method:        "shot_relative",
		sourceChanged: oldSource != newSource,
	}
	if identity {
		m.method = "identity_source"
		m.scale = 1
		return m
	}
	if oldRef.Len() <= 0 || newRef.Len() <= 0 {
		m.identity = true
		m.method = "identity_fallback"
		m.scale = 1
		return m
	}
	m.scale = float64(newRef.Len()) / float64(oldRef.Len())
	return m
}

func (m sourceMapping) mapFrame(frame int64) int64 {
	if m.identity || m.oldRef.Len() <= 0 {
		return frame
	}
	rel := frame - m.oldRef.Start
	num := rel * m.newRef.Len()
	den := m.oldRef.Len()
	if num >= 0 {
		return m.newRef.Start + (num+den/2)/den
	}
	return m.newRef.Start + (num-den/2)/den
}

func (m sourceMapping) mapSpan(s Span) Span {
	return Span{Start: m.mapFrame(s.Start), End: m.mapFrame(s.End)}
}

func (m sourceMapping) scaleDelta() float64 {
	return math.Abs(m.scale - 1)
}

func methodLabel(method string) string {
	switch method {
	case "shot_id":
		return "镜头 ID 相同"
	case "scene_shot":
		return "场次/镜号相同"
	case "source_overlap":
		return "source 区间重叠最大"
	case "source_unique":
		return "source 唯一命中"
	case "scene_unique":
		return "场次唯一命中"
	case "cue_shot_id":
		return "cue 引用旧镜头 ID"
	case "cue_scene_shot":
		return "cue 引用旧场次/镜号"
	case "old_source_overlap":
		return "旧镜头 source 区间重叠"
	case "cue_fallback":
		return "仅 cue 自带字段"
	default:
		return method
	}
}

func diffSummary(ops []DiffOp, limit int) string {
	var parts []string
	for _, op := range ops {
		if op.Op == "=" {
			continue
		}
		text := strings.TrimSpace(op.Text)
		if text == "" {
			continue
		}
		if limit > 0 && len([]rune(text)) > limit {
			text = string([]rune(text)[:limit]) + "…"
		}
		if op.Op == "-" {
			parts = append(parts, "旧「"+text+"」")
		} else {
			parts = append(parts, "新「"+text+"」")
		}
		if len(parts) >= 6 {
			break
		}
	}
	if len(parts) == 0 {
		return "无可见差异"
	}
	return strings.Join(parts, " / ")
}

func pct(v float64) string {
	return fmt.Sprintf("%.1f%%", v*100)
}

type linePick struct {
	line        *preparedLine
	similarity  float64
	coverage    *float64
	ambiguous   bool
	charMissing bool
	dataMissing bool
}

func (a *analysis) analyzeCue(c *Cue) (CueResult, error) {
	cueSpan, err := a.parseRange(c.SourceRange)
	if err != nil {
		return CueResult{}, fmt.Errorf("source_range: %w", err)
	}
	oldLips, err := a.lipSpans(c.LipRange, c.LipRanges)
	if err != nil {
		return CueResult{}, err
	}
	res := CueResult{
		CueID:       c.ID,
		Character:   c.Character,
		StatusLabel: StatusDub.Label(),
		OldLine:     c.Line,
	}
	old := a.resolveOld(c, cueSpan)
	current, matchMethod, ambiguous := a.findCurrent(c, &old, cueSpan)
	res.Match = &MatchEvidence{
		OldShotID: old.prepared.shot.ID,
		Method:    matchMethod,
		Ambiguous: ambiguous,
	}
	if current != nil {
		res.Match.ShotID = current.shot.ID
		res.Match.Scene = current.shot.Scene
		res.Match.Shot = current.shot.Shot
		res.Match.SourceID = current.shot.SourceID
	}
	var findings []Finding
	add := func(code, severity, message string) {
		findings = append(findings, Finding{Code: code, Severity: severity, Message: message})
	}
	if current == nil {
		add("shot_missing", "fail",
			fmt.Sprintf("当前剪辑中找不到旧镜头 %s，且 cue 的 source 区间不与任何当前镜头重叠",
				shotDisplay(old.prepared.shot, c)))
		res.Findings = findings
		res.Status = StatusDelete
		res.StatusLabel = res.Status.Label()
		res.Action = "从 ADR 清单删除：对应的当前画面镜头已不存在。"
		return res, nil
	}
	add("shot_matched", "ok",
		fmt.Sprintf("对齐到当前镜头 %s（%s）", shotDisplay(current.shot, c), methodLabel(matchMethod)))
	rewriteFlag := ambiguous
	deleteFlag := false
	if ambiguous {
		add("ambiguous_shot", "warn", "多个当前镜头同等匹配，需人工确认镜号")
	}
	if old.method == "cue_fallback" {
		add("old_shot_range_assumed", "info",
			"旧剧本未提供该镜头完整 source range，只能按 cue 自身区间做相对映射")
	}

	oldSource := old.prepared.shot.SourceID
	if oldSource == "" {
		oldSource = c.SourceID
	}
	newSource := current.shot.SourceID
	mapping := newSourceMapping(old.prepared, cueSpan, current, oldSource, newSource)
	mappedCue := mapping.mapSpan(cueSpan)
	aligned := Intersect(mappedCue, current.span)
	retainedRatio := 0.0
	if mappedCue.Len() > 0 {
		retainedRatio = float64(aligned.Len()) / float64(mappedCue.Len())
	}
	headTrim := aligned.Start - mappedCue.Start
	if headTrim < 0 {
		headTrim = 0
	}
	tailTrim := mappedCue.End - aligned.End
	if tailTrim < 0 {
		tailTrim = 0
	}
	res.Source = &SourceEvidence{
		OldRange:       a.formatter.view(cueSpan),
		NewShotRange:   a.formatter.view(current.span),
		AlignedRange:   a.formatter.view(aligned),
		RetainedFrames: aligned.Len(),
		HeadTrim:       headTrim,
		TailTrim:       tailTrim,
		RetainedRatio:  retainedRatio,
		Mapping:        mapping.method,
		OldSourceID:    oldSource,
		NewSourceID:    newSource,
		Scale:          mapping.scale,
		ScaleDelta:     mapping.scaleDelta(),
		SourceChanged:  mapping.sourceChanged,
	}
	if old.prepared.hasSpan {
		view := a.formatter.view(old.prepared.span)
		res.Source.OldShotRange = &view
	}
	if aligned.Len() > 0 {
		view := a.formatter.view(aligned)
		res.SuggestedRange = &view
	}

	switch {
	case aligned.Len() == 0:
		add("source_removed", "fail", "cue 区间与新的 source range 没有交集")
		deleteFlag = true
	case retainedRatio < a.project.Options.DeleteRetain:
		add("source_mostly_removed", "fail",
			fmt.Sprintf("仅保留 %s（低于删除阈值 %s），剩余画面不足以承载该 cue",
				pct(retainedRatio), pct(a.project.Options.DeleteRetain)))
		deleteFlag = true
	case retainedRatio < a.project.Options.KeepRetain:
		add("source_trimmed", "warn",
			fmt.Sprintf("新 source range 头部裁 %d 帧、尾部裁 %d 帧，仅保留 %s",
				headTrim, tailTrim, pct(retainedRatio)))
		rewriteFlag = true
	case headTrim > a.project.Options.EdgeTolerance || tailTrim > a.project.Options.EdgeTolerance:
		add("edge_trimmed", "warn",
			fmt.Sprintf("保留 %s，但头/尾裁切 %d/%d 帧，超过 %d 帧容差",
				pct(retainedRatio), headTrim, tailTrim, a.project.Options.EdgeTolerance))
		rewriteFlag = true
	default:
		add("source_intact", "ok",
			fmt.Sprintf("新 source range 完整覆盖 cue，保留 %s（头裁 %d / 尾裁 %d 帧）",
				pct(retainedRatio), headTrim, tailTrim))
	}
	if !mapping.identity {
		if mapping.scaleDelta() > a.project.Options.MaxScaleDelta {
			add("shot_retimed", "warn",
				fmt.Sprintf("镜头相对长度变化 %s（scale %.3f），台词与口型需按新时长重排",
					pct(mapping.scaleDelta()), mapping.scale))
			rewriteFlag = true
		} else {
			add("shot_retimed", "info",
				fmt.Sprintf("镜头按相对位置映射，时长变化 %s（scale %.3f）",
					pct(mapping.scaleDelta()), mapping.scale))
		}
	}
	if mapping.sourceChanged {
		if oldSource == "" || newSource == "" {
			add("source_id_missing", "info", "缺少 source_id，无法确认是否为同一 take，已按镜头相对位置映射")
		} else {
			add("source_changed", "info",
				fmt.Sprintf("source 从 %s 变为 %s，旧时码不能直接沿用，已按镜头相对位置映射；最终按当前台词与口型判断",
					oldSource, newSource))
		}
	}

	pick := a.pickLine(c, current, oldLips, mapping, aligned)
	var critical []TextChange
	if pick.line != nil {
		critical = criticalTextChanges(c.Line, pick.line.line.Text)
	}
	res.Dialogue = &DialogueEvidence{
		Known:      !pick.dataMissing,
		Found:      pick.line != nil,
		Similarity: pick.similarity,
		Same:       pick.line != nil && pick.similarity >= a.project.Options.KeepDialogue && len(critical) == 0,
		Related:    pick.line != nil && pick.similarity >= a.project.Options.RelatedDialogue,
		Critical:   critical,
	}
	if pick.line != nil {
		res.CurrentLine = pick.line.line.Text
		res.SuggestedText = pick.line.line.Text
		res.Dialogue.Diff = DiffText(c.Line, pick.line.line.Text)
		switch {
		case res.Dialogue.Same:
			add("dialogue_same", "ok",
				fmt.Sprintf("台词一致（相似度 %s）", pct(pick.similarity)))
		case pick.similarity >= a.project.Options.RelatedDialogue:
			add("dialogue_changed", "warn",
				fmt.Sprintf("台词已改写（相似度 %s）：%s",
					pct(pick.similarity), diffSummary(res.Dialogue.Diff, 60)))
			rewriteFlag = true
		default:
			add("dialogue_replaced", "fail",
				fmt.Sprintf("当前同角色台词与旧台词基本无关（相似度 %s，低于 %s）：%s",
					pct(pick.similarity), pct(a.project.Options.RelatedDialogue),
					diffSummary(res.Dialogue.Diff, 60)))
			deleteFlag = true
		}
		for _, change := range res.Dialogue.Critical {
			add(change.Code, "warn", change.Message)
			rewriteFlag = true
		}
		if pick.ambiguous {
			add("ambiguous_line", "warn", "同角色有多条同等匹配的台词，需人工确认 cue 对应行")
			rewriteFlag = true
		}
	} else if pick.charMissing {
		add("character_line_missing", "fail",
			fmt.Sprintf("当前镜头已有台词数据，但没有角色 %s 的台词，原 cue 已无对应台词", c.Character))
		deleteFlag = true
	} else {
		add("current_line_data_missing", "warn",
			"当前镜头未提供台词数据，无法确认该角色是否仍需配音")
		rewriteFlag = true
	}

	res.Lip = a.buildLip(oldLips, pick, mapping, aligned)
	if len(oldLips) == 0 {
		add("no_old_lip", "info", "旧 cue 未提供口型区间，按台词和 source range 判断")
	} else {
		inside := make([]Span, 0, len(oldLips))
		for _, lip := range oldLips {
			inside = append(inside, Intersect(lip, cueSpan))
		}
		outside := UnionLen(oldLips) - UnionLen(inside)
		if outside > a.project.Options.EdgeTolerance {
			add("old_lip_outside_cue", "warn",
				fmt.Sprintf("旧口型区间有 %d 帧落在 cue 区间之外，原 cue 本身不可直接沿用", outside))
			rewriteFlag = true
		}
		if pick.line != nil {
			switch {
			case len(pick.line.lips) == 0:
				add("lip_data_missing", "warn", "当前台词没有口型区间，无法验证口型同步")
				rewriteFlag = true
			case pick.coverage == nil:
				add("lip_data_missing", "warn", "旧口型映射后没有可用区间，无法验证口型同步")
				rewriteFlag = true
			case *pick.coverage >= a.project.Options.KeepLip:
				add("lip_covered", "ok",
					fmt.Sprintf("旧口型映射后 %s 被当前口型覆盖", pct(*pick.coverage)))
			default:
				add("lip_mismatch", "warn",
					fmt.Sprintf("旧口型映射后仅 %s 被当前口型覆盖（阈值 %s）",
						pct(*pick.coverage), pct(a.project.Options.KeepLip)))
				rewriteFlag = true
			}
		}
	}

	switch {
	case deleteFlag:
		res.Status = StatusDelete
		res.SuggestedRange = nil
		res.SuggestedText = ""
		res.Action = "从 ADR 清单删除：当前画面没有可对应的完整镜头、台词或 source 区间。"
	case rewriteFlag:
		res.Status = StatusRewrite
		res.Action = "改写后重录：按当前台词修正 cue，并使用建议 source range 与当前口型区间。"
	default:
		res.Status = StatusDub
		res.Action = "仍可配音：保留原台词，仅按建议 source range 更新清单后录制。"
	}
	res.StatusLabel = res.Status.Label()
	res.Findings = findings
	return res, nil
}

func (a *analysis) pickLine(c *Cue, current *preparedShot, oldLips []Span, mapping sourceMapping, aligned Span) linePick {
	if len(current.lines) == 0 {
		return linePick{dataMissing: true}
	}
	var candidates []*preparedLine
	for i := range current.lines {
		if sameCharacter(current.lines[i].line.Character, c.Character) {
			candidates = append(candidates, &current.lines[i])
		}
	}
	if len(candidates) == 0 {
		return linePick{charMissing: true}
	}
	best := candidates[0]
	bestScore := -1.0
	ambiguous := false
	for _, candidate := range candidates {
		sim := DialogueSimilarity(c.Line, candidate.line.Text)
		score := sim
		if coverage, ok := lipCoverage(oldLips, mapping, aligned, candidate.lips); ok {
			score = 0.75*sim + 0.25*coverage
		}
		if score > bestScore+1e-9 {
			best, bestScore = candidate, score
			ambiguous = false
		} else if math.Abs(score-bestScore) <= 1e-9 && candidate != best {
			ambiguous = true
		}
	}
	sim := DialogueSimilarity(c.Line, best.line.Text)
	coverage, hasCoverage := lipCoverage(oldLips, mapping, aligned, best.lips)
	var coveragePtr *float64
	if hasCoverage {
		coveragePtr = &coverage
	}
	return linePick{
		line:       best,
		similarity: sim,
		coverage:   coveragePtr,
		ambiguous:  ambiguous,
	}
}

func lipCoverage(oldLips []Span, mapping sourceMapping, aligned Span, current []Span) (float64, bool) {
	if len(oldLips) == 0 || len(current) == 0 {
		return 0, false
	}
	total := int64(0)
	covered := int64(0)
	for _, lip := range mergeSpans(oldLips) {
		mapped := mapping.mapSpan(lip)
		usable := Intersect(mapped, aligned)
		if usable.Len() == 0 {
			continue
		}
		total += usable.Len()
		covered += overlapWithAny(usable, current)
	}
	if total == 0 {
		return 0, false
	}
	value := float64(covered) / float64(total)
	if value > 1 {
		value = 1
	}
	return value, true
}

func (a *analysis) buildLip(oldLips []Span, pick linePick, mapping sourceMapping, aligned Span) *LipEvidence {
	lip := &LipEvidence{}
	for _, s := range mergeSpans(oldLips) {
		lip.Old = append(lip.Old, a.formatter.view(s))
		lip.Mapped = append(lip.Mapped, a.formatter.view(mapping.mapSpan(s)))
	}
	if pick.line != nil {
		if pick.line.line.ID != "" {
			lip.MatchedLine = pick.line.line.ID
		}
		for _, s := range pick.line.lips {
			lip.Current = append(lip.Current, a.formatter.view(s))
		}
	}
	if len(oldLips) == 0 || pick.line == nil {
		return lip
	}
	coverage, ok := lipCoverage(oldLips, mapping, aligned, pick.line.lips)
	if !ok {
		return lip
	}
	lip.Coverage = &coverage
	for _, s := range mergeSpans(oldLips) {
		lip.UsableFrames += Intersect(mapping.mapSpan(s), aligned).Len()
	}
	return lip
}

func shotDisplay(s *Shot, c *Cue) string {
	var parts []string
	if s.Scene != "" || s.Shot != "" {
		parts = append(parts, strings.Trim(strings.TrimSpace(s.Scene)+"/"+strings.TrimSpace(s.Shot), "/"))
	}
	if s.ID != "" {
		parts = append(parts, s.ID)
	} else if c != nil && c.ShotID != "" {
		parts = append(parts, c.ShotID)
	}
	if len(parts) == 0 {
		return "（未命名镜头）"
	}
	return strings.Join(parts, " ")
}
