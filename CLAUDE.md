# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build & Test

```bash
go build ./...          # build
go test ./...           # run all tests
go test -run TestName   # run a single test
go vet ./...            # lint
```

## Architecture

PSDTool-inspired CLI that reads PSD files and composites layers to PNG. Uses `github.com/oov/psd` for parsing (no blend support — compositing is done manually).

- **main.go** — CLI entry point with `list` and `compose` subcommands, plus layer selection logic (`selectLayer` does PSDTool-style exclusive switching within a group)
- **compose.go** — Layer compositing: walks visible layers, draws onto `*image.NRGBA` canvas with `draw.Over`, handles per-layer opacity

### Key behaviors

- **PSDTool prefix stripping**: Layer names prefixed with `!` or `*` (PSDTool conventions) are stripped for display and path matching via `stripPSDToolPrefix()`
- **Exclusive layer selection**: `selectLayer()` makes the target layer visible and hides its siblings in the same group (not all layers globally). Parent folders are made visible along the path.
- **Visibility flag**: `psd.Layer.Flags` bit 1 (value `2`) — `0` = visible, `1` = hidden. Manipulated via `setVisibility()`.
- Only Normal blend mode is supported (`draw.Over`).
