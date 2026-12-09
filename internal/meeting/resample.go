package meeting

import "math"

// resampler converts a stream of samples to SampleRate, with a windowed sinc
// low-pass filter.
type resampler struct {
	step   float64   // input samples per output sample
	half   int       // filter half-width, in input samples
	table  []float64 // half of the symmetric filter, tableStep points per input sample
	buf    []float64 // recent input
	center float64   // position in buf of the next output sample
}

const tableStep = 256

func newResampler(inRate float64) *resampler {
	step := inRate / SampleRate
	cutoff := 0.92 * math.Min(1, 1/step) // of the input Nyquist frequency
	r := &resampler{step: step, half: int(math.Ceil(16 / cutoff))}
	r.table = make([]float64, r.half*tableStep+2)
	for i := range r.table {
		x := float64(i) / tableStep
		if x >= float64(r.half) {
			break
		}
		window := 0.5 + 0.5*math.Cos(math.Pi*x/float64(r.half))
		r.table[i] = cutoff * window
		if x > 0 {
			r.table[i] = math.Sin(math.Pi*cutoff*x) / (math.Pi * x) * window
		}
	}
	// Silence before the first sample, so that the output is not delayed.
	r.buf = make([]float64, r.half)
	r.center = float64(r.half)
	return r
}

// process returns the output available after some more input. The last few
// samples stay in the filter until the next call.
func (r *resampler) process(in []float32) []int16 {
	for _, s := range in {
		r.buf = append(r.buf, float64(s))
	}
	var out []int16
	for int(r.center)+r.half < len(r.buf) {
		sum := 0.0
		for k := int(r.center) - r.half + 1; k <= int(r.center)+r.half; k++ {
			x := math.Abs(float64(k)-r.center) * tableStep
			i := int(x)
			if i+1 < len(r.table) {
				sum += r.buf[k] * (r.table[i] + (x-float64(i))*(r.table[i+1]-r.table[i]))
			}
		}
		out = append(out, int16(math.Round(32767*math.Max(-1, math.Min(1, sum)))))
		r.center += r.step
	}
	if drop := int(r.center) - r.half; drop > 0 {
		r.buf = append(r.buf[:0], r.buf[drop:]...)
		r.center -= float64(drop)
	}
	return out
}
