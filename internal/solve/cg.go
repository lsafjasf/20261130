package solve

import "math"

// row is one weighted least-squares constraint: coeff·x ≈ rhs. Variables live
// in one unified (camera, time, channel) space so cross-channel rows (skin
// chromaticity differences) are first-class citizens.
type row struct {
	vars  []int
	coeff []float64
	rhs   float64
	baseW float64 // family weight / measurement sigma
	huber float64 // IRLS multiplier, 1 on the first pass
	kind  string
}

func (r *row) weight() float64 { return r.baseW * r.huber }

// sparseNormal represents AᵀWA implicitly from the row list, which keeps the
// solver allocation-light per CG iteration.
type sparseNormal struct {
	rows []row
	n    int
	diag []float64 // Jacobi preconditioner, refreshed per IRLS pass
}

func newSparseNormal(rows []row, n int) *sparseNormal {
	s := &sparseNormal{rows: rows, n: n, diag: make([]float64, n)}
	s.rebuildDiag()
	return s
}

func (s *sparseNormal) rebuildDiag() {
	for i := range s.diag {
		s.diag[i] = 0
	}
	for ri := range s.rows {
		w := s.rows[ri].weight()
		for k, v := range s.rows[ri].vars {
			c := s.rows[ri].coeff[k]
			s.diag[v] += w * c * c
		}
	}
	for i, d := range s.diag {
		if d < 1e-12 {
			s.diag[i] = 1 // unconstrained direction; pin numerically
		}
	}
}

// apply returns AᵀWA x.
func (s *sparseNormal) apply(x []float64) []float64 {
	out := make([]float64, s.n)
	for ri := range s.rows {
		r := &s.rows[ri]
		var ax float64
		for k, v := range r.vars {
			ax += r.coeff[k] * x[v]
		}
		w := r.weight() * ax
		for k, v := range r.vars {
			out[v] += w * r.coeff[k]
		}
	}
	return out
}

func (s *sparseNormal) rhs() []float64 {
	b := make([]float64, s.n)
	for ri := range s.rows {
		r := &s.rows[ri]
		w := r.weight() * r.rhs
		for k, v := range r.vars {
			b[v] += w * r.coeff[k]
		}
	}
	return b
}

// precond solves M z = r with M = diag(AᵀWA).
func (s *sparseNormal) precond(r []float64) []float64 {
	z := make([]float64, s.n)
	for i := range r {
		z[i] = r[i] / s.diag[i]
	}
	return z
}

// cg solves the normal equations with Jacobi-preconditioned conjugate
// gradient, returning the estimated log-gain vector.
func (s *sparseNormal) cg(b []float64, maxIter int, tol float64) []float64 {
	x := make([]float64, s.n)
	r := append([]float64(nil), b...)
	z := s.precond(r)
	p := append([]float64(nil), z...)
	rz := dot(r, z)
	bNorm := math.Sqrt(dot(b, b))
	if bNorm < 1e-15 {
		return x
	}
	for it := 0; it < maxIter; it++ {
		ap := s.apply(p)
		pap := dot(p, ap)
		if pap < 1e-18 {
			break
		}
		alpha := rz / pap
		for i := range x {
			x[i] += alpha * p[i]
			r[i] -= alpha * ap[i]
		}
		if math.Sqrt(dot(r, r))/bNorm < tol {
			break
		}
		z = s.precond(r)
		rzNew := dot(r, z)
		beta := rzNew / rz
		for i := range p {
			p[i] = z[i] + beta*p[i]
		}
		rz = rzNew
	}
	return x
}

func dot(a, b []float64) float64 {
	var d float64
	for i := range a {
		d += a[i] * b[i]
	}
	return d
}
