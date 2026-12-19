package island

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultPosition(t *testing.T) {
	workArea := Rect{X: 0, Y: 38, Width: 1512, Height: 944}
	got := DefaultPosition(workArea, Width)
	want := Point{X: 586, Y: 38}
	if got != want {
		t.Fatalf("DefaultPosition() = %+v, want %+v", got, want)
	}
}

func TestResolveInitialPosition(t *testing.T) {
	primaryWork := Rect{X: 0, Y: 38, Width: 1512, Height: 944}
	primaryBounds := Rect{X: 0, Y: 0, Width: 1512, Height: 982}
	secondaryBounds := Rect{X: 1512, Y: 0, Width: 1920, Height: 1080}
	displays := []Rect{primaryBounds, secondaryBounds}

	t.Run("nil saved falls back to default", func(t *testing.T) {
		got := ResolveInitialPosition(nil, primaryWork, displays, Width, CompactHeight)
		want := Point{X: 586, Y: 38}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("saved on primary display is preserved", func(t *testing.T) {
		saved := &Point{X: 120, Y: 300}
		got := ResolveInitialPosition(saved, primaryWork, displays, Width, CompactHeight)
		if got != *saved {
			t.Fatalf("got %+v, want %+v", got, *saved)
		}
	})

	t.Run("saved on connected secondary monitor is preserved", func(t *testing.T) {
		saved := &Point{X: 2200, Y: 100}
		got := ResolveInitialPosition(saved, primaryWork, displays, Width, CompactHeight)
		if got != *saved {
			t.Fatalf("got %+v, want %+v", got, *saved)
		}
	})

	t.Run("saved on disconnected monitor falls back to default", func(t *testing.T) {
		saved := &Point{X: 2200, Y: 100}
		got := ResolveInitialPosition(saved, primaryWork, []Rect{primaryBounds}, Width, CompactHeight)
		want := Point{X: 586, Y: 38}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("barely clipping edge falls back to default", func(t *testing.T) {
		// Overlap width is 1512 - 1480 = 32 (< minOverlapW=40).
		saved := &Point{X: 1480, Y: 100}
		got := ResolveInitialPosition(saved, primaryWork, []Rect{primaryBounds}, Width, CompactHeight)
		want := Point{X: 586, Y: 38}
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})
}

func TestClampWidth(t *testing.T) {
	tests := []struct {
		in   int
		want int
	}{
		{in: 0, want: Width},
		{in: -10, want: Width},
		{in: 120, want: MinWidth},
		{in: 420, want: 420},
		{in: 1200, want: MaxWidth},
	}
	for _, tc := range tests {
		if got := ClampWidth(tc.in); got != tc.want {
			t.Errorf("ClampWidth(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestPositionStoreRoundTripAndClear(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "position.json")
	store := NewPositionStore(path)

	if p, ok := store.Load(); ok || p != nil {
		t.Fatalf("expected empty load, got %+v ok=%v", p, ok)
	}

	want := Placement{X: 412, Y: 95, Width: 480}
	if err := store.SavePlacement(want); err != nil {
		t.Fatal(err)
	}

	gotPl, ok := store.LoadPlacement()
	if !ok || gotPl == nil || *gotPl != want {
		t.Fatalf("LoadPlacement() = %+v ok=%v, want %+v", gotPl, ok, want)
	}

	got, ok := store.Load()
	if !ok || got == nil || got.X != want.X || got.Y != want.Y {
		t.Fatalf("Load() = %+v ok=%v, want (%d, %d)", got, ok, want.X, want.Y)
	}

	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	if p, ok := store.Load(); ok || p != nil {
		t.Fatalf("expected miss after Clear, got %+v ok=%v", p, ok)
	}
	if err := store.Clear(); err != nil {
		t.Fatalf("second Clear should not error: %v", err)
	}

	if err := os.WriteFile(path, []byte("{corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if p, ok := store.Load(); ok || p != nil {
		t.Fatalf("corrupt JSON should return nil, false; got %+v ok=%v", p, ok)
	}
}
