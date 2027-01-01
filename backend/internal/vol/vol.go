// Package vol forecasts volatility. Direction is mostly unpredictable but the
// size of moves is not: volatility clusters, so recent turbulence predicts
// near-term turbulence. The model is a HAR (heterogeneous autoregressive)
// regression of future realised variance on weekly, monthly and quarterly
// realised variance, fitted directly for each horizon. RangeFor turns it into
// the range of prices to expect.
package vol

import "math"

const (
	eps        = 1e-10
	trainYears = 3 // of known outcomes before the first range
)

// windowsFor gives the bars in a week, a month and a quarter.
func windowsFor(barsPerYear int) [3]int {
	if barsPerYear > 300 { // trades every day (crypto)
		return [3]int{7, 30, 90}
	}
	return [3]int{5, 22, 66}
}

type series struct {
	r2   []float64 // cumulative sum of squared log returns: r2[i] = Σ r_k², k ≤ i
	logp []float64
	n    int
	win  [3]int // HAR windows, in bars
}

func newSeries(closes []float64, win [3]int) *series {
	s := &series{n: len(closes), win: win, r2: make([]float64, len(closes)), logp: make([]float64, len(closes))}
	for i, c := range closes {
		s.logp[i] = math.Log(c)
		if i > 0 {
			r := s.logp[i] - s.logp[i-1]
			if math.IsNaN(r) || math.IsInf(r, 0) {
				r = 0
			}
			s.r2[i] = s.r2[i-1] + r*r
		}
	}
	return s
}

// mean squared return over bars (a, b].
func (s *series) rv(a, b int) float64 { return (s.r2[b] - s.r2[a]) / float64(b-a) }

func (s *series) x(t int) [4]float64 {
	return [4]float64{1, math.Log(s.rv(t-s.win[0], t) + eps), math.Log(s.rv(t-s.win[1], t) + eps), math.Log(s.rv(t-s.win[2], t) + eps)}
}

// naive is the variance of the last 63 bars, the yardstick for the forecast.
func (s *series) naive(t int) float64 { return s.rv(t-63, t) }

type fit struct {
	beta  [4]float64
	smear float64 // mean exp(residual): bias correction from log to level
}

func (f *fit) predict(x [4]float64) float64 { return math.Exp(logDot(f.beta, x)) * f.smear }

// train fits the rows t in [lo, hi] (each needs bars up to t+h).
func (s *series) train(lo, hi, h int) *fit {
	var xtx [4][4]float64
	var xty [4]float64
	for t := lo; t <= hi; t++ {
		x := s.x(t)
		y := math.Log(s.rv(t, t+h) + eps)
		for i := range 4 {
			xty[i] += x[i] * y
			for j := range 4 {
				xtx[i][j] += x[i] * x[j]
			}
		}
	}
	for i := 1; i < 4; i++ {
		xtx[i][i] += 1e-6 * float64(hi-lo+1)
	}
	f := &fit{beta: solve4(xtx, xty), smear: 1}
	var sm float64
	for t := lo; t <= hi; t++ {
		sm += (s.rv(t, t+h) + eps) / math.Exp(logDot(f.beta, s.x(t)))
	}
	f.smear = sm / float64(hi-lo+1)
	return f
}

func logDot(b, x [4]float64) float64 {
	v := 0.0
	for j := range x {
		v += b[j] * x[j]
	}
	return v
}

// solve4 solves a 4×4 linear system by Gaussian elimination with pivoting.
func solve4(a [4][4]float64, b [4]float64) [4]float64 {
	for c := range 4 {
		p := c
		for r := c + 1; r < 4; r++ {
			if math.Abs(a[r][c]) > math.Abs(a[p][c]) {
				p = r
			}
		}
		a[c], a[p] = a[p], a[c]
		b[c], b[p] = b[p], b[c]
		if a[c][c] == 0 {
			continue
		}
		for r := c + 1; r < 4; r++ {
			k := a[r][c] / a[c][c]
			for j := c; j < 4; j++ {
				a[r][j] -= k * a[c][j]
			}
			b[r] -= k * b[c]
		}
	}
	var x [4]float64
	for r := 3; r >= 0; r-- {
		if a[r][r] == 0 {
			continue
		}
		v := b[r]
		for j := r + 1; j < 4; j++ {
			v -= a[r][j] * x[j]
		}
		x[r] = v / a[r][r]
	}
	return x
}
