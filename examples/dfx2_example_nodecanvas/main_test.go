package main

import (
	"testing"

	"github.com/michaelquigley/dfx2/ui"
)

func TestConnectionsAddOutputsAndRejectDuplicates(t *testing.T) {
	d := newDemo(nil)
	ask := func(from, to string) { d.apply(ui.GraphEdits{LinkCreated: &ui.LinkCreate{FromPin: from, ToPin: to}}) }
	ask("filter.out", "gain.side") // beside Source's
	ask("filter.out", "gain.side")
	ask("gain.out", "meter.in") // there from the start
	ask("source.out", "gain.in")
	if len(d.links) != 6 || d.links[4].id != "link-1" || d.links[5].id != "link-2" {
		t.Fatalf("%d links", len(d.links))
	}
	if l := d.links[4]; l.from != "filter.out" || l.to != "gain.side" {
		t.Fatalf("connected %s to %s", l.from, l.to)
	}
	d.apply(ui.GraphEdits{SelectionChanged: &ui.GraphSelection{Links: []any{"link-1"}}})
	if !d.links[4].selected || d.links[5].selected {
		t.Fatal("a new link is not selected like the others")
	}
}
