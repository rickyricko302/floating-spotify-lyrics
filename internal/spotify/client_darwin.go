//go:build darwin

package spotify

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

func runAppleScript(script string) (string, error) {
	out, err := exec.Command("osascript", "-e", script).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "-1743") || strings.Contains(strings.ToLower(msg), "not authorized") {
			return "", fmt.Errorf("%w: %v: %s", ErrPermissionDenied, err, msg)
		}
		return "", fmt.Errorf("Spotify AppleScript: %w: %s", err, msg)
	}
	return strings.TrimSpace(string(out)), nil
}

func (c *Client) Current() (Track, error) {
	// Avoid asking AppleScript to launch Spotify if it is not already running.
	if err := exec.Command("pgrep", "-x", "Spotify").Run(); err != nil {
		return Track{}, ErrNotRunning
	}
	script := `tell application id "com.spotify.client"
set pState to player state as text
if pState is "stopped" then return ""
set t to current track
set trackName to name of t
set trackArtist to artist of t
set trackAlbum to album of t
set trackPosition to player position
set trackDuration to duration of t
set artURL to artwork url of t
return trackName & tab & trackArtist & tab & trackAlbum & tab & pState & tab & (trackPosition as text) & tab & (trackDuration as text) & tab & artURL
end tell`
	raw, err := runAppleScript(script)
	if err != nil {
		return Track{}, err
	}
	if raw == "" {
		return Track{}, nil
	}
	parts := strings.Split(raw, "\t")
	if len(parts) < 7 {
		return Track{}, fmt.Errorf("unexpected Spotify response: %q", raw)
	}
	position, _ := strconv.ParseFloat(strings.TrimSpace(parts[4]), 64)
	duration, _ := strconv.ParseInt(strings.TrimSpace(parts[5]), 10, 64)
	return Track{
		Name: parts[0], Artist: parts[1], Album: parts[2],
		State: parts[3], Position: position,
		Duration: duration, Artwork: parts[6],
	}, nil
}

func Control(action string) error {
	commands := map[string]string{
		"playpause": `playpause`,
		"next":      `next track`,
		"previous":  `previous track`,
	}
	command, ok := commands[action]
	if !ok {
		return fmt.Errorf("unsupported Spotify action %q", action)
	}
	_, err := runAppleScript(`tell application id "com.spotify.client" to ` + command)
	return err
}
