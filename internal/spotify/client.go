package spotify

import (
	"errors"
	"math"
	"strings"
	"time"
)

var (
	// ErrNotRunning indicates that the Spotify desktop client is not currently running or has no active session.
	ErrNotRunning = errors.New("Spotify is not running")
	// ErrPermissionDenied indicates that OS automation/media permission is required to read Spotify state.
	ErrPermissionDenied = errors.New("Spotify permission denied")
)

type Track struct {
	Name     string
	Artist   string
	Album    string
	State    string
	Position float64
	// Duration is the track duration in milliseconds.
	Duration int64
	Artwork  string
}

// DurationSeconds returns the track duration rounded to whole seconds.
func (t Track) DurationSeconds() int {
	if t.Duration <= 0 {
		return 0
	}
	return int(math.Round(float64(t.Duration) / 1000.0))
}

type Client struct{}

func NewClient() *Client { return &Client{} }

// IsSpotifyAppUserModelID reports whether a Windows SMTC SourceAppUserModelId belongs to Spotify.
func IsSpotifyAppUserModelID(id string) bool {
	s := strings.ToLower(strings.TrimSpace(id))
	if s == "" {
		return false
	}
	if s == "spotify.exe" || strings.HasPrefix(s, "spotifyab.spotifymusic") {
		return true
	}
	return strings.HasSuffix(s, `\spotify.exe`) || strings.HasSuffix(s, `/spotify.exe`)
}

// SMTCPlaybackState maps a Windows GlobalSystemMediaTransportControlsSessionPlaybackStatus value
// to a Track.State string and reports whether playback is active/paused (false for closed/stopped).
func SMTCPlaybackState(status int32) (state string, active bool) {
	switch status {
	case 4: // Playing
		return "playing", true
	case 1, 2, 5: // Opened, Changing, Paused
		return "paused", true
	default: // 0 Closed, 3 Stopped, unknown
		return "", false
	}
}

// InterpolatePosition computes playback position in seconds, extrapolating forward from lastUpdated
// while playing and clamping within [0, dur] when dur > 0.
func InterpolatePosition(pos, dur time.Duration, lastUpdated, now time.Time, playing bool) float64 {
	if pos < 0 {
		pos = 0
	}
	if playing && !lastUpdated.IsZero() && now.After(lastUpdated) {
		pos += now.Sub(lastUpdated)
	}
	if dur > 0 && pos > dur {
		pos = dur
	}
	return pos.Seconds()
}
