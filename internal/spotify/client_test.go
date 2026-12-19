package spotify

import (
	"math"
	"testing"
	"time"
)

func TestTrackDurationSeconds(t *testing.T) {
	tests := []struct {
		name     string
		duration int64
		want     int
	}{
		{name: "zero", duration: 0, want: 0},
		{name: "negative", duration: -500, want: 0},
		{name: "round down", duration: 233400, want: 233},
		{name: "round up", duration: 233600, want: 234},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tr := Track{Duration: tc.duration}
			if got := tr.DurationSeconds(); got != tc.want {
				t.Fatalf("DurationSeconds() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestIsSpotifyAppUserModelID(t *testing.T) {
	tests := []struct {
		id   string
		want bool
	}{
		{id: "Spotify.exe", want: true},
		{id: "spotify.exe", want: true},
		{id: "SpotifyAB.SpotifyMusic_zpdnekdrzrea0!Spotify", want: true},
		{id: `C:\Users\alice\AppData\Roaming\Spotify\Spotify.exe`, want: true},
		{id: "chrome.exe", want: false},
		{id: "msedge.exe", want: false},
		{id: "spotify-wrapper.exe", want: false},
		{id: "", want: false},
	}

	for _, tc := range tests {
		if got := IsSpotifyAppUserModelID(tc.id); got != tc.want {
			t.Errorf("IsSpotifyAppUserModelID(%q) = %v, want %v", tc.id, got, tc.want)
		}
	}
}

func TestSMTCPlaybackState(t *testing.T) {
	tests := []struct {
		status     int32
		wantState  string
		wantActive bool
	}{
		{status: 0, wantState: "", wantActive: false},
		{status: 3, wantState: "", wantActive: false},
		{status: 4, wantState: "playing", wantActive: true},
		{status: 5, wantState: "paused", wantActive: true},
		{status: 1, wantState: "paused", wantActive: true},
		{status: 2, wantState: "paused", wantActive: true},
	}

	for _, tc := range tests {
		state, active := SMTCPlaybackState(tc.status)
		if state != tc.wantState || active != tc.wantActive {
			t.Errorf("SMTCPlaybackState(%d) = (%q, %v), want (%q, %v)", tc.status, state, active, tc.wantState, tc.wantActive)
		}
	}
}

func TestInterpolatePosition(t *testing.T) {
	base := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name        string
		pos         time.Duration
		dur         time.Duration
		lastUpdated time.Time
		now         time.Time
		playing     bool
		want        float64
	}{
		{
			name:        "playing extrapolates from lastUpdated",
			pos:         10 * time.Second,
			dur:         180 * time.Second,
			lastUpdated: base,
			now:         base.Add(2500 * time.Millisecond),
			playing:     true,
			want:        12.5,
		},
		{
			name:        "playing clamps to duration",
			pos:         179 * time.Second,
			dur:         180 * time.Second,
			lastUpdated: base,
			now:         base.Add(5 * time.Second),
			playing:     true,
			want:        180.0,
		},
		{
			name:        "paused does not extrapolate",
			pos:         10 * time.Second,
			dur:         180 * time.Second,
			lastUpdated: base,
			now:         base.Add(5 * time.Second),
			playing:     false,
			want:        10.0,
		},
		{
			name:        "zero lastUpdated does not extrapolate",
			pos:         15 * time.Second,
			dur:         180 * time.Second,
			lastUpdated: time.Time{},
			now:         base.Add(5 * time.Second),
			playing:     true,
			want:        15.0,
		},
		{
			name:        "unknown duration does not clamp positive position",
			pos:         15 * time.Second,
			dur:         0,
			lastUpdated: base,
			now:         base.Add(2 * time.Second),
			playing:     true,
			want:        17.0,
		},
		{
			name:        "negative position clamped to zero",
			pos:         -3 * time.Second,
			dur:         180 * time.Second,
			lastUpdated: base,
			now:         base,
			playing:     false,
			want:        0.0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := InterpolatePosition(tc.pos, tc.dur, tc.lastUpdated, tc.now, tc.playing)
			if math.Abs(got-tc.want) > 1e-6 {
				t.Fatalf("InterpolatePosition() = %v, want %v", got, tc.want)
			}
		})
	}
}
