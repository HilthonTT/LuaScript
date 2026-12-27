// The media generator (scripts/media) lives in its own module so its
// rendering dependencies never reach the interpreter's go.mod, and so
// `go test ./...` at the repo root skips website/ (and its node_modules).
module github.com/hilthontt/luascript/website

go 1.27

require (
	github.com/srwiley/oksvg v0.1.0
	github.com/srwiley/rasterx v0.0.0-20261128054241-78f2104be592
	golang.org/x/image v0.49.0
)

require (
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)
