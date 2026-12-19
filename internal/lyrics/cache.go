package lyrics

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	DefaultNotFoundTTL     = 7 * 24 * time.Hour
	DefaultInstrumentalTTL = 30 * 24 * time.Hour
)

// DefaultCacheDir returns the per-user cache directory for Floating Spotify Lyrics.
func DefaultCacheDir() string {
	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		return filepath.Join(cacheDir, "floating-spotify-lyrics", "lyrics")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Caches", "floating-spotify-lyrics", "lyrics")
}

type cacheEntry struct {
	Artist    string    `json:"artist"`
	Title     string    `json:"title"`
	Duration  int       `json:"duration"`
	Status    Status    `json:"status"`
	Provider  string    `json:"provider,omitempty"`
	SyncedLRC string    `json:"synced_lrc,omitempty"`
	FetchedAt time.Time `json:"fetched_at"`
	ExpiresAt time.Time `json:"expires_at,omitempty"`
}

// DiskCache persists positive and negative lyric lookup results as JSON files.
type DiskCache struct {
	dir             string
	notFoundTTL     time.Duration
	instrumentalTTL time.Duration
	now             func() time.Time
}

// NewDiskCache creates a DiskCache rooted at dir using default TTLs.
func NewDiskCache(dir string) *DiskCache {
	return &DiskCache{
		dir:             dir,
		notFoundTTL:     DefaultNotFoundTTL,
		instrumentalTTL: DefaultInstrumentalTTL,
		now:             time.Now,
	}
}

func (c *DiskCache) cachePath(key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(c.dir, fmt.Sprintf("%x.json", sum))
}

// Get looks up a cached Result for q, honoring TTLs and removing expired entries.
func (c *DiskCache) Get(q Query) (Result, bool) {
	if c == nil || c.dir == "" {
		return Result{}, false
	}
	path := c.cachePath(q.Key())
	data, err := os.ReadFile(path)
	if err != nil {
		return Result{}, false
	}

	var entry cacheEntry
	if err := json.Unmarshal(data, &entry); err != nil {
		return Result{}, false
	}

	if !entry.ExpiresAt.IsZero() && c.now().After(entry.ExpiresAt) {
		_ = os.Remove(path)
		return Result{}, false
	}

	switch entry.Status {
	case StatusSynced:
		lines, err := ParseLRCString(entry.SyncedLRC)
		if err != nil || len(lines) == 0 {
			return Result{}, false
		}
		return Result{
			Status:    StatusSynced,
			Source:    SourceCache,
			Provider:  entry.Provider,
			SyncedLRC: entry.SyncedLRC,
			Lines:     lines,
		}, true
	case StatusInstrumental, StatusNotFound:
		return Result{
			Status:   entry.Status,
			Source:   SourceCache,
			Provider: entry.Provider,
		}, true
	default:
		return Result{}, false
	}
}

// Set writes a resolved Result to disk atomically. Transient states are never cached.
func (c *DiskCache) Set(q Query, res Result) error {
	if c == nil || c.dir == "" {
		return nil
	}

	now := c.now()
	var expiresAt time.Time
	switch res.Status {
	case StatusSynced:
		if len(res.Lines) == 0 || res.SyncedLRC == "" {
			return nil
		}
	case StatusInstrumental:
		expiresAt = now.Add(c.instrumentalTTL)
	case StatusNotFound:
		expiresAt = now.Add(c.notFoundTTL)
	default:
		return nil
	}

	if err := os.MkdirAll(c.dir, 0755); err != nil {
		return err
	}

	entry := cacheEntry{
		Artist:    q.Artist,
		Title:     q.Title,
		Duration:  q.DurationSeconds,
		Status:    res.Status,
		Provider:  res.Provider,
		SyncedLRC: res.SyncedLRC,
		FetchedAt: now,
		ExpiresAt: expiresAt,
	}
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(c.dir, ".tmp-*.json")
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
	if err := os.Rename(tmpPath, c.cachePath(q.Key())); err != nil {
		return err
	}
	cleanup = false
	return nil
}
