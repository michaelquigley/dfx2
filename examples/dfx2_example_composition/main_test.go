package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/michaelquigley/dfx2"
	"github.com/michaelquigley/dfx2/internal/appcore"
	"github.com/michaelquigley/dfx2/internal/platform"
	"github.com/michaelquigley/dfx2/internal/platform/fake"
	"github.com/michaelquigley/dfx2/internal/text/gotext"
	"github.com/michaelquigley/dfx2/ui"
)

func TestPanelCheckboxDoesNotChangeQueuedAdd(t *testing.T) {
	engine, err := gotext.NewFaces(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	if err := gotext.Preset(engine); err != nil {
		t.Fatal(err)
	}
	tab := platform.Input{Kind: platform.KeyDown, Key: platform.KeyTab}
	back := tab
	back.Modifiers = platform.ModShift
	down := platform.Input{Kind: platform.KeyDown, Key: platform.KeySpace}
	up := platform.Input{Kind: platform.KeyUp, Key: platform.KeySpace}
	for name, inputs := range map[string][]platform.Input{
		"add then checkbox": {tab, tab, down, up, back, down, up},
		"checkbox then add": {tab, down, up, tab, down, up},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			err := appcore.RunBackend(ctx, dfx2.Options{}, func(app *dfx2.App) error {
				defer app.Quit()
				p := newModel().panels["p1"]
				if !p.showDescription {
					return fmt.Errorf("description must start visible")
				}
				if _, err := ui.Open(app, dfx2.WindowOptions{Width: 400, Height: 400}, func(f *ui.Frame) {
					panelView(f, p, false)
				}); err != nil {
					return err
				}
				content, err := appcore.AuditionContent(appcore.ContentWindows(app)[0])
				if err != nil {
					return err
				}
				// Drive the real panel and widgets synchronously on the UI thread.
				// Both actions reach one evaluation; no native timing is involved.
				req := appcore.FrameRequest{Now: time.Now(), Surface: platform.Surface{Width: 400, Height: 400, Scale: 1, Visible: true}}
				if _, err := content.Frame(req); err != nil {
					return err
				}
				req.Input = inputs
				result, err := content.Frame(req)
				if err != nil {
					return err
				}
				if result.Consumed != len(inputs) || p.count != 1 || p.showDescription {
					return fmt.Errorf("consumed %d/%d inputs, count %d, description visible %t; want all inputs, count 1 and description hidden", result.Consumed, len(inputs), p.count, p.showDescription)
				}
				return nil
			}, &fake.Backend{})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
