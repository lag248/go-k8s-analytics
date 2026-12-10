package analytics

import "math"

// Window retains the last N+1 values: N values are the reference window and
// the additional value is the latest observation being evaluated.
type Window struct {
	values []float64
	size   int
	next   int
	count  int
}

func NewWindow(size int) *Window {
	if size < 1 {
		size = 1
	}
	return &Window{values: make([]float64, size+1), size: size}
}

func (w *Window) Size() int { return w.size }

// Len returns the number of values available in the rolling reference window.
func (w *Window) Len() int {
	if w.count > w.size {
		return w.size
	}
	return w.count
}

// Values returns all retained values in chronological order, including the
// latest observation. The returned slice is independent of the ring buffer.
func (w *Window) Values() []float64 {
	return w.latest(w.count)
}

func (w *Window) latest(n int) []float64 {
	if n > w.count {
		n = w.count
	}
	if n < 0 {
		n = 0
	}
	out := make([]float64, n)
	start := (w.next - n + len(w.values)) % len(w.values)
	for i := 0; i < n; i++ {
		out[i] = w.values[(start+i)%len(w.values)]
	}
	return out
}

func (w *Window) Add(value float64) {
	w.values[w.next] = value
	w.next = (w.next + 1) % len(w.values)
	if w.count < len(w.values) {
		w.count++
	}
}

func (w *Window) Mean() (float64, bool) {
	values := w.latest(w.size)
	if len(values) == 0 {
		return 0, false
	}
	sum := 0.0
	for _, value := range values {
		sum += value
	}
	return sum / float64(len(values)), true
}

// Stats returns the population standard deviation of the most recent N
// observations. The latest observation is included after it is added.
func (w *Window) Stats() (mean, stddev float64, ok bool) {
	values := w.latest(w.size)
	if len(values) == 0 {
		return 0, 0, false
	}
	for _, value := range values {
		mean += value
	}
	mean /= float64(len(values))
	sumSquares := 0.0
	for _, value := range values {
		delta := value - mean
		sumSquares += delta * delta
	}
	variance := sumSquares / float64(len(values))
	return mean, math.Sqrt(variance), true
}

// ZScore compares the supplied value with the preceding N observations.
// ready is false until N reference observations are available.
func (w *Window) ZScore(value float64) (score float64, ready bool) {
	if w.count < w.size {
		return 0, false
	}
	mean, stddev, _ := w.Stats()
	if stddev < 1e-9 {
		return 0, true
	}
	return (value - mean) / stddev, true
}
