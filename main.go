package main

import (
	"flag"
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

func main() {
	fs := flag.NewFlagSet("psdcompose", flag.ExitOnError)
	var layersMode string
	var writeFile string
	fs.StringVar(&layersMode, "layers", "", "list layers (tree or list)")
	fs.StringVar(&writeFile, "write", "", "output PNG file")
	fs.StringVar(&writeFile, "w", "", "output PNG file (shorthand)")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage:\n")
		fmt.Fprintf(os.Stderr, "  psdcompose <file.psd>                              (TUI mode)\n")
		fmt.Fprintf(os.Stderr, "  psdcompose <file.psd> -layers[=tree|list]          (default: tree)\n")
		fmt.Fprintf(os.Stderr, "  psdcompose <file.psd> -write <output.png> [layer-path ...]\n")
		fmt.Fprintf(os.Stderr, "  psdcompose <file.psd> -w <output.png> [layer-path ...]\n")
	}

	if len(os.Args) < 2 {
		fs.Usage()
		os.Exit(1)
	}

	psdFile := os.Args[1]

	// -layers without value defaults to "tree"
	args := make([]string, 0, len(os.Args[2:]))
	for _, arg := range os.Args[2:] {
		if arg == "-layers" || arg == "--layers" {
			args = append(args, "-layers=tree")
		} else {
			args = append(args, arg)
		}
	}

	if err := fs.Parse(args); err != nil {
		os.Exit(1)
	}

	var err error
	switch {
	case layersMode != "":
		err = runList(psdFile, layersMode)
	case writeFile != "":
		err = runCompose(psdFile, writeFile, fs.Args())
	default:
		err = runTUI(psdFile)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func runList(psdFile string, mode string) error {
	f, err := os.Open(psdFile)
	if err != nil {
		return err
	}
	defer f.Close()

	psdImg, _, err := psd.Decode(f, &psd.DecodeOptions{SkipMergedImage: true})
	if err != nil {
		return fmt.Errorf("decode PSD: %w", err)
	}

	switch mode {
	case "tree":
		printLayersTree(psdImg.Layer, "")
	case "list":
		printLayersList(psdImg.Layer, "")
	default:
		return fmt.Errorf("unknown layers mode: %s (use tree or list)", mode)
	}
	return nil
}

func printLayersTree(layers []psd.Layer, prefix string) {
	for i := len(layers) - 1; i >= 0; i-- {
		l := &layers[i]
		isLast := i == 0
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
			printLayersTree(l.Layer, childPrefix)
		}
	}
}

func printLayersList(layers []psd.Layer, pathPrefix string) {
	for i := len(layers) - 1; i >= 0; i-- {
		l := &layers[i]
		name := stripPSDToolPrefix(l.Name)
		path := pathPrefix + name
		if l.Folder() {
			printLayersList(l.Layer, path+"/")
		} else {
			fmt.Println(path)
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
