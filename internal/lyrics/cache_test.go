package lyrics

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDiskCacheLifecycle(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	cache := NewDiskCache(dir)
	cache.now = func() time.Time { return now }

	qSynced := Query{Artist: "Artist", Title: "Synced", DurationSeconds: 200}
	if err := cache.Set(qSynced, Result{
		Status:    StatusSynced,
		Provider:  "lrclib",
		SyncedLRC: "[00:01.00]Hello\n",
		Lines:     []Line{{At: 1, Text: "Hello"}},
	}); err != nil {
		t.Fatal(err)
	}
	got, ok := cache.Get(qSynced)
	if !ok || got.Status != StatusSynced || got.Source != SourceCache || len(got.Lines) != 1 {
		t.Fatalf("unexpected synced cache get: ok=%v res=%#v", ok, got)
	}

	qNotFound := Query{Artist: "Artist", Title: "Missing", DurationSeconds: 180}
	if err := cache.Set(qNotFound, Result{Status: StatusNotFound, Provider: "lrclib"}); err != nil {
		t.Fatal(err)
	}
	if res, ok := cache.Get(qNotFound); !ok || res.Status != StatusNotFound {
		t.Fatalf("expected NotFound cache hit before TTL")
	}
	now = now.Add(DefaultNotFoundTTL + time.Minute)
	if _, ok := cache.Get(qNotFound); ok {
		t.Fatalf("expected NotFound cache entry to expire after 7 days")
	}

	qInst := Query{Artist: "Artist", Title: "Inst", DurationSeconds: 150}
	if err := cache.Set(qInst, Result{Status: StatusInstrumental, Provider: "lrclib"}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(10 * 24 * time.Hour)
	if res, ok := cache.Get(qInst); !ok || res.Status != StatusInstrumental {
		t.Fatalf("expected Instrumental cache hit at 10 days")
	}
	now = now.Add(21 * 24 * time.Hour)
	if _, ok := cache.Get(qInst); ok {
		t.Fatalf("expected Instrumental cache entry to expire after 30 days")
	}
}

func TestDiskCacheNeverCachesErrorsAndHandlesCorruptJSON(t *testing.T) {
	dir := t.TempDir()
	cache := NewDiskCache(dir)
	qErr := Query{Artist: "Artist", Title: "Err", DurationSeconds: 100}

	if err := cache.Set(qErr, Result{Status: StatusError, Err: errors.New("timeout")}); err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.Get(qErr); ok {
		t.Fatalf("error status must not be cached")
	}

	if err := os.WriteFile(filepath.Join(dir, "corrupt.json"), []byte("{not-json"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cache.cachePath(qErr.Key()), []byte("{corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.Get(qErr); ok {
		t.Fatalf("corrupt JSON should behave as cache miss")
	}
}
