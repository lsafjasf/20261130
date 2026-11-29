// Package solve estimates per-camera shading drift on the log-gain grid and
// turns the estimate into inverse corrections. It needs no reference camera:
// gray-card and overlap pairs form a graph whose consensus is the solution.
package solve

import (
	"math"
	"sort"

	"shadetrack/internal/model"
)

var log2 = math.Ln2

// Run solves the full estimation problem and assembles the result.
func Run(in model.MeasurementFile, cfg model.SolveConfig) (*model.SolveResult, []string) {
	var warnings []string
	cams := append([]string(nil), in.Cameras...)
	if len(cams) == 0 {
		cams = discoverCameras(in.Observations)
	}
	times := uniqueTimes(in.Observations)
	if len(cams) < 2 || len(times) < 1 {
		warnings = append(warnings, "need at least two cameras and one timestamp")
	}

	var gray, skin, overlap []model.Observation
	for _, o := range in.Observations {
		switch o.Kind {
		case kindGray:
			gray = append(gray, o)
		case kindSkin:
			skin = append(skin, o)
		case kindOverlap:
			overlap = append(overlap, o)
		default:
			warnings = append(warnings, "ignored unknown observation kind: "+o.Kind)
		}
	}

	b := newBuilder(cams, times, cfg)
	b.addGray(gray)
	b.addSkin(skin)
	b.addOverlap(overlap)
	b.addPinsAndSmoothing(gray, skin, overlap)

	n := len(cams) * len(times) * 3
	sn := newSparseNormal(b.rows, n)
	var x []float64
	for iter := 0; iter < maxInt(cfg.IRLSIter, 1); iter++ {
		rhs := sn.rhs()
		x = sn.cg(rhs, cfg.MaxCGIter, cfg.CGTolerance)
		if iter < maxInt(cfg.IRLSIter, 1)-1 {
			reweight(sn, x, robustScale(sn.rows, x), cfg.HuberDelta)
			sn.rebuildDiag()
		}
	}

	res := assemble(cams, times, x, b.support, cfg)
	res.AnchorCount = map[string]int{
		kindGray:    len(gray),
		kindSkin:    len(skin),
		kindOverlap: len(overlap),
	}
	res.Connected = isConnected(cams, gray, overlap)
	res.Residuals = residuals(b.rows, x)
	if !res.Connected {
		warnings = append(warnings, "camera pair graph is disconnected; drift between groups is unobservable")
	}
	return res, warnings
}

func discoverCameras(obs []model.Observation) []string {
	seen := map[string]bool{}
	var cams []string
	for _, o := range obs {
		if !seen[o.Camera] {
			seen[o.Camera] = true
			cams = append(cams, o.Camera)
		}
	}
	sort.Strings(cams)
	return cams
}

func uniqueTimes(obs []model.Observation) []float64 {
	seen := map[float64]bool{}
	var ts []float64
	for _, o := range obs {
		if !seen[o.Time] {
			seen[o.Time] = true
			ts = append(ts, o.Time)
		}
	}
	sort.Float64s(ts)
	return ts
}

// addPinsAndSmoothing fixes each camera's t0 log-gain at zero (creative
// exposure is preserved by definition) and adds temporal priors so sparse,
// noisy anchors still yield a smooth drift curve.
func (b *builder) addPinsAndSmoothing(gray, skin, overlap []model.Observation) {
	observed := map[string]bool{}
	for _, o := range append(append(append([]model.Observation{}, gray...), skin...), overlap...) {
		observed[o.Camera] = true
	}
	nt := len(b.times)
	for ci, cam := range b.cams {
		if !observed[cam] {
			continue
		}
		for ch := 0; ch < 3; ch++ {
			first := b.varID(cam, b.times[0], ch)
			b.rows = append(b.rows, row{
				vars: []int{first}, coeff: []float64{1}, rhs: 0,
				// Hard baseline: each camera's t0 gain is defined as zero so
				// correction removes drift only, never the creative exposure.
				baseW: 1e6, huber: 1, kind: kindPin,
			})
		}
		for k := 1; k < nt; k++ {
			dt := b.times[k] - b.times[k-1]
			scale := math.Max(dt, 1e-6)
			w1 := cfgWeight(b.cfg.Weights.Smooth1) / scale
			for ch := 0; ch < 3; ch++ {
				prev := ((ci*nt)+k-1)*3 + ch
				cur := ((ci*nt)+k)*3 + ch
				b.rows = append(b.rows, row{
					vars: []int{cur, prev}, coeff: []float64{1, -1}, rhs: 0,
					baseW: w1, huber: 1, kind: kindSmooth,
				})
			}
			if k < 2 {
				continue
			}
			w2 := cfgWeight(b.cfg.Weights.Smooth2) / (scale * scale)
			for ch := 0; ch < 3; ch++ {
				a := ((ci*nt)+k-2)*3 + ch
				m := ((ci*nt)+k-1)*3 + ch
				c := ((ci*nt)+k)*3 + ch
				b.rows = append(b.rows, row{
					vars: []int{a, m, c}, coeff: []float64{1, -2, 1}, rhs: 0,
					baseW: w2, huber: 1, kind: kindSmooth,
				})
			}
		}
	}
}

