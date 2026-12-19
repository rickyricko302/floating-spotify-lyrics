package lyrics

import (
	"context"
	"fmt"
	"strconv"
	"time"
)

// Query identifies a Track for manual, cache, and provider lookups.
type Query struct {
	Title           string
	Artist          string
	Album           string
	DurationSeconds int
}

// Key returns the canonical normalized cache key for the track query.
func (q Query) Key() string {
	return normalizeUnicode(q.Artist) + "|" + normalizeUnicode(q.Title) + "|" + strconv.Itoa(q.DurationSeconds)
}

// Status represents the resolution state of lyrics for the active track.
type Status string

const (
	StatusIdle         Status = "idle"
	StatusLoading      Status = "loading"
	StatusSynced       Status = "synced"
	StatusInstrumental Status = "instrumental"
	StatusNotFound     Status = "not_found"
	StatusError        Status = "error"
)

// Source identifies where a resolved Result originated.
type Source string

const (
	SourceNone           Source = ""
	SourceManualOverride Source = "manual_override"
	SourceCache          Source = "cache"
	SourceProvider       Source = "provider"
)

// Result represents the outcome of resolving synced lyrics for a Query.
type Result struct {
	Status    Status
	Source    Source
	Provider  string
	SyncedLRC string
	Lines     []Line
	Err       error
}

// Provider fetches synchronized lyrics or instrumental status from an external service.
type Provider interface {
	Name() string
	Fetch(ctx context.Context, q Query) (Result, error)
}

// RateLimitError indicates a provider returned HTTP 429 or is still within its cooldown window.
type RateLimitError struct {
	Provider   string
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string {
	if e.RetryAfter > 0 {
		return fmt.Sprintf("%s rate limited (retry after %s)", e.Provider, e.RetryAfter.Round(time.Second))
	}
	return fmt.Sprintf("%s rate limited", e.Provider)
}
