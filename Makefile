.DEFAULT_GOAL := build
export CGO_ENABLED := 0

.PHONY: build test clean

build:
	go install ./...

test:
	go test ./... -count=1
	go vet ./...

clean:
	go clean ./...
	go clean -i ./examples/mixer ./examples/lifetime ./examples/webview ./examples/dfx2_example_counter ./examples/dfx2_example_composition ./examples/dfx2_example_faders ./examples/dfx2_example_meters ./examples/dfx2_example_actions ./examples/dfx2_example_dash ./examples/dfx2_example_filetree ./examples/dfx2_example_workspace ./examples/dfx2_example_nodecanvas
