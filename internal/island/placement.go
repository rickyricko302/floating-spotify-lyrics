package island

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const (
	Width          = 340
	MinWidth       = 240
	MaxWidth       = 800
	CompactHeight  = 78
	ExpandedHeight = 108
	TopMargin           = 0
	CornerRadius        = 16
	WindowsCornerRadius = 8

	minOverlapW = 40
	minOverlapH = 24
)

// Rect represents a screen rectangle in DIP coordinates.
type Rect struct {
	X, Y, Width, Height int
}

// Point represents an (x, y) window coordinate in DIPs.
type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Placement represents the persisted Island position and horizontal width.
type Placement struct {
	X     int `json:"x"`
	Y     int `json:"y"`
	Width int `json:"width,omitempty"`
}

// ClampWidth constrains w to [MinWidth, MaxWidth], defaulting to Width when w <= 0.
func ClampWidth(w int) int {
	if w <= 0 {
		return Width
	}
	if w < MinWidth {
		return MinWidth
	}
	if w > MaxWidth {
		return MaxWidth
	}
	return w
}

// DefaultPosition returns the top-center position just below the primary display's menu bar.
func DefaultPosition(primaryWorkArea Rect, width int) Point {
	return Point{
		X: primaryWorkArea.X + (primaryWorkArea.Width-width)/2,
		Y: primaryWorkArea.Y + TopMargin,
	}
}

// IsVisibleOnDisplays reports whether the Island at pos has sufficient overlap with any connected display.
func IsVisibleOnDisplays(pos Point, width, height int, displays []Rect) bool {
	for _, d := range displays {
		overlapW := min(pos.X+width, d.X+d.Width) - max(pos.X, d.X)
		overlapH := min(pos.Y+height, d.Y+d.Height) - max(pos.Y, d.Y)
		if overlapW >= minOverlapW && overlapH >= minOverlapH {
			return true
		}
	}
	return false
}

// ResolveInitialPosition returns saved if visible on a connected display, otherwise DefaultPosition.
func ResolveInitialPosition(saved *Point, primaryWorkArea Rect, displayBounds []Rect, width, height int) Point {
	if saved != nil && IsVisibleOnDisplays(*saved, width, height, displayBounds) {
		return *saved
	}
	return DefaultPosition(primaryWorkArea, width)
}

// PositionStore persists the dragged (x, y) position and resized width of the Island to disk.
type PositionStore struct {
	path string
}

// DefaultPositionPath returns the per-user config path for storing Island position.
func DefaultPositionPath() string {
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		return filepath.Join(cfgDir, "floating-spotify-lyrics", "position.json")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Application Support", "floating-spotify-lyrics", "position.json")
}

// NewPositionStore creates a PositionStore backed by path.
func NewPositionStore(path string) *PositionStore {
	return &PositionStore{path: path}
}

// Load reads the persisted Point from disk, returning (nil, false) if missing or invalid.
func (s *PositionStore) Load() (*Point, bool) {
	pl, ok := s.LoadPlacement()
	if !ok {
		return nil, false
	}
	return &Point{X: pl.X, Y: pl.Y}, true
}

// LoadPlacement reads the persisted Placement (position and optional width) from disk.
func (s *PositionStore) LoadPlacement() (*Placement, bool) {
	if s == nil || s.path == "" {
		return nil, false
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return nil, false
	}
	var pl Placement
	if err := json.Unmarshal(data, &pl); err != nil {
		return nil, false
	}
	return &pl, true
}

// Save atomically writes p to disk.
func (s *PositionStore) Save(p Point) error {
	return s.SavePlacement(Placement{X: p.X, Y: p.Y})
}

// SavePlacement atomically writes pl to disk.
func (s *PositionStore) SavePlacement(pl Placement) error {
	if s == nil || s.path == "" {
		return nil
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	data, err := json.Marshal(pl)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".tmp-pos-*.json")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// Clear removes the persisted position file, ignoring missing-file errors.
func (s *PositionStore) Clear() error {
	if s == nil || s.path == "" {
		return nil
	}
	err := os.Remove(s.path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
