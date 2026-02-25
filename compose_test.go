package main

import (
	"image"
	"image/color"
	"testing"

	"github.com/oov/psd"
)

// stubImage implements image.Image with a solid color.
type stubImage struct {
	rect image.Rectangle
	c    color.NRGBA
}

func (s *stubImage) ColorModel() color.Model   { return color.NRGBAModel }
func (s *stubImage) Bounds() image.Rectangle    { return s.rect }
func (s *stubImage) At(x, y int) color.Color    { return s.c }

func makeLayer(name string, rect image.Rectangle, c color.NRGBA, opacity uint8, visible bool) psd.Layer {
	flags := uint8(0)
	if !visible {
		flags = 1 << 1
	}
	return psd.Layer{
		Name:    name,
		Rect:    rect,
		Opacity: opacity,
		Flags:   flags,
		Picker:  &stubImage{rect: rect, c: c},
	}
}

func TestComposeLayers_SingleOpaqueLayer(t *testing.T) {
	canvas := image.Rect(0, 0, 10, 10)
	layers := []psd.Layer{
		makeLayer("red", image.Rect(0, 0, 10, 10), color.NRGBA{R: 255, A: 255}, 255, true),
	}

	result := composeLayers(canvas, layers)

	got := result.NRGBAAt(5, 5)
	want := color.NRGBA{R: 255, A: 255}
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestComposeLayers_HiddenLayerIgnored(t *testing.T) {
	canvas := image.Rect(0, 0, 10, 10)
	layers := []psd.Layer{
		makeLayer("hidden", image.Rect(0, 0, 10, 10), color.NRGBA{R: 255, A: 255}, 255, false),
	}

	result := composeLayers(canvas, layers)

	got := result.NRGBAAt(5, 5)
	want := color.NRGBA{}
	if got != want {
		t.Errorf("got %v, want %v (should be transparent)", got, want)
	}
}

func TestComposeLayers_OpacityApplied(t *testing.T) {
	canvas := image.Rect(0, 0, 10, 10)
	layers := []psd.Layer{
		makeLayer("semi", image.Rect(0, 0, 10, 10), color.NRGBA{R: 255, G: 0, B: 0, A: 255}, 128, true),
	}

	result := composeLayers(canvas, layers)

	got := result.NRGBAAt(5, 5)
	// opacity 128/255 * alpha 255 ≈ 128
	if got.A < 126 || got.A > 130 {
		t.Errorf("expected alpha ~128, got %d", got.A)
	}
	if got.R != 255 {
		t.Errorf("expected R=255, got %d", got.R)
	}
}

func TestComposeLayers_TwoLayersOverlap(t *testing.T) {
	canvas := image.Rect(0, 0, 10, 10)
	layers := []psd.Layer{
		makeLayer("blue", image.Rect(0, 0, 10, 10), color.NRGBA{B: 255, A: 255}, 255, true),
		makeLayer("red", image.Rect(0, 0, 10, 10), color.NRGBA{R: 255, A: 255}, 255, true),
	}

	result := composeLayers(canvas, layers)

	got := result.NRGBAAt(5, 5)
	// Red on top of blue with both fully opaque => red
	want := color.NRGBA{R: 255, A: 255}
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestComposeLayers_PartialOverlap(t *testing.T) {
	canvas := image.Rect(0, 0, 20, 10)
	layers := []psd.Layer{
		makeLayer("left", image.Rect(0, 0, 10, 10), color.NRGBA{R: 255, A: 255}, 255, true),
		makeLayer("right", image.Rect(10, 0, 20, 10), color.NRGBA{B: 255, A: 255}, 255, true),
	}

	result := composeLayers(canvas, layers)

	gotLeft := result.NRGBAAt(5, 5)
	wantLeft := color.NRGBA{R: 255, A: 255}
	if gotLeft != wantLeft {
		t.Errorf("left: got %v, want %v", gotLeft, wantLeft)
	}

	gotRight := result.NRGBAAt(15, 5)
	wantRight := color.NRGBA{B: 255, A: 255}
	if gotRight != wantRight {
		t.Errorf("right: got %v, want %v", gotRight, wantRight)
	}
}

func makeFolder(name string, visible bool, children ...psd.Layer) psd.Layer {
	flags := uint8(0)
	if !visible {
		flags = 1 << 1
	}
	l := psd.Layer{
		Name:  name,
		Flags: flags,
		Layer: children,
	}
	l.SectionDividerSetting.Type = 1 // open folder
	return l
}

func TestSelectLayer_RadioExclusiveSibling(t *testing.T) {
	// * 付きレイヤー同士は排他選択
	layers := []psd.Layer{
		makeFolder("目", true,
			makeLayer("*笑顔", image.Rect(0, 0, 10, 10), color.NRGBA{}, 255, true),
			makeLayer("*怒り", image.Rect(0, 0, 10, 10), color.NRGBA{}, 255, false),
		),
	}

	found := selectLayer(layers, []string{"目", "怒り"}, 0)
	if !found {
		t.Fatal("selectLayer should find 目/怒り")
	}
	if !layers[0].Layer[1].Visible() {
		t.Error("*怒り should be visible")
	}
	if layers[0].Layer[0].Visible() {
		t.Error("*笑顔 should be hidden (exclusive among * siblings)")
	}
	if !layers[0].Visible() {
		t.Error("目 folder should be visible")
	}
}

func TestSelectLayer_NoPrefixDoesNotHideSiblings(t *testing.T) {
	// プレフィックスなしは対象を表示にするだけ、兄弟に影響しない
	layers := []psd.Layer{
		makeFolder("目", true,
			makeLayer("笑顔", image.Rect(0, 0, 10, 10), color.NRGBA{}, 255, true),
			makeLayer("怒り", image.Rect(0, 0, 10, 10), color.NRGBA{}, 255, false),
		),
	}

	found := selectLayer(layers, []string{"目", "怒り"}, 0)
	if !found {
		t.Fatal("selectLayer should find 目/怒り")
	}
	if !layers[0].Layer[1].Visible() {
		t.Error("怒り should be visible")
	}
	// プレフィックスなしなので笑顔はそのまま表示
	if !layers[0].Layer[0].Visible() {
		t.Error("笑顔 should remain visible (no prefix, no exclusive)")
	}
}

func TestSelectLayer_ForcePrefix(t *testing.T) {
	// ! 付きレイヤーは常に表示、selectLayerしても何もしない
	layers := []psd.Layer{
		makeFolder("目", true,
			makeLayer("*笑顔", image.Rect(0, 0, 10, 10), color.NRGBA{}, 255, true),
			makeLayer("!常時表示", image.Rect(0, 0, 10, 10), color.NRGBA{}, 255, true),
			makeLayer("*怒り", image.Rect(0, 0, 10, 10), color.NRGBA{}, 255, false),
		),
	}

	// * 付きを選択しても ! 付きは表示のまま
	selectLayer(layers, []string{"目", "怒り"}, 0)
	if !layers[0].Layer[1].Visible() {
		t.Error("!常時表示 should remain visible")
	}
	if !layers[0].Layer[2].Visible() {
		t.Error("*怒り should be visible")
	}
	if layers[0].Layer[0].Visible() {
		t.Error("*笑顔 should be hidden")
	}
}

func TestSelectLayer_PreservesOtherGroups(t *testing.T) {
	layers := []psd.Layer{
		makeFolder("目", true,
			makeLayer("*笑顔", image.Rect(0, 0, 10, 10), color.NRGBA{}, 255, true),
			makeLayer("*怒り", image.Rect(0, 0, 10, 10), color.NRGBA{}, 255, false),
		),
		makeLayer("背景", image.Rect(0, 0, 10, 10), color.NRGBA{}, 255, true),
	}

	selectLayer(layers, []string{"目", "怒り"}, 0)

	if !layers[1].Visible() {
		t.Error("背景 should remain visible")
	}
}

func TestSelectLayer_StripsPrefix(t *testing.T) {
	layers := []psd.Layer{
		makeFolder("*目", true,
			makeLayer("*笑顔", image.Rect(0, 0, 10, 10), color.NRGBA{}, 255, true),
			makeLayer("*怒り", image.Rect(0, 0, 10, 10), color.NRGBA{}, 255, false),
		),
		makeLayer("!背景", image.Rect(0, 0, 10, 10), color.NRGBA{}, 255, true),
	}

	found := selectLayer(layers, []string{"目", "怒り"}, 0)
	if !found {
		t.Fatal("selectLayer should find *目/怒り via 目/怒り")
	}
	if !layers[0].Layer[1].Visible() {
		t.Error("*怒り should be visible")
	}
	if layers[0].Layer[0].Visible() {
		t.Error("*笑顔 should be hidden")
	}
}

func TestGetPSDToolPrefix(t *testing.T) {
	tests := []struct {
		input string
		want  psdToolPrefix
	}{
		{"*目", prefixRadio},
		{"!背景", prefixForce},
		{"笑顔", prefixNone},
	}
	for _, tt := range tests {
		got := getPSDToolPrefix(tt.input)
		if got != tt.want {
			t.Errorf("getPSDToolPrefix(%q) = %d, want %d", tt.input, got, tt.want)
		}
	}
}

func TestStripPSDToolPrefix(t *testing.T) {
	tests := []struct {
		input, want string
	}{
		{"*目", "目"},
		{"!背景", "背景"},
		{"笑顔", "笑顔"},
		{"**強調", "強調"},
		{"!*混合", "混合"},
	}
	for _, tt := range tests {
		got := stripPSDToolPrefix(tt.input)
		if got != tt.want {
			t.Errorf("stripPSDToolPrefix(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}
