package lyrics

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

type stubProvider struct {
	name string
	fn   func(ctx context.Context, q Query) (Result, error)
}

func (s *stubProvider) Name() string { return s.name }
func (s *stubProvider) Fetch(ctx context.Context, q Query) (Result, error) {
	return s.fn(ctx, q)
}

func TestFetcherPriorityLocalOverrideBeatsCacheAndProvider(t *testing.T) {
	localDir := t.TempDir()
	cacheDir := t.TempDir()
	q := Query{Artist: "Daft Punk", Title: "Instant Crush", DurationSeconds: 337}

	// Populate cache and provider with different lyrics.
	cache := NewDiskCache(cacheDir)
	_ = cache.Set(q, Result{
		Status:    StatusSynced,
		Provider:  "lrclib",
		SyncedLRC: "[00:01.00]From cache\n",
		Lines:     []Line{{At: 1, Text: "From cache"}},
	})

	var providerCalls atomic.Int32
	prov := &stubProvider{
		name: "stub",
		fn: func(ctx context.Context, q Query) (Result, error) {
			providerCalls.Add(1)
			return Result{Status: StatusSynced, SyncedLRC: "[00:01.00]From provider\n", Lines: []Line{{At: 1, Text: "From provider"}}}, nil
		},
	}

	// Exact README filename format: "Artist - Title.lrc"
	if err := os.WriteFile(filepath.Join(localDir, "Daft Punk - Instant Crush.lrc"), []byte("[00:01.00]From manual override\n"), 0600); err != nil {
		t.Fatal(err)
	}

	f := NewFetcher([]string{localDir}, cache, prov)
	res := f.Resolve(context.Background(), q)
	if res.Source != SourceManualOverride || res.Lines[0].Text != "From manual override" {
		t.Fatalf("expected manual override to win, got %#v", res)
	}
	if providerCalls.Load() != 0 {
		t.Fatalf("provider should not be called")
	}
}

func TestFetcherCachePopulatedAndErrorNotCachedAndChainFallback(t *testing.T) {
	cacheDir := t.TempDir()
	cache := NewDiskCache(cacheDir)
	q := Query{Artist: "Artist", Title: "Track", DurationSeconds: 200}

	var firstCalls, secondCalls atomic.Int32
	p1 := &stubProvider{
		name: "p1",
		fn: func(ctx context.Context, q Query) (Result, error) {
			firstCalls.Add(1)
			return Result{Status: StatusError}, errors.New("network down")
		},
	}
	p2 := &stubProvider{
		name: "p2",
		fn: func(ctx context.Context, q Query) (Result, error) {
			secondCalls.Add(1)
			return Result{
				Status:    StatusSynced,
				SyncedLRC: "[00:02.00]Fallback provider\n",
				Lines:     []Line{{At: 2, Text: "Fallback provider"}},
			}, nil
		},
	}

	// First test error-only provider does not write to cache.
	errFetcher := NewFetcher([]string{t.TempDir()}, cache, p1)
	errRes := errFetcher.Resolve(context.Background(), q)
	if errRes.Status != StatusError {
		t.Fatalf("expected StatusError, got %#v", errRes)
	}
	if _, ok := cache.Get(q); ok {
		t.Fatalf("error result should not populate cache")
	}

	// Now test chain fallback populates cache, so second Resolve hits cache.
	chainFetcher := NewFetcher([]string{t.TempDir()}, cache, p1, p2)
	res1 := chainFetcher.Resolve(context.Background(), q)
	if res1.Status != StatusSynced || res1.Provider != "p2" {
		t.Fatalf("expected p2 fallback result, got %#v", res1)
	}
	res2 := chainFetcher.Resolve(context.Background(), q)
	if res2.Source != SourceCache || secondCalls.Load() != 1 {
		t.Fatalf("expected second resolve to hit cache, got source=%s calls=%d", res2.Source, secondCalls.Load())
	}
}
