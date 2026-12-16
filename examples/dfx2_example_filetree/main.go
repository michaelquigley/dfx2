// Command dfx2_example_filetree ports dfx's file tree example: the folders and
// the .go and .md files below a directory, in a tree that scrolls, selects and
// activates. Files opened from it collect in a second scrolling list. The
// example reads the directory; the tree knows only nodes and IDs.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/michaelquigley/dfx2"
	"github.com/michaelquigley/dfx2/ui"
)

// explorer is the application. Everything in it belongs to the UI thread.
type explorer struct {
	dir          string // absolute
	tree         *ui.Tree
	opened       []string // node IDs, newest first
	openedScroll ui.Scroll
	message      string
	reading      bool
	window       *ui.Window
}

func main() {
	flag.Usage = func() { fmt.Fprintln(flag.CommandLine.Output(), "usage: dfx2_example_filetree [directory]") }
	flag.Parse()
	dir := "."
	if flag.NArg() > 0 {
		dir = flag.Arg(0)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	e, err := newExplorer(dir)
	if err == nil {
		err = dfx2.Run(ctx, dfx2.Options{}, func(app *dfx2.App) error {
			w, err := ui.Open(app, dfx2.WindowOptions{Title: "File tree", Width: 800, Height: 600}, e.view)
			e.window = w
			return err
		})
	}
	// Closing the window ends Run. Signal cancellation alone is also a clean exit.
	if err != nil && !(cancellationOnly(err) && ctx.Err() != nil) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// cancellationOnly distinguishes ordinary cancellation from joined failures.
func cancellationOnly(err error) bool {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, child := range joined.Unwrap() {
			if child != nil && !cancellationOnly(child) {
				return false
			}
		}
		return true
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		return cancellationOnly(wrapped.Unwrap())
	}
	return err == context.Canceled
}

// newExplorer reads the whole directory, so a bad one fails before any window
// opens.
func newExplorer(dir string) (*explorer, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	roots, err := readTree(dir, "")
	if err != nil {
		return nil, err
	}
	e := &explorer{dir: dir}
	e.tree = &ui.Tree{Roots: roots, OnSelect: e.selected, OnActivate: e.activated}
	return e, nil
}

func (e *explorer) selected(n *ui.TreeNode) { fmt.Println("selected", n.ID) }

// activated reports a double-click or Enter. The tree has already opened or
// closed a folder.
func (e *explorer) activated(n *ui.TreeNode) {
	kind := "file"
	if n.IsBranch() {
		kind = "folder"
	} else if !slices.Contains(e.opened, n.ID) {
		e.opened = slices.Insert(e.opened, 0, n.ID)
	}
	fmt.Printf("activated %s (%s)\n", filepath.Join(e.dir, n.ID), kind)
}

func (e *explorer) view(f *ui.Frame) {
	f.Row(ui.Layout{Gap: 10}, func(f *ui.Frame) {
		if f.Button("reload", "Reload") {
			e.reload()
		}
		f.Label(e.dir)
	})
	if e.message != "" {
		f.Label(e.message)
	}
	if len(e.tree.Roots) == 0 {
		f.Label("No folders, .go or .md files here.")
	}
	f.Row(ui.Layout{Flex: 1, Gap: 10}, func(f *ui.Frame) {
		f.Tree("files", ui.Layout{Flex: 2}, e.tree)
		f.Scroll("opened", ui.Layout{Flex: 1, Gap: 6}, &e.openedScroll, func(f *ui.Frame) {
			f.Label("Opened")
			for _, id := range e.opened {
				if f.Button(id, id) {
					e.show(id)
				}
			}
		})
	})
	f.Label("Selected: " + e.tree.Selected)
}

// show selects a file and brings it into view.
func (e *explorer) show(id string) {
	e.tree.Selected = id
	e.tree.Reveal(id)
	_ = e.window.Invalidate() // this frame has already recorded the tree
}

// reload reads the directory again in the background, one read at a time. The
// current tree stays usable, and its selection, open folders and position
// carry over to the new nodes.
func (e *explorer) reload() {
	if e.reading {
		return
	}
	e.reading = e.window.Go("reload", func(context.Context) error {
		roots, err := readTree(e.dir, "")
		// Post refuses a closing window, where the result no longer matters,
		// and a full queue, which this example never fills.
		_ = e.window.Post(func() {
			e.reading, e.message = false, ""
			if err != nil {
				e.message = err.Error()
				fmt.Println("reload failed:", err)
			} else {
				e.tree.Roots = roots
				fmt.Println("reloaded")
			}
			_ = e.window.Invalidate()
		})
		return nil // returning the error would end the application
	}) == nil
}

// readTree lists the folders and the .go and .md files in dir/rel. IDs are
// paths below dir.
func readTree(dir, rel string) ([]*ui.TreeNode, error) {
	entries, err := os.ReadDir(filepath.Join(dir, rel))
	var folders, files []*ui.TreeNode
	for _, entry := range entries {
		name := entry.Name()
		node := &ui.TreeNode{ID: filepath.Join(rel, name), Label: name}
		switch ext := filepath.Ext(name); {
		case strings.HasPrefix(name, "."):
			// hidden: .git above all
		case entry.IsDir():
			children, err := readTree(dir, node.ID)
			if err != nil {
				log.Print(err)
				node.Label += " (couldn't read)"
			}
			node.Branch, node.Children = true, children
			folders = append(folders, node)
		case ext == ".go" || ext == ".md":
			files = append(files, node)
		}
	}
	return append(folders, files...), err
}
