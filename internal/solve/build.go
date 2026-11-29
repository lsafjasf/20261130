package solve

import (
	"math"
	"sort"

	"shadetrack/internal/color"
	"shadetrack/internal/model"
)

const (
	kindGray    = "gray"
	kindSkin    = "skin"
	kindOverlap = "overlap"
	kindSmooth  = "smooth"
	kindPin     = "pin"
)

// builder holds the indexed variable layout: one log-gain per
// (camera, timestamp, channel), channel order R,G,B.
type builder struct {
	cfg     model.SolveConfig
	cams    []string
	camIdx  map[string]int
	times   []float64
	timeIdx map[float64]int
	rows    []row
	support []float64 // per-node cumulative data weight
}

func newBuilder(cams []string, times []float64, cfg model.SolveConfig) *builder {
	ci := map[string]int{}
	for i, c := range cams {
		ci[c] = i
	}
	ti := map[float64]int{}
	for i, t := range times {
		ti[t] = i
	}
	n := len(cams) * len(times) * 3
	return &builder{
		cfg:     cfg,
		cams:    cams,
		camIdx:  ci,
		times:   times,
		timeIdx: ti,
		rows:    nil,
		support: make([]float64, n),
	}
}

func (b *builder) varID(cam string, t float64, ch int) int {
	return (b.camIdx[cam]*len(b.times)+b.timeIdx[t])*3 + ch
}

func channelVal(o model.Observation, ch int) float64 {
	switch ch {
	case 0:
		return o.R
	case 1:
		return o.G
	default:
		return o.B
	}
}

// relSigma estimates the log-domain measurement sigma from within-patch
// spread, falling back to a per-family floor when statistics are missing.
func relSigma(o model.Observation, floor float64) float64 {
	mean := (o.R + o.G + o.B) / 3
	if mean <= 0 {
		return 1
	}
	if o.Std > 0 {
		return math.Max(o.Std/mean, floor)
	}
	return floor * 1.5
}

func familyWeight(cfg model.SolveConfig, kind string, sigma float64) float64 {
	var w float64
	switch kind {
	case kindGray:
		w = cfg.Weights.Gray
	case kindSkin:
		w = cfg.Weights.Skin
	default:
		w = cfg.Weights.Overlap
	}
	weight := w / (sigma * sigma)
	capW := w * 1000
	if weight > capW {
		weight = capW
	}
	return weight
}

// addPairDiff binds two views of the same scene content at one timestamp:
// x_i - x_j = ln(v_i) - ln(v_j).
func (b *builder) addPairDiff(oi, oj model.Observation, kind string, floor float64) {
	sigma := math.Max(relSigma(oi, floor), relSigma(oj, floor))
	w := familyWeight(b.cfg, kind, sigma)
	for ch := 0; ch < 3; ch++ {
		vi, vj := channelVal(oi, ch), channelVal(oj, ch)
		if vi <= 0 || vj <= 0 {
			continue
		}
		ii, jj := b.varID(oi.Camera, oi.Time, ch), b.varID(oj.Camera, oj.Time, ch)
		b.rows = append(b.rows, row{
			vars:  []int{ii, jj},
			coeff: []float64{1, -1},
			rhs:   math.Log(vi) - math.Log(vj),
			baseW: w,
			huber: 1,
			kind:  kind,
		})
		b.support[ii] += w
		b.support[jj] += w
	}
}

// addGroup binds every view of one anchor at one timestamp to a pivot view.
// The star topology carries the same relative information as the full
// pairwise set with fewer, better-conditioned least-squares rows.
func (b *builder) addGroup(group []model.Observation, kind string, floor float64) {
	if len(group) < 2 {
		return
	}
	pivot := group[0]
	for j := 1; j < len(group); j++ {
		b.addPairDiff(pivot, group[j], kind, floor)
	}
}

type groupKey struct {
	t float64
	a string
}

func groupObs(obs []model.Observation) map[groupKey][]model.Observation {
	m := map[groupKey][]model.Observation{}
	for _, o := range obs {
		k := groupKey{o.Time, o.AnchorID}
		m[k] = append(m[k], o)
	}
	return m
}

