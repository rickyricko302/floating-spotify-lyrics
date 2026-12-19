package main

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"floating-spotify-lyrics/internal/island"
	"floating-spotify-lyrics/internal/spotify"
)

func TestIconsSupported(t *testing.T) {
	icons := map[string]*ui.SVG{
		"chevronDown": chevronDownIcon,
		"chevronUp":   chevronUpIcon,
		"prev":        prevIcon,
		"next":        nextIcon,
		"play":        playIcon,
		"pause":       pauseIcon,
	}
	for name, svg := range icons {
		if svg == nil {
			t.Fatalf("%s icon is nil", name)
		}
		if unsup := svg.Unsupported(); len(unsup) > 0 {
			t.Fatalf("%s icon has unsupported SVG features: %v", name, unsup)
		}
	}
}

func TestTrayIconEmbedded(t *testing.T) {
	if len(trayIcon) == 0 {
		t.Fatal("trayIcon is empty")
	}
}

func TestUnavailablePrompt(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		wantMeta  string
		wantLyric string
		wantNext  string
	}{
		{
			name:      "not running",
			err:       fmt.Errorf("wrapped: %w", spotify.ErrNotRunning),
			wantMeta:  "Waiting for Spotify",
			wantLyric: "Play a song to see lyrics",
			wantNext:  "",
		},
		{
			name:      "permission denied",
			err:       fmt.Errorf("wrapped: %w", spotify.ErrPermissionDenied),
			wantMeta:  "Spotify unavailable",
			wantLyric: "Allow Automation access",
			wantNext:  "System Settings → Privacy → Automation",
		},
		{
			name:      "generic error",
			err:       errors.New("unexpected failure"),
			wantMeta:  "Spotify unavailable",
			wantLyric: "Unable to read Spotify playback",
			wantNext:  "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			meta, lyric, next := unavailablePrompt(tc.err)
			if meta != tc.wantMeta || lyric != tc.wantLyric || next != tc.wantNext {
				t.Fatalf("unavailablePrompt(%v) = (%q, %q, %q), want (%q, %q, %q)",
					tc.err, meta, lyric, next, tc.wantMeta, tc.wantLyric, tc.wantNext)
			}
		})
	}
}

func TestShouldDisableFocus(t *testing.T) {
	if shouldDisableFocus("darwin") {
		t.Fatal("shouldDisableFocus(\"darwin\") = true, want false so macOS keeps native resize cursors")
	}
	if !shouldDisableFocus("windows") {
		t.Fatal("shouldDisableFocus(\"windows\") = false, want true")
	}
}

func TestIslandCornerRadius(t *testing.T) {
	if got := islandCornerRadius("darwin"); got != 16 {
		t.Fatalf("islandCornerRadius(\"darwin\") = %d, want 16", got)
	}
	if got := islandCornerRadius("windows"); got != 8 {
		t.Fatalf("islandCornerRadius(\"windows\") = %d, want 8", got)
	}
}

func renderIslandSample(showControls bool) *image.RGBA {
	state := newState()
	state.posStore = nil
	state.startPoll = nil
	state.meta.Set("Midnight Drive · Neon Coast")
	state.lyric.Set("Chasing the skyline under neon lights")
	state.next.Set("Every quiet mile feels like home tonight")
	state.playing.Set(true)
	state.showControls.Set(showControls)

	height := float32(island.CompactHeight)
	if showControls {
		height = float32(island.ExpandedHeight)
	}
	tt := ui.NewTester(state.view, float32(island.Width), height)
	tt.SetScale(2)
	return tt.Image()
}

func roundedRectSignedDist(px, py, x0, y0, x1, y1, r float64) float64 {
	cx := (x0 + x1) * 0.5
	cy := (y0 + y1) * 0.5
	hx := (x1-x0)*0.5 - r
	hy := (y1-y0)*0.5 - r
	dx := math.Abs(px-cx) - hx
	dy := math.Abs(py-cy) - hy
	ox := math.Max(dx, 0)
	oy := math.Max(dy, 0)
	return math.Hypot(ox, oy) + math.Min(math.Max(dx, dy), 0) - r
}

func smoothstep(edge0, edge1, x float64) float64 {
	t := math.Max(0, math.Min(1, (x-edge0)/(edge1-edge0)))
	return t * t * (3 - 2*t)
}

