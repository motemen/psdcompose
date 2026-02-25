package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/oov/psd"
)

// stripPSDToolPrefix removes PSDTool-specific prefixes from layer names.
// e.g. "*目", "!背景" → "目", "背景"
func stripPSDToolPrefix(name string) string {
	return strings.TrimLeft(name, "!*")
}

type psdToolPrefix int

const (
	prefixNone  psdToolPrefix = iota
	prefixRadio               // *
	prefixForce               // !
)

func getPSDToolPrefix(name string) psdToolPrefix {
	if strings.HasPrefix(name, "*") {
		return prefixRadio
	}
	if strings.HasPrefix(name, "!") {
		return prefixForce
	}
	return prefixNone
}

func usage() {
	fmt.Fprintf(os.Stderr, `Usage:
  psdcompose list <file.psd>
  psdcompose compose <file.psd> -o <output.png> [layer-path ...]
  psdcompose tui <file.psd>
`)
	os.Exit(1)
}

func main() {
	if len(os.Args) < 3 {
		usage()
	}

	subcmd := os.Args[1]
	psdFile := os.Args[2]

	switch subcmd {
	case "list":
		if err := runList(psdFile); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	case "compose":
		args := os.Args[3:]
		outFile := ""
		var layerPaths []string
		for i := 0; i < len(args); i++ {
			if args[i] == "-o" {
				if i+1 >= len(args) {
					fmt.Fprintf(os.Stderr, "error: -o requires an argument\n")
					os.Exit(1)
				}
				outFile = args[i+1]
				i++
			} else {
				layerPaths = append(layerPaths, args[i])
			}
		}
		if outFile == "" {
			fmt.Fprintf(os.Stderr, "error: -o <output.png> is required\n")
			os.Exit(1)
		}
		if err := runCompose(psdFile, outFile, layerPaths); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	case "tui":
		if err := runTUI(psdFile); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	default:
		usage()
	}
}

func runList(psdFile string) error {
	f, err := os.Open(psdFile)
	if err != nil {
		return err
	}
	defer f.Close()

	psdImg, _, err := psd.Decode(f, &psd.DecodeOptions{SkipMergedImage: true})
	if err != nil {
		return fmt.Errorf("decode PSD: %w", err)
	}

	printLayers(psdImg.Layer, "")
	return nil
}

func printLayers(layers []psd.Layer, prefix string) {
	for i := range layers {
		l := &layers[i]
		isLast := i == len(layers)-1
		connector := "├── "
		if isLast {
			connector = "└── "
		}
		fmt.Printf("%s%s%s\n", prefix, connector, stripPSDToolPrefix(l.Name))

		if l.Folder() {
			childPrefix := prefix + "│   "
			if isLast {
				childPrefix = prefix + "    "
			}
			printLayers(l.Layer, childPrefix)
		}
	}
}

func runCompose(psdFile, outFile string, layerPaths []string) error {
	f, err := os.Open(psdFile)
	if err != nil {
		return err
	}
	defer f.Close()

	psdImg, _, err := psd.Decode(f, &psd.DecodeOptions{SkipMergedImage: true})
	if err != nil {
		return fmt.Errorf("decode PSD: %w", err)
	}

	for _, p := range layerPaths {
		if !selectLayer(psdImg.Layer, strings.Split(p, "/"), 0) {
			return fmt.Errorf("layer path not found: %s", p)
		}
	}

	canvas := composeLayers(psdImg.Config.Rect, psdImg.Layer)

	return writePNG(outFile, canvas)
}

func setVisibility(l *psd.Layer, visible bool) {
	if visible {
		l.Flags &^= 1 << 1
	} else {
		l.Flags |= 1 << 1
	}
}

// selectLayer finds a layer by path segments and makes it visible,
// applying PSDTool-style prefix rules:
//   - `*` (radio): hide other `*`-prefixed siblings, show target
//   - `!` (force): always visible, no-op
//   - (none): just show the target, don't touch siblings
//
// Parent folders along the path are also made visible.
func selectLayer(layers []psd.Layer, segments []string, depth int) bool {
	if depth >= len(segments) {
		return false
	}
	for i := range layers {
		if stripPSDToolPrefix(layers[i].Name) != segments[depth] {
			continue
		}
		if depth == len(segments)-1 {
			prefix := getPSDToolPrefix(layers[i].Name)
			switch prefix {
			case prefixForce:
				// ! 付きは常に表示、何もしない
			case prefixRadio:
				// * 付き同士で排他選択
				for j := range layers {
					if getPSDToolPrefix(layers[j].Name) == prefixRadio {
						setVisibility(&layers[j], j == i)
					}
				}
			default:
				// プレフィックスなし → 対象を表示にするだけ
				setVisibility(&layers[i], true)
			}
			return true
		}
		if layers[i].Folder() {
			if selectLayer(layers[i].Layer, segments, depth+1) {
				setVisibility(&layers[i], true)
				return true
			}
		}
	}
	return false
}