func cfgWeight(w float64) float64 {
	if w <= 0 {
		return 0
	}
	return w
}

// robustScale estimates the inlier residual spread with the median absolute
// deviation (scaled to match a Gaussian sigma), so the Huber threshold adapts
// to the actual noise level instead of the row weights.
func robustScale(rows []row, x []float64) float64 {
	var resids []float64
	for ri := range rows {
		r := &rows[ri]
		if r.kind == kindPin || r.kind == kindSmooth {
			continue
		}
		var pred float64
		for k, v := range r.vars {
			pred += r.coeff[k] * x[v]
		}
		resids = append(resids, math.Abs(pred-r.rhs))
	}
	if len(resids) == 0 {
		return 1
	}
	sort.Float64s(resids)
	med := resids[len(resids)/2]
	var dev []float64
	for _, v := range resids {
		dev = append(dev, math.Abs(v-med))
	}
	sort.Float64s(dev)
	mad := dev[len(dev)/2]
	sigma := 1.4826 * mad
	if sigma < 1e-4 {
		// Near-perfect fit: fall back to a small absolute floor so a single
		// gross outlier still gets down-weighted.
		sigma = 1e-4
	}
	return sigma
}

// reweight applies the standard Huber kernel using a robust residual scale.
func reweight(sn *sparseNormal, x []float64, sigma, delta float64) {
	for ri := range sn.rows {
		r := &sn.rows[ri]
		if r.kind == kindPin || r.kind == kindSmooth {
			continue
		}
		var pred float64
		for k, v := range r.vars {
			pred += r.coeff[k] * x[v]
		}
		z := math.Abs(pred-r.rhs) / sigma
		if z <= delta {
			r.huber = 1
		} else {
			r.huber = delta / z
		}
	}
}

func assemble(cams []string, times []float64, x, support []float64, cfg model.SolveConfig) *model.SolveResult {
	res := &model.SolveResult{Cameras: cams, Times: times, Config: cfg}
	maxSupport := 0.0
	for _, s := range support {
		if s > maxSupport {
			maxSupport = s
		}
	}
	if maxSupport == 0 {
		maxSupport = 1
	}
	nt := len(times)
	for ci, cam := range cams {
		for ti, t := range times {
			base := (ci*nt + ti) * 3
			xr, xg, xb := x[base], x[base+1], x[base+2]
			ae := (0.2126*xr + 0.7152*xg + 0.0722*xb) / log2
			nodeSupport := support[base] + support[base+1] + support[base+2]
			conf := 1 - math.Exp(-3*nodeSupport/maxSupport)
			res.Timeline = append(res.Timeline, model.NodeState{
				Time:       t,
				Camera:     cam,
				GainLogR:   xr,
				GainLogG:   xg,
				GainLogB:   xb,
				AEStops:    ae,
				AWBRedX:    (xr - xg) / log2,
				AWBBlueX:   (xb - xg) / log2,
				Confidence: math.Round(conf*1000) / 1000,
			})
			res.Corrections = append(res.Corrections, model.Correction{
				Time:      t,
				Camera:    cam,
				MultR:     math.Exp(-xr),
				MultG:     math.Exp(-xg),
				MultB:     math.Exp(-xb),
				KneeStart: cfg.KneeStart,
			})
		}
	}
	return res
}

func isConnected(cams []string, gray, overlap []model.Observation) bool {
	graph := map[string]map[string]bool{}
	addEdge := func(a, b string) {
		if graph[a] == nil {
			graph[a] = map[string]bool{}
		}
		if graph[b] == nil {
			graph[b] = map[string]bool{}
		}
		graph[a][b] = true
		graph[b][a] = true
	}
	for _, g := range groupObs(gray) {
		for i := 1; i < len(g); i++ {
			addEdge(g[0].Camera, g[i].Camera)
		}
	}
	for _, g := range groupObs(overlap) {
		for i := 1; i < len(g); i++ {
			addEdge(g[0].Camera, g[i].Camera)
		}
	}
	if len(cams) == 0 {
		return false
	}
	seen := map[string]bool{cams[0]: true}
	queue := []string{cams[0]}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for next := range graph[cur] {
			if !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	for _, c := range cams {
		if !seen[c] {
			return false
		}
	}
	return true
}

func residuals(rows []row, x []float64) []model.Residual {
	acc := map[string]struct {
		n   int
		sum float64
	}{}
	for _, r := range rows {
		if r.kind == kindPin || r.kind == kindSmooth {
			continue
		}
		var pred float64
		for k, v := range r.vars {
			pred += r.coeff[k] * x[v]
		}
		d := (pred - r.rhs) / log2
		a := acc[r.kind]
		a.n++
		a.sum += d * d
		acc[r.kind] = a
	}
	var out []model.Residual
	for _, kind := range []string{kindGray, kindSkin, kindOverlap} {
		a := acc[kind]
		rms := 0.0
		if a.n > 0 {
			rms = math.Sqrt(a.sum / float64(a.n))
		}
		out = append(out, model.Residual{Kind: kind, Count: a.n, RMSStops: rms})
	}
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
