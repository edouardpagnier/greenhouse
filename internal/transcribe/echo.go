package transcribe

import (
	"math"
	"slices"

	"github.com/edouardpagnier/greenhouse/internal/meeting"
)

// Without headphones the microphone also hears the others through the
// speakers, and their words would be attributed to the user. removeEcho takes
// out of the microphone what the other track explains.
//
// It works on loudness in frequency bands, not on the waveform: the two tracks
// come from different clocks, and are only roughly aligned. With headphones
// nothing is explained, and nothing is removed.

const (
	frameSize = 512 // 32 ms
	hopSize   = frameSize / 2
	binCount  = frameSize/2 + 1
	// Room and device are taken as stable for this long.
	blockFrames = 60 * meeting.SampleRate / hopSize
	minDelay    = -12 // in hops of 16 ms: the tracks are not aligned better
	maxDelay    = 25
	echoDecay   = 0.65 // per hop, reverberation of a room
	echoMargin  = 10   // how far above the usual echo a sound must be
	gainFloor   = 0.01
	// Below this share of the sound left, around a moment, it was only echo:
	// its remains would still be transcribed.
	userShare = 0.2
	around    = 16 // hops on each side, a quarter of a second
)

func removeEcho(mic, others []int16) []int16 {
	n := min(len(mic), len(others))
	frames := n/hopSize - 1
	if frames < 1 {
		return mic
	}
	window := make([]float64, frameSize)
	for i := range window { // its square adds up to 1 with half-overlapping frames
		window[i] = math.Sin(math.Pi * (float64(i) + 0.5) / frameSize)
	}
	spectrum := func(s []int16, frame int, x []complex128) {
		for i := range x {
			x[i] = complex(float64(s[frame*hopSize+i])*window[i], 0)
		}
		fft(x, false)
	}
	out := make([]float64, len(mic))
	gains := make([]float64, binCount)
	for start := 0; start < frames; start += blockFrames {
		count := min(blockFrames, frames-start)
		micSpec := make([][]complex128, count)
		micPow, refPow := make([][]float64, count), make([][]float64, count)
		for f := range count {
			micSpec[f] = make([]complex128, frameSize)
			spectrum(mic, start+f, micSpec[f])
			micPow[f] = powers(micSpec[f])
			x := make([]complex128, frameSize)
			spectrum(others, start+f, x)
			refPow[f] = powers(x)
		}
		echo := expectedEcho(micPow, refPow)
		for f := range count {
			for k := range gains {
				g := 1.0
				if echo != nil && micPow[f][k] > 0 {
					g = math.Sqrt(max(gainFloor*gainFloor, 1-echoMargin*echo[f][k]/micPow[f][k]))
				}
				gains[k] = g
			}
			x := micSpec[f]
			// Smooth over neighbouring bands: fewer artefacts.
			for k := range binCount {
				g := (gains[max(0, k-1)] + gains[k] + gains[min(binCount-1, k+1)]) / 3
				x[k] *= complex(g, 0)
				if k > 0 && k < frameSize/2 {
					x[frameSize-k] *= complex(g, 0)
				}
			}
			fft(x, true)
			for i, v := range x {
				out[(start+f)*hopSize+i] += real(v) * window[i]
			}
		}
	}
	res := slices.Clone(mic) // the edges, and what has no counterpart
	for i := hopSize; i < frames*hopSize; i++ {
		res[i] = int16(math.Round(max(-32768, min(32767, out[i]))))
	}
	muteRemains(mic[:frames*hopSize], res)
	return res
}

func powers(x []complex128) []float64 {
	p := make([]float64, binCount)
	for k := range p {
		p[k] = real(x[k])*real(x[k]) + imag(x[k])*imag(x[k])
	}
	return p
}

// expectedEcho estimates how loud the others are in the microphone, or returns
// nil if they are silent.
func expectedEcho(mic, ref [][]float64) [][]float64 {
	delay := echoDelay(mic, ref)
	echo := make([][]float64, len(mic))
	held := make([]float64, binCount)
	for f := range echo {
		echo[f] = make([]float64, binCount)
		for k := range held {
			held[k] *= echoDecay
			if r := f - delay; r >= 0 && r < len(ref) {
				held[k] = max(held[k], ref[r][k])
			}
			echo[f][k] = held[k]
		}
	}
	const audible = 1e4
	ratios := make([]float64, 0, len(mic))
	heard := false
	for k := range binCount {
		ratios = ratios[:0]
		for f := range echo {
			if echo[f][k] > audible {
				ratios = append(ratios, mic[f][k]/echo[f][k])
			}
		}
		// The user talks over the others only part of the time: the median is
		// the echo alone.
		coupling := 0.0
		if len(ratios) >= 30 {
			slices.Sort(ratios)
			coupling = ratios[len(ratios)/2]
			heard = true
		}
		for f := range echo {
			echo[f][k] *= coupling
		}
	}
	if !heard {
		return nil
	}
	return echo
}

// echoDelay compares the loudness of the tracks over time.
func echoDelay(mic, ref [][]float64) int {
	m, r := loudness(mic), loudness(ref)
	best, at := 0.0, 0
	for d := minDelay; d <= maxDelay; d++ {
		sum := 0.0
		for f := range m {
			if g := f - d; g >= 0 && g < len(r) {
				sum += m[f] * r[g]
			}
		}
		if sum > best {
			best, at = sum, d
		}
	}
	return at
}

func loudness(p [][]float64) []float64 {
	out := make([]float64, len(p))
	mean := 0.0
	for f := range p {
		sum := 1.0
		for _, v := range p[f] {
			sum += v
		}
		out[f] = math.Log(sum)
		mean += out[f] / float64(len(p))
	}
	for f := range out {
		out[f] -= mean
	}
	return out
}

// muteRemains silences the moments where almost everything was removed.
func muteRemains(before, after []int16) {
	hops := len(before) / hopSize
	was, is := make([]float64, hops+1), make([]float64, hops+1) // running sums
	for h := range hops {
		was[h+1], is[h+1] = was[h], is[h]
		for i := h * hopSize; i < (h+1)*hopSize; i++ {
			was[h+1] += float64(before[i]) * float64(before[i])
			is[h+1] += float64(after[i]) * float64(after[i])
		}
	}
	for h := range hops {
		a, b := max(0, h-around), min(hops, h+around+1)
		if is[b]-is[a] < userShare*(was[b]-was[a]) {
			clear(after[h*hopSize : (h+1)*hopSize])
		}
	}
}
