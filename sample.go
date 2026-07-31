package glow

import "math/rand/v2"

// samplePass reports whether a probabilistic sample with the given rate should
// keep an entry. A rate of 1 always passes; a rate of 0 always fails.
func samplePass(rate float64) bool {
	const fullRate = 1.0
	const emptyRate = 0.0
	if rate >= fullRate {
		return true
	}
	if rate <= emptyRate {
		return false
	}
	return rand.Float64() < rate
}
