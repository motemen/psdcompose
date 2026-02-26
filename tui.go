package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/oov/psd"
)

const kittyImageID = 1

type composeDoneMsg struct {
	pngData []byte
}

type exportDoneMsg struct {
	path string
	err  error
}

type clearStatusMsg struct{}

type model struct {
	layers       []psd.Layer
	canvasRect   image.Rectangle
	tree         treeModel
	termW        int
	termH        int
	previewPNG []byte
	imageDirty bool // true when image needs to be (re-)transmitted
	baseName   string
	exportCount  int
	statusMsg    string
}

func runTUI(psdFile string) error {
	f, err := os.Open(psdFile)
	if err != nil {
		return err
	}
	defer f.Close()

	psdImg, _, err := psd.Decode(f, &psd.DecodeOptions{SkipMergedImage: true})
	if err != nil {
		return fmt.Errorf("decode PSD: %w", err)
	}

	roots := buildTree(psdImg.Layer, 0, nil)

	base := filepath.Base(psdFile)
	baseName := strings.TrimSuffix(base, filepath.Ext(base))

	m := model{
		layers:     psdImg.Layer,
		canvasRect: psdImg.Config.Rect,
		baseName:   baseName,
		tree: treeModel{
			roots:  roots,
			height: 17, // updated on WindowSizeMsg; 20 - border(2) - footer(1)
		},
	}
	m.tree.flatten()

	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err = p.Run()
	return err
}

func (m model) composeCmd() tea.Cmd {
	layers := m.layers
	canvasRect := m.canvasRect
	return func() tea.Msg {
		canvas := composeLayers(canvasRect, layers)
		var buf bytes.Buffer
		_ = png.Encode(&buf, canvas)
		return composeDoneMsg{pngData: buf.Bytes()}
	}
}

func (m model) exportCmd() tea.Cmd {
	layers := m.layers
	canvasRect := m.canvasRect
	path := fmt.Sprintf("%s_%03d.png", m.baseName, m.exportCount)
	return func() tea.Msg {
		canvas := composeLayers(canvasRect, layers)
		err := writePNG(path, canvas)
		return exportDoneMsg{path: path, err: err}
	}
}

func (m model) Init() tea.Cmd {
	return m.composeCmd()
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.imageDirty = false

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.termW = msg.Width
		m.termH = msg.Height
		m.tree.height = msg.Height - 3 // room for border(2) + footer(1)
		m.tree.ensureVisible()
		m.imageDirty = true
		return m, m.composeCmd()

	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "up", "k":
			m.tree.cursorUp()
		case "down", "j":
			m.tree.cursorDown()
		case "pgup":
			m.tree.pageUp()
		case "pgdown":
			m.tree.pageDown()
		case "enter", " ":
			m.tree.toggle()
			return m, m.composeCmd()
		case "left", "h":
			m.tree.collapse()
		case "right", "l":
			m.tree.expand()
		case "e":
			m.exportCount++
			m.statusMsg = "Exporting..."
			return m, m.exportCmd()
		case "ctrl+l":
			m.imageDirty = true
			return m, tea.ClearScreen
		}

	case exportDoneMsg:
		if msg.err != nil {
			m.statusMsg = fmt.Sprintf("Error: %v", msg.err)
		} else {
			m.statusMsg = fmt.Sprintf("Saved to %s", msg.path)
		}
		return m, tea.Tick(3*time.Second, func(time.Time) tea.Msg {
			return clearStatusMsg{}
		})

	case clearStatusMsg:
		m.statusMsg = ""

	case composeDoneMsg:
		m.previewPNG = msg.pngData
		m.imageDirty = true
	}

	return m, nil
}

// fitImageCells calculates display columns and rows for an image
// that fits within maxCols x maxRows while preserving aspect ratio.
// Terminal cells are roughly twice as tall as they are wide.
func fitImageCells(imgW, imgH, maxCols, maxRows int) (cols, rows int) {
	if imgW <= 0 || imgH <= 0 || maxCols <= 0 || maxRows <= 0 {
		return maxCols, maxRows
	}

	const cellAspect = 2.0 // cellHeight ≈ 2 * cellWidth in pixels
	ratio := float64(imgW) / float64(imgH) * cellAspect

	c := float64(maxCols)
	r := c / ratio
	if r > float64(maxRows) {
		r = float64(maxRows)
		c = r * ratio
	}

	cols = int(math.Round(c))
	rows = int(math.Round(r))
	cols = max(1, min(cols, maxCols))
	rows = max(1, min(rows, maxRows))
	return cols, rows
}

func (m model) View() string {
	if m.termW == 0 || m.termH == 0 {
		return "loading..."
	}

	// Layout: [tree (left)] [image (right)]
	leftWidth := m.termW * 2 / 5
	if leftWidth < 20 {
		leftWidth = 20
	}
	maxImgCols := m.termW - leftWidth
	imgCols, imgRows := fitImageCells(
		m.canvasRect.Dx(), m.canvasRect.Dy(),
		maxImgCols, m.termH,
	)

	// --- Left pane: layer tree + status + help ---
	contentWidth := leftWidth - 2 // border takes 2
	if contentWidth < 1 {
		contentWidth = 1
	}
	treeContent := m.tree.render(contentWidth)

	// Build footer (always exactly 1 line to keep layout stable)
	var footer string
	if m.statusMsg != "" {
		footer = m.statusMsg
	} else {
		footer = lipgloss.NewStyle().Faint(true).Render("j/k:移動 ←→:開閉 Space:切替 e:書出 q:終了")
	}
	treeWithFooter := treeContent + "\n" + footer

	treePane := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		Width(contentWidth).
		Height(m.termH - 2).
		Render(treeWithFooter)

	// --- Right pane: image placeholder text ---
	// Build placeholder line-by-line, each wrapped in foreground color
	// that encodes the Kitty image ID.
	fgSet := fmt.Sprintf("\033[38;5;%dm", kittyImageID)
	const fgReset = "\033[39m"

	imgLines := make([]string, imgRows)
	for r := 0; r < imgRows; r++ {
		imgLines[r] = fgSet + kittyPlaceholderLine(r, imgCols) + fgReset
	}
	// Pad to terminal height so JoinHorizontal aligns correctly
	for len(imgLines) < m.termH {
		imgLines = append(imgLines, "")
	}
	imgPane := strings.Join(imgLines, "\n")

	view := lipgloss.JoinHorizontal(lipgloss.Top, treePane, imgPane)

	// --- Image transmission (only when composite changed) ---
	// Prepend the escape sequence to the view.  It has zero visible
	// width so it doesn't affect layout; Bubble Tea's diff renderer
	// will see line 0 as "changed" and emit it.
	if m.imageDirty && len(m.previewPNG) > 0 {
		view = kittyDelete(kittyImageID) +
			kittyTransmit(m.previewPNG, kittyImageID, imgCols, imgRows) +
			view
	}

	return view
}
