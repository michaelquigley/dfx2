package main

import (
	"math"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-12 }

func TestConversionsMapTheEndpoints(t *testing.T) {
	for _, c := range []struct {
		name       string
		bottom, at float64
	}{
		{"raw", rawPosition(0), rawPosition(rawMax)},
		{"gain", gainPosition(gainMin), gainPosition(gainMax)},
		{"amplitude", amplitudePosition(0), amplitudePosition(1)},
	} {
		if c.bottom != 0 || c.at != 1 {
			t.Errorf("%s: positions %v and %v, want 0 and 1", c.name, c.bottom, c.at)
		}
	}
	if rawValue(0) != 0 || rawValue(1) != rawMax || gainValue(0) != gainMin || gainValue(1) != gainMax ||
		amplitudeValue(0) != 0 || amplitudeValue(1) != 1 {
		t.Fatal("values at the ends of travel")
	}
}

func TestConversionsRoundTrip(t *testing.T) {
	for _, v := range []int{0, 1, 2, 16383, 16384, 32766, rawMax} {
		if got := rawValue(rawPosition(v)); got != v {
			t.Errorf("raw %d came back %d", v, got)
		}
	}
	for _, db := range []float64{gainMin, -18, 0, 6.5, gainMax} {
		if got := gainValue(gainPosition(db)); !near(got, db) {
			t.Errorf("gain %v came back %v", db, got)
		}
	}
	for _, a := range []float64{0, 0.001, 0.125, 0.25, 1} {
		if got := amplitudeValue(amplitudePosition(a)); !near(got, a) {
			t.Errorf("amplitude %v came back %v", a, got)
		}
	}
}

// The integer strip rounds a position to its nearest step: one wheel notch
// (0.01) is 327.67 steps, so from zero it lands on 328.
func TestIntegerPositionsRoundToTheNearestStep(t *testing.T) {
	for _, c := range []struct {
		position float64
		want     int
	}{{0.01, 328}, {0.5, 16384}, {0.5 / rawMax, 1}, {0.49 / rawMax, 0}, {1 - 0.49/rawMax, rawMax}} {
		if got := rawValue(c.position); got != c.want {
			t.Errorf("rawValue(%v) = %d, want %d", c.position, got, c.want)
		}
	}
}

func TestAmplitudeTaperIsDocumentedPoints(t *testing.T) {
	if !near(amplitudeValue(0.5), 0.125) || !near(amplitudeValue(0.1), 0.001) {
		t.Fatalf("half travel %v, a tenth %v", amplitudeValue(0.5), amplitudeValue(0.1))
	}
	if amplitudeLabel(0) != "0.000 (-inf dB)" || amplitudeLabel(0.125) != "0.125 (-18.1 dB)" {
		t.Fatalf("labels %q %q", amplitudeLabel(0), amplitudeLabel(0.125))
	}
}
