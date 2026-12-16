# File tree

The folders and the `.go` and `.md` files below a directory, in a tree that opens, selects and activates, with a second list of the files opened from it. This ports dfx's `dfx_example_filetree`. The example reads the directory. The tree knows only nodes and IDs.

From the repository root, `make` installs `dfx2_example_filetree` with cgo disabled. It can also run directly, on the current directory or another:

```sh
CGO_ENABLED=0 go run ./examples/dfx2_example_filetree [directory]
```

Linux/amd64 needs the system GTK 3 and Cairo runtime and a desktop display. Windows/amd64 needs only system DLLs. A directory that can't be read prints its error and exits 1. Closing the window exits 0, after any read in progress. Ctrl+C or SIGTERM does the same.

## What it shows

- Folders first, then files, each in name order.
- Only files ending in `.go` or `.md`.
- Nothing whose name starts with a dot.
- Every other folder, even when nothing in it matches.
- A folder it couldn't read, marked "(couldn't read)". The reason goes to stderr.
- Links to files, even broken ones, but not links to folders. They are left out, so a link can't loop.

It reads everything before the window opens. Nothing watches the directory.

## Mouse

| Press on | Once | Twice |
| --- | --- | --- |
| A folder's arrow | Opens or closes it | Does both |
| A file's row | Selects it | Opens it: it joins the Opened list |
| The rest of a folder's row | Selects it | Opens or closes it |

The whole width of a row works. Pressing below the rows only focuses the tree. The wheel scrolls, and Shift+wheel scrolls sideways.

## Keyboard

Tab reaches the tree. The selected row is blue while the keys go to it and gray otherwise.

| Key | Does |
| --- | --- |
| Up, Down, Page Up, Page Down, Home, End | Moves the selection |
| Right | Opens a folder, or enters an open one |
| Left | Closes a folder, or goes to its parent |
| Enter, either one | What a double-click does, once per press |

When the selected row isn't shown:

- **Scrolled away:** Left, Right and Enter first bring it back. Press again to act. The other keys move from it as usual.
- **In a closed folder:** the next key selects the nearest folder that shows. Home and End work as usual.
- **Nothing selected, or it's gone:** the next key selects the first row, or the last for End. Enter does nothing.

## Reload and Opened

**Reload** reads the directory again in the background; the tree stays usable meanwhile. Selection, open folders and scroll position survive, because the application keeps them by ID and an ID is a path below the directory. A renamed file is therefore a new node. If the read fails, the old rows stay and the error shows above them.

**Opened** lists each file once, newest first, and scrolls by itself. Pressing an entry selects that file, opens the folders above it and brings its row into view. It is a history, so files that have since gone stay listed. Pressing one of those updates the "Selected" line and highlights nothing.

Each selection and activation by mouse or key in the tree prints a line to stdout, and so does each finished Reload. Using an arrow prints nothing.

## Differences from dfx

- **Folders can be selected.** dfx highlights only files, and clicking an open folder's row there selects nothing.
- **Rows fill the width, with no gaps.** In dfx, part of the space between rows ignores clicks.
- **The keyboard works the tree.** dfx's has no keys.
- **One bad folder doesn't fail the rest.** In dfx a broken link, an unreadable folder or a link loop fails the whole tree.
- **The application owns selection, open folders and position,** so they outlive the nodes.

## Hands-on

Run it on the dfx2 repository.

1. Open folders by their arrows; nothing is selected. Click rows: files and folders both highlight. Double-click a folder and a file.
2. Close a folder over the selected file, then reopen it: the highlight returns.
3. Walk the tree with the arrows, Page Up and Page Down, Home and End. Press Enter on a folder and on a file, with each Enter key. Hold Enter: it acts once.
4. Scroll the selected row away and press Enter: it comes back without opening. Press Enter again.
5. Tab between the tree and the Opened list. The row turns gray when focus leaves.
6. Open several files, then collapse their folders. Press an entry in Opened: its file is selected and shown.
7. Add and delete a file outside the program, then press Reload. Selection, open folders and position stay.
8. Open enough folders to make the tree long. Say whether scrolling or stepping feels slow.
9. Leave the window alone: it stays idle. Close it: it exits 0.
