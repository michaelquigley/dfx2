# Counter example

The smallest dfx2 application with a control: one window, one `Frame.Button` and a count the application owns. It ports dfx's `dfx_example_simple` and is meant to be read in one sitting; `main.go` is the whole program.

From the repository root, `make` installs `dfx2_example_counter` with cgo disabled. It can also run directly:

```sh
CGO_ENABLED=0 go run ./examples/dfx2_example_counter
```

Linux/amd64 needs the system GTK 3 and Cairo runtime and a desktop display. Windows/amd64 needs only system DLLs. Closing the window ends the program; Ctrl+C or SIGTERM cancels and drains, then exits 0.

## Differences from dfx

- **Space is focused activation, not a global shortcut.** dfx's simple example registered Space as a window-wide action. Here Tab focuses the button and Space activates it, once per press; holding Space does not repeat. There are no application-wide shortcuts or Enter/default-button behavior yet.
- **The view handles the activation before recording the count.** dfx2 calls the view once per frame and never replays it, so a label recorded before the button would show the old count until something else caused a frame. The example records the button first instead of requesting another frame.
- **Nothing runs while idle.** There is no worker, polling loop or periodic invalidation; the window draws only for input, resizing and exposure.

## Hands-on

1. Click the button several times; the count follows each click at once.
2. Press Tab to focus the button, then press and hold Space: the button shows pressed and the count does not change until release. Release; the count goes up by one.
3. Hold Space again, press Tab while holding, then release: nothing is counted, because traversal cancels the press.
4. Press outside the button, or press on it and release outside: nothing is counted.
5. Resize the window; the labels rewrap. Leave it alone and it stays idle.
6. Close the window; the process exits 0.
