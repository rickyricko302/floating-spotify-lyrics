package lyrics

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestLRCLIBProviderExactSyncedAndUserAgent(t *testing.T) {
	var gotUA string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		if r.URL.Path != "/api/get" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(lrclibRecord{
			TrackName:    "Song",
			ArtistName:   "Artist",
			Duration:     200,
			SyncedLyrics: "[00:05.00]Line one\n",
		})
	}))
	defer srv.Close()

	p := NewLRCLIBProvider(WithBaseURL(srv.URL), WithUserAgent("TestAgent/1.0"))
	res, err := p.Fetch(context.Background(), Query{Title: "Song", Artist: "Artist", Album: "Album", DurationSeconds: 200})
	if err != nil {
		t.Fatal(err)
	}
	if gotUA != "TestAgent/1.0" {
		t.Fatalf("User-Agent = %q, want TestAgent/1.0", gotUA)
	}
	if res.Status != StatusSynced || len(res.Lines) != 1 || res.Lines[0].Text != "Line one" {
		t.Fatalf("unexpected result: %#v", res)
	}
}

func TestLRCLIBProviderExactInstrumental(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(lrclibRecord{
			TrackName:    "Orion",
			ArtistName:   "Metallica",
			Duration:     507,
			Instrumental: true,
		})
	}))
	defer srv.Close()

	p := NewLRCLIBProvider(WithBaseURL(srv.URL))
	res, err := p.Fetch(context.Background(), Query{Title: "Orion", Artist: "Metallica", DurationSeconds: 507})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusInstrumental {
		t.Fatalf("got %s, want instrumental", res.Status)
	}
}

func TestLRCLIBProviderPlainOnlyFallsBackToSearchWithDurationAndMetadataValidation(t *testing.T) {
	var searchTrackParam string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/get":
			_ = json.NewEncoder(w).Encode(lrclibRecord{
				TrackName:   "Yellow - Remastered 2011",
				ArtistName:  "Coldplay",
				Duration:    266,
				PlainLyrics: "Look at the stars",
			})
		case "/api/search":
			searchTrackParam = r.URL.Query().Get("track_name")
			_ = json.NewEncoder(w).Encode([]lrclibRecord{
				{
					TrackName:    "Yellow",
					ArtistName:   "Coldplay",
					Duration:     290, // outside ±2s
					SyncedLyrics: "[00:01.00]Wrong duration\n",
				},
				{
					TrackName:    "Yellow",
					ArtistName:   "Other Band", // artist mismatch
					Duration:     266,
					SyncedLyrics: "[00:01.00]Wrong artist\n",
				},
				{
					TrackName:    "Yellow",
					ArtistName:   "Coldplay",
					Duration:     267, // within ±2s (delta 1)
					SyncedLyrics: "[00:01.00]Look at the stars\n",
				},
				{
					TrackName:    "Yellow",
					ArtistName:   "Coldplay",
					Duration:     266.2, // closest delta 0.2
					SyncedLyrics: "[00:01.00]Closest match\n",
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p := NewLRCLIBProvider(WithBaseURL(srv.URL))
	res, err := p.Fetch(context.Background(), Query{Title: "Yellow - Remastered 2011", Artist: "Coldplay", DurationSeconds: 266})
	if err != nil {
		t.Fatal(err)
	}
	if searchTrackParam != "Yellow" {
		t.Fatalf("expected cleaned search track_name=Yellow, got %q", searchTrackParam)
	}
	if res.Status != StatusSynced || res.Lines[0].Text != "Closest match" {
		t.Fatalf("unexpected fallback result: %#v", res)
	}
}

func TestLRCLIBProviderRateLimitCooldown(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	var hits atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n == 1 {
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_ = json.NewEncoder(w).Encode(lrclibRecord{
			TrackName:    "Recovered",
			ArtistName:   "Artist",
			Duration:     180,
			SyncedLyrics: "[00:01.00]Back online\n",
		})
	}))
	defer srv.Close()

	p := NewLRCLIBProvider(WithBaseURL(srv.URL), WithClock(func() time.Time { return now }))
	q := Query{Title: "Recovered", Artist: "Artist", DurationSeconds: 180}

	_, err := p.Fetch(context.Background(), q)
	var rl *RateLimitError
	if !errors.As(err, &rl) || rl.RetryAfter != 30*time.Second {
		t.Fatalf("expected 30s RateLimitError, got %v", err)
	}

	// Second call during cooldown must not hit server.
	_, err = p.Fetch(context.Background(), q)
	if !errors.As(err, &rl) {
		t.Fatalf("expected cooldown RateLimitError, got %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected server hits=1 during cooldown, got %d", hits.Load())
	}

	// Advance clock past cooldown.
	now = now.Add(31 * time.Second)
	res, err := p.Fetch(context.Background(), q)
	if err != nil {
		t.Fatalf("expected recovery after cooldown, got %v", err)
	}
	if res.Status != StatusSynced || hits.Load() != 2 {
		t.Fatalf("unexpected recovery result=%#v hits=%d", res, hits.Load())
	}
}
