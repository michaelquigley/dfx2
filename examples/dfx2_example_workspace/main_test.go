package main

import "testing"

// A preset is matched exactly, never by rounding: 1.000025 reads as 1 on the
// slider but leaves Preset blank.
func TestPresetIndexMatchesOnlyExactPresets(t *testing.T) {
	for zoom, want := range map[float64]int{0.5: 0, 1: 2, 1.5: 4, 3: 10, 1.000025: -1, 1.0025: -1, 1.1: -1, 1.525: -1} {
		if got := presetIndex(zoom); got != want {
			t.Errorf("presetIndex(%v) = %d, want %d", zoom, got, want)
		}
	}
	if len(zoomPresets) != 11 || zoomLabels[2] != "100%" || zoomLabels[10] != "300%" {
		t.Fatalf("presets %v %v", zoomPresets, zoomLabels)
	}
}