// addGray builds shared-gray-card constraints. Non-neutral measurements are
// rejected so a mislabeled patch cannot poison the estimate.
func (b *builder) addGray(obs []model.Observation) {
	for _, g := range groupObs(obs) {
		valid := g[:0]
		for _, o := range g {
			if color.IsNeutral(color.RGB{R: o.R, G: o.G, B: o.B}, b.cfg.NeutralTol) {
				valid = append(valid, o)
			}
		}
		b.addGroup(valid, kindGray, 0.015)
	}
	// Temporal chain per camera: a gray card has constant reflectance, so the
	// same camera's reading of it across time drifts only by that camera's
	// gain plus the rig-wide light change (common mode, absorbed by the t0
	// baseline). These rows make per-camera ramp drift observable, which
	// same-timestamp pair rows alone cannot do.
	b.addTemporalChain(obs, kindGray, 0.015)
}

// addOverlap binds overlapping image regions exactly like gray pairs but with
// a wider sigma floor, since content registration is never pixel-perfect.
func (b *builder) addOverlap(obs []model.Observation) {
	for _, g := range groupObs(obs) {
		b.addGroup(g, kindOverlap, 0.025)
	}
}

// addTemporalChain links each camera's later readings of one anchor back to
// its earliest reading, in all three channels (neutral/overlap content).
func (b *builder) addTemporalChain(obs []model.Observation, kind string, floor float64) {
	first := map[string]model.Observation{}
	all := append([]model.Observation(nil), obs...)
	sort.Slice(all, func(i, j int) bool { return all[i].Time < all[j].Time })
	for _, o := range all {
		key := o.Camera + "|" + o.AnchorID
		ref, ok := first[key]
		if !ok {
			first[key] = o
			continue
		}
		b.addPairDiff(o, ref, kind, floor)
	}
}

// addSkin constrains chromaticity only (R/G and B/G), both over time within a
// camera and across cameras at the same timestamp. Skin luminance is driven by
// real lighting and key/fill ratios, so it must not be treated as constant.
func (b *builder) addSkin(obs []model.Observation) {
	groups := groupObs(obs)
	// Cross-camera: same face seen by several cameras at the same time.
	for _, g := range groups {
		for i := 0; i < len(g); i++ {
			for j := i + 1; j < len(g); j++ {
				b.addChromaDiff(g[i], g[j], true)
			}
		}
	}
	// Within-camera temporal: anchor each camera to its earliest skin sample.
	first := map[string]model.Observation{}
	all := append([]model.Observation(nil), obs...)
	sort.Slice(all, func(i, j int) bool { return all[i].Time < all[j].Time })
	for _, o := range all {
		key := o.Camera + "|" + o.AnchorID
		ref, ok := first[key]
		if !ok {
			first[key] = o
			continue
		}
		b.addChromaDiff(o, ref, false)
	}
}

func chroma(o model.Observation) (rg, bg float64, ok bool) {
	if o.R <= 0 || o.G <= 0 || o.B <= 0 {
		return 0, 0, false
	}
	return math.Log(o.R / o.G), math.Log(o.B / o.G), true
}

// addChromaDiff emits R/G and B/G rows. sameTime rows carry cross-camera
// weight; temporal rows are softened slightly.
func (b *builder) addChromaDiff(oi, oj model.Observation, sameTime bool) {
	rgi, bgi, ok1 := chroma(oi)
	rgj, bgj, ok2 := chroma(oj)
	if !ok1 || !ok2 {
		return
	}
	sigma := math.Max(relSigma(oi, 0.04), relSigma(oj, 0.04))
	w := familyWeight(b.cfg, kindSkin, sigma)
	if !sameTime {
		w *= 0.7
	}
	emit := func(ci, cj int, rhs float64) {
		// (x_ci - x_gi) - (x_cj - x_gj) = rhs
		ri, gi := b.varID(oi.Camera, oi.Time, ci), b.varID(oi.Camera, oi.Time, 1)
		rj, gj := b.varID(oj.Camera, oj.Time, cj), b.varID(oj.Camera, oj.Time, 1)
		b.rows = append(b.rows, row{
			vars:  []int{ri, gi, rj, gj},
			coeff: []float64{1, -1, -1, 1},
			rhs:   rhs,
			baseW: w,
			huber: 1,
			kind:  kindSkin,
		})
		b.support[ri] += w
		b.support[rj] += w
	}
	emit(0, 0, rgi-rgj)
	emit(2, 2, bgi-bgj)
}
