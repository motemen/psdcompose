package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/oov/psd"
)

type treeNode struct {
	layer     *psd.Layer
	children  []*treeNode
	depth     int
	parent    *treeNode
	collapsed bool // only meaningful for folders
}

type treeModel struct {
	roots    []*treeNode
	flatList []*treeNode // DFS order flattened list
	cursor   int
	offset   int // scroll offset
	height   int // visible row count
}

// buildTree constructs treeNode tree from psd.Layer tree.
func buildTree(layers []psd.Layer, depth int, parent *treeNode) []*treeNode {
	nodes := make([]*treeNode, 0, len(layers))
	for i := range layers {
		l := &layers[i]
		node := &treeNode{
			layer:  l,
			depth:  depth,
			parent: parent,
		}
		if l.Folder() {
			node.children = buildTree(l.Layer, depth+1, node)
		}
		nodes = append(nodes, node)
	}
	return nodes
}

// flatten rebuilds flatList in DFS order, respecting collapsed state.
func (tm *treeModel) flatten() {
	tm.flatList = tm.flatList[:0]
	var walk func(nodes []*treeNode)
	walk = func(nodes []*treeNode) {
		for i := len(nodes) - 1; i >= 0; i-- {
			n := nodes[i]
			tm.flatList = append(tm.flatList, n)
			if n.layer.Folder() && !n.collapsed {
				walk(n.children)
			}
		}
	}
	walk(tm.roots)

	// Clamp cursor after flatten (list may have shrunk)
	if tm.cursor >= len(tm.flatList) {
		tm.cursor = len(tm.flatList) - 1
	}
	if tm.cursor < 0 {
		tm.cursor = 0
	}
}

func (tm *treeModel) cursorUp() {
	if tm.cursor > 0 {
		tm.cursor--
	}
	tm.ensureVisible()
}

func (tm *treeModel) cursorDown() {
	if tm.cursor < len(tm.flatList)-1 {
		tm.cursor++
	}
	tm.ensureVisible()
}

func (tm *treeModel) pageUp() {
	tm.cursor -= tm.height
	if tm.cursor < 0 {
		tm.cursor = 0
	}
	tm.ensureVisible()
}

func (tm *treeModel) pageDown() {
	tm.cursor += tm.height
	if tm.cursor >= len(tm.flatList) {
		tm.cursor = len(tm.flatList) - 1
	}
	tm.ensureVisible()
}

func (tm *treeModel) ensureVisible() {
	if tm.cursor < tm.offset {
		tm.offset = tm.cursor
	}
	if tm.cursor >= tm.offset+tm.height {
		tm.offset = tm.cursor - tm.height + 1
	}
}

// expand expands the folder at cursor, or does nothing for leaves.
func (tm *treeModel) expand() {
	if len(tm.flatList) == 0 {
		return
	}
	node := tm.flatList[tm.cursor]
	if node.layer.Folder() && node.collapsed {
		node.collapsed = false
		tm.flatten()
	}
}

// collapse collapses the folder at cursor.
// If cursor is on a leaf or already-collapsed folder, jump to parent and collapse it.
func (tm *treeModel) collapse() {
	if len(tm.flatList) == 0 {
		return
	}
	node := tm.flatList[tm.cursor]

	if node.layer.Folder() && !node.collapsed {
		node.collapsed = true
		tm.flatten()
		return
	}

	// Go to parent and collapse it
	if node.parent != nil {
		node.parent.collapsed = true
		tm.flatten()
		// Move cursor to the parent
		for i, n := range tm.flatList {
			if n == node.parent {
				tm.cursor = i
				break
			}
		}
		tm.ensureVisible()
	}
}

// toggle changes visibility of the layer at cursor position.
// Applies PSDTool prefix rules:
//   - `!` (force): no-op, always visible
//   - `*` (radio): exclusive switch among `*`-prefixed siblings only
//   - (none): simple visibility flip, no effect on siblings
func (tm *treeModel) toggle() {
	if len(tm.flatList) == 0 {
		return
	}
	node := tm.flatList[tm.cursor]
	prefix := getPSDToolPrefix(node.layer.Name)

	switch prefix {
	case prefixForce:
		// ! 付きは常に表示、toggle無視
		return
	case prefixRadio:
		// * 付き同士で排他切り替え
		var siblings []*treeNode
		if node.parent != nil {
			siblings = node.parent.children
		} else {
			siblings = tm.roots
		}
		for _, sibling := range siblings {
			if getPSDToolPrefix(sibling.layer.Name) == prefixRadio {
				setVisibility(sibling.layer, sibling == node)
			}
		}
		// Ensure parent chain is visible
		for p := node.parent; p != nil; p = p.parent {
			setVisibility(p.layer, true)
		}
	default:
		// プレフィックスなし → 単純にvisibility flip
		setVisibility(node.layer, !node.layer.Visible())
		// If turning on, ensure parent chain is visible
		if node.layer.Visible() {
			for p := node.parent; p != nil; p = p.parent {
				setVisibility(p.layer, true)
			}
		}
	}
}

var (
	cursorStyle = lipgloss.NewStyle().Bold(true).Reverse(true)
	hiddenStyle = lipgloss.NewStyle().Faint(true)
)

// render draws the tree for the given width.
func (tm *treeModel) render(width int) string {
	if len(tm.flatList) == 0 {
		return "(no layers)"
	}

	var sb strings.Builder
	end := tm.offset + tm.height
	if end > len(tm.flatList) {
		end = len(tm.flatList)
	}

	for i := tm.offset; i < end; i++ {
		node := tm.flatList[i]
		isCursor := i == tm.cursor

		prefix := getPSDToolPrefix(node.layer.Name)

		// Indicator (prefix-dependent): compact single-char
		var indicator string
		switch prefix {
		case prefixForce:
			indicator = "  "
		case prefixRadio:
			if node.layer.Visible() {
				indicator = "● "
			} else {
				indicator = "○ "
			}
		default:
			if node.layer.Visible() {
				indicator = "■ "
			} else {
				indicator = "□ "
			}
		}

		// Fold indicator for folders
		fold := ""
		if node.layer.Folder() {
			if node.collapsed {
				fold = "▶ "
			} else {
				fold = "▼ "
			}
		}

		// Indent: 4-space per depth level so parent's fold and child's indicator don't overlap.
		indent := strings.Repeat("    ", node.depth)

		// Layer name
		name := stripPSDToolPrefix(node.layer.Name)
		if node.layer.Folder() {
			name += "/"
		}

		// Order: indent, fold, indicator, name
		// Folders: "    ▼ ● name/"  — fold before indicator so indicators align vertically
		// Leaves:  "      ● name"  — extra 2 spaces in place of fold to keep alignment
		if !node.layer.Folder() {
			indent += "  "
		}
		line := fmt.Sprintf("%s%s%s%s", indent, fold, indicator, name)

		// Truncate to width (rune-aware would be better but ok for now)
		runes := []rune(line)
		if len(runes) > width {
			runes = runes[:width]
		}
		line = string(runes)
		// Pad to width for consistent highlighting
		pad := width - len([]rune(line))
		if pad > 0 {
			line += strings.Repeat(" ", pad)
		}

		if isCursor {
			line = cursorStyle.Render(line)
		} else if !node.layer.Visible() {
			line = hiddenStyle.Render(line)
		}

		sb.WriteString(line)
		if i < end-1 {
			sb.WriteByte('\n')
		}
	}

	return sb.String()
}
