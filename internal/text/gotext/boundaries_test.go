package gotext

import (
	"slices"
	"strings"
	"testing"

	"github.com/michaelquigley/dfx2/internal/text"
)

func TestGraphemesAndSegments(t *testing.T) {
	split := func(s string, ends []int) (parts []string) {
		at := 0
		for _, end := range ends {
			parts, at = append(parts, s[at:end]), end
		}
		return parts
	}
	for s, want := range map[string]string{
		"":        "",
		"fi":      "f|i",
		"éx":     "é|x",
		"a👩‍👩‍👧b": "a|👩‍👩‍👧|b",
		"日本":      "日|本",
		"\tx ":    "\t|x| ",
	} {
		if got := strings.Join(split(s, Graphemes(s)), "|"); got != want {
			t.Errorf("graphemes of %q: %q", s, got)
		}
	}
	for s, want := range map[string]string{
		"":                     "",
		"one  two":             "one|  |two",
		"fmt.Println(\"a b\")": "fmt.Println|(\"|a| |b|\")",
		"éa b":                "éa| |b",
		"don't":                "don't",
		"snake_case 12":        "snake_case| |12",
	} {
		var parts []string
		at := 0
		for _, seg := range Segments(s) {
			if seg.Start != at || seg.Space != (strings.TrimSpace(s[seg.Start:seg.End]) == "") {
				t.Errorf("segment %+v of %q", seg, s)
			}
			parts, at = append(parts, s[seg.Start:seg.End]), seg.End
		}
		if got := strings.Join(parts, "|"); got != want {
			t.Errorf("segments of %q: %q, want %q", s, got, want)
		}
	}
}

// An editor's row keeps trailing spaces, and its clusters tile the line.
func TestRowPlacesEveryClusterAndTrailingSpace(t *testing.T) {
	s := text.NewSystem(fixtures(t), text.DefaultBudget)
	s.BeginFrame()
	defer s.EndFrame()
	for _, value := range []string{"", "ab  ", "ab שלום cd ", "office é "} {
		p, err := s.Paragraph(value, size)
		if err != nil {
			t.Fatal(err)
		}
		line, clusters, err := s.Row(p)
		if err != nil {
			t.Fatal(err)
		}
		measured, err := s.Measure(value, size)
		if err != nil || measured != line.Width {
			t.Fatalf("%q measures %v, its row %v: %v", value, measured, line.Width, err)
		}
		var covered []int
		var pen text.Fixed
		for _, c := range clusters {
			if c.X != pen {
				t.Fatalf("%q: cluster %+v does not follow at %v", value, c, pen)
			}
			pen += c.Width
			for i := c.Start; i < c.End; i++ {
				covered = append(covered, i)
			}
		}
		slices.Sort(covered)
		if n := len([]rune(value)); pen != line.Width || len(covered) != n || n > 0 && covered[n-1] != n-1 {
			t.Fatalf("%q: clusters cover %v of %v, runes %v", value, pen, line.Width, covered)
		}
	}
	p, _ := s.Paragraph("ab  ", size)
	row, _, _ := s.Row(p)
	if lines := must(s.Lines(p, 10000*64)); lines[0].Width >= row.Width {
		t.Fatalf("a label's line is %v wide, the row %v", lines[0].Width, row.Width)
	}
}
