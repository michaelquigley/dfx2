package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/michaelquigley/dfx2/ui"
)

// outline lists nodes by ID, indented, with a slash after a branch. A label
// that is not the ID's last element follows it.
func outline(nodes []*ui.TreeNode, indent string) []string {
	var out []string
	for _, n := range nodes {
		line := indent + filepath.ToSlash(n.ID)
		if n.IsBranch() {
			line += "/"
		}
		if n.Label != filepath.Base(n.ID) {
			line += " " + strings.TrimPrefix(n.Label, filepath.Base(n.ID)+" ")
		}
		out = append(append(out, line), outline(n.Children, indent+"  ")...)
	}
	return out
}

func TestReadTreeListsFoldersAndGoAndMarkdownFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.go", "a.md", "Z.go", "notes.txt", "Makefile", ".hidden.go", ".git/config.go",
		"sub/deep/x.go", "sub/y.md", "sub/image.png", "assets/logo.svg"} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	want := []string{"assets/", "empty/", "sub/", "  sub/deep/", "    sub/deep/x.go", "  sub/y.md", "Z.go", "a.md", "b.go"}

	// A link loop and a linked folder are left out; a broken link to a .go
	// file is an ordinary leaf. Windows allows links only to some users.
	links := map[string]string{"sub/loop": dir, "linked": filepath.Join(dir, "assets"), "broken.go": filepath.Join(dir, "nowhere.go")}
	linked := true
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			if runtime.GOOS != "windows" {
				t.Fatal(err)
			}
			linked = false
		}
	}
	if linked {
		want = append(want, "broken.go")
	}

	if runtime.GOOS == "linux" && os.Geteuid() != 0 {
		log.SetOutput(io.Discard)
		defer log.SetOutput(os.Stderr)
		closed := filepath.Join(dir, "closed")
		if err := os.Mkdir(closed, 0); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(closed, 0o755)
		want = slices.Insert(want, 1, "closed/ (couldn't read)")
	}

	nodes, err := readTree(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if got := outline(nodes, ""); !slices.Equal(got, want) {
		t.Fatalf("tree\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if _, err := newExplorer(filepath.Join(dir, "nowhere")); err == nil {
		t.Fatal("a missing directory opened")
	}
}

func TestOpenedListsEachFileOnceNewestFirst(t *testing.T) {
	e := &explorer{dir: t.TempDir()}
	for _, n := range []*ui.TreeNode{{ID: "a.go"}, {ID: "sub", Branch: true}, {ID: "b.go"}, {ID: "a.go"}} {
		e.activated(n)
	}
	if want := []string{"b.go", "a.go"}; !slices.Equal(e.opened, want) {
		t.Fatalf("opened %q, want %q", e.opened, want)
	}
}