func frameIslandScreenshot(src *image.RGBA) *image.NRGBA {
	const (
		canvasW = 840
		canvasH = 320
		outerR  = 32.0
		islandR = 32.0 // 16 px at 2x Retina
	)

	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	ox := (canvasW - sw) / 2
	oy := (canvasH - sh) / 2

	dst := image.NewNRGBA(image.Rect(0, 0, canvasW, canvasH))
	for y := 0; y < canvasH; y++ {
		fy := float64(y) + 0.5
		gy := fy / float64(canvasH)
		for x := 0; x < canvasW; x++ {
			fx := float64(x) + 0.5
			gx := fx / float64(canvasW)

			// Outer rounded-rect clip alpha
			outerSD := roundedRectSignedDist(fx, fy, 0, 0, canvasW, canvasH, outerR)
			outerA := 1.0 - smoothstep(-0.75, 0.75, outerSD)
			if outerA <= 0 {
				continue
			}

			// Deep slate diagonal gradient (#121722 -> #1B2332)
			grad := 0.55*gy + 0.45*gx
			r := 0x12 + (0x1B-0x12)*grad
			g := 0x17 + (0x23-0x17)*grad
			b := 0x22 + (0x32-0x22)*grad

			// Subtle Spotify-green ambient glow (#1ED760)
			distGlow := math.Hypot((fx-float64(canvasW)*0.28)/340.0, (fy-float64(canvasH)*0.20)/180.0)
			glow := math.Exp(-distGlow*distGlow*1.6) * 0.13
			r = r*(1-glow) + 0x1E*glow
			g = g*(1-glow) + 0xD7*glow
			b = b*(1-glow) + 0x60*glow

			// Secondary cool rim light at bottom-right
			distGlow2 := math.Hypot((fx-float64(canvasW)*0.78)/360.0, (fy-float64(canvasH)*0.85)/200.0)
			glow2 := math.Exp(-distGlow2*distGlow2*1.8) * 0.08
			r = r*(1-glow2) + 0x60*glow2
			g = g*(1-glow2) + 0x90*glow2
			b = b*(1-glow2) + 0xFF*glow2

			// Soft Gaussian-like drop shadow beneath the Island
			shSD := roundedRectSignedDist(fx, fy, float64(ox), float64(oy+12), float64(ox+sw), float64(oy+sh+12), islandR)
			d1 := math.Max(shSD, 0)
			shA := math.Exp(-(d1*d1)/(2*22.0*22.0)) * 0.55
			// Tighter soft ambient shadow right around the pill
			ctSD := roundedRectSignedDist(fx, fy, float64(ox), float64(oy+3), float64(ox+sw), float64(oy+sh+3), islandR)
			d2 := math.Max(ctSD, 0)
			ctA := math.Exp(-(d2*d2)/(2*8.0*8.0)) * 0.35
			shadow := 1.0 - (1.0-shA)*(1.0-ctA)
			r *= 1 - shadow
			g *= 1 - shadow
			b *= 1 - shadow

			// Composite 2x Island render (premultiplied RGBA from ui.Tester.Image())
			sx, sy := x-ox, y-oy
			if sx >= 0 && sx < sw && sy >= 0 && sy < sh {
				p := src.RGBAAt(src.Bounds().Min.X+sx, src.Bounds().Min.Y+sy)
				pa := float64(p.A) / 255.0
				if pa > 0 {
					r = float64(p.R) + r*(1-pa)
					g = float64(p.G) + g*(1-pa)
					b = float64(p.B) + b*(1-pa)
				}
			}

			// Subtle 1px inner border on outer presentation frame: rgba(255,255,255,0.08)
			if outerSD >= -1.5 && outerSD <= 0.5 {
				borderA := 0.08 * (1.0 - smoothstep(0, 1.0, math.Abs(outerSD+0.5)))
				r = r*(1-borderA) + 255.0*borderA
				g = g*(1-borderA) + 255.0*borderA
				b = b*(1-borderA) + 255.0*borderA
			}

			clamp := func(v float64) uint8 {
				if v < 0 {
					return 0
				}
				if v > 255 {
					return 255
				}
				return uint8(math.Round(v))
			}
			dst.SetNRGBA(x, y, color.NRGBA{
				R: clamp(r),
				G: clamp(g),
				B: clamp(b),
				A: clamp(outerA * 255.0),
			})
		}
	}
	return dst
}

func savePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
}

func TestIslandViewRendersAndScreenshots(t *testing.T) {
	cases := []struct {
		name         string
		showControls bool
		outPath      string
	}{
		{name: "compact", showControls: false, outPath: filepath.Join("..", "..", "assets", "island-compact.png")},
		{name: "controls", showControls: true, outPath: filepath.Join("..", "..", "assets", "island-controls.png")},
	}

	writeFiles := os.Getenv("UPDATE_SCREENSHOTS") == "1"
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			img := renderIslandSample(tc.showControls)
			b := img.Bounds()
			if b.Dx() <= 0 || b.Dy() <= 0 {
				t.Fatalf("rendered empty image bounds %v", b)
			}
			nonTransparent := false
			for y := b.Min.Y; y < b.Max.Y && !nonTransparent; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					if img.RGBAAt(x, y).A > 0 {
						nonTransparent = true
						break
					}
				}
			}
			if !nonTransparent {
				t.Fatal("rendered image is completely transparent")
			}
			if writeFiles {
				framed := frameIslandScreenshot(img)
				savePNG(t, tc.outPath, framed)
			}
		})
	}
}
