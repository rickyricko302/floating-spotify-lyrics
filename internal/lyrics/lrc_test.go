package lyrics

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseLRCMultipleTimestamps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.lrc")
	content := "[00:01.20][00:02.30]Hello\n[01:03.456]World\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	lines, err := ParseLRCFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 3 {
		t.Fatalf("want 3 lines, got %d", len(lines))
	}
	if lines[0].Text != "Hello" || lines[1].At != 2.3 || lines[2].Text != "World" {
		t.Fatalf("unexpected parse: %#v", lines)
	}
}

func TestParseLRCStringOffsets(t *testing.T) {
	t.Run("positive offset shifts earlier and clamps to zero", func(t *testing.T) {
		lines, err := ParseLRCString("[offset:+500]\n[00:00.30]Early\n[00:10.00]Later\n")
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) != 2 {
			t.Fatalf("want 2 lines, got %d", len(lines))
		}
		if lines[0].At != 0 {
			t.Fatalf("want clamped 0, got %v", lines[0].At)
		}
		if math.Abs(lines[1].At-9.5) > 1e-9 {
			t.Fatalf("want 9.5, got %v", lines[1].At)
		}
	})

	t.Run("negative offset delays lyrics", func(t *testing.T) {
		lines, err := ParseLRCString("[offset:-500]\n[00:10.00]Delayed\n")
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) != 1 {
			t.Fatalf("want 1 line, got %d", len(lines))
		}
		if math.Abs(lines[0].At-10.5) > 1e-9 {
			t.Fatalf("want 10.5, got %v", lines[0].At)
		}
	})
}

func TestSyncerAt(t *testing.T) {
	s := &Syncer{lines: []Line{{At: 1, Text: "one"}, {At: 2, Text: "two"}, {At: 3, Text: "three"}}}
	prev, current, next := s.At(2.4)
	if prev != "one" || current != "two" || next != "three" {
		t.Fatalf("got %q / %q / %q", prev, current, next)
	}
}

type blockingProvider struct {
	name    string
	started chan string
	fn      func(ctx context.Context, q Query) (Result, error)
}

func (b *blockingProvider) Name() string { return b.name }

func (b *blockingProvider) Fetch(ctx context.Context, q Query) (Result, error) {
	if b.started != nil {
		b.started <- q.Title
	}
	return b.fn(ctx, q)
}

func TestSyncerLoadTrackFastPathAndAsyncSkip(t *testing.T) {
	t.Run("local override fast path sets synced immediately without calling provider", func(t *testing.T) {
		localDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(localDir, "Artist - Song.lrc"), []byte("[00:01.00]Local line\n"), 0600); err != nil {
			t.Fatal(err)
		}
		var calls atomic.Int32
		prov := &blockingProvider{
			name: "stub",
			fn: func(ctx context.Context, q Query) (Result, error) {
				calls.Add(1)
				return Result{Status: StatusNotFound}, nil
			},
		}
		syncer := NewSyncerWithFetcher(NewFetcher([]string{localDir}, NewDiskCache(t.TempDir()), prov))
		syncer.LoadTrack(Query{Artist: "Artist", Title: "Song", DurationSeconds: 180})

		status, err := syncer.State()
		if err != nil || status != StatusSynced {
			t.Fatalf("got status=%s err=%v, want synced", status, err)
		}
		_, cur, _ := syncer.At(1.5)
		if cur != "Local line" {
			t.Fatalf("got %q, want Local line", cur)
		}
		if calls.Load() != 0 {
			t.Fatalf("provider should not be called on local hit")
		}
	})

	t.Run("rapid track skip cancels stale fetch and applies newest result", func(t *testing.T) {
		started := make(chan string, 2)
		var firstCanceled atomic.Bool

		prov := &blockingProvider{
			name:    "stub",
			started: started,
			fn: func(ctx context.Context, q Query) (Result, error) {
				if q.Title == "First" {
					<-ctx.Done()
					firstCanceled.Store(true)
					return Result{Status: StatusError, Err: ctx.Err()}, ctx.Err()
				}
				return Result{
					Status:    StatusSynced,
					Source:    SourceProvider,
					SyncedLRC: "[00:02.00]Second line\n",
					Lines:     []Line{{At: 2, Text: "Second line"}},
				}, nil
			},
		}

		syncer := NewSyncerWithFetcher(NewFetcher([]string{t.TempDir()}, NewDiskCache(t.TempDir()), prov))
		syncer.LoadTrack(Query{Artist: "A", Title: "First", DurationSeconds: 100})

		if st, _ := syncer.State(); st != StatusLoading {
			t.Fatalf("expected StatusLoading, got %s", st)
		}
		<-started

		syncer.LoadTrack(Query{Artist: "A", Title: "Second", DurationSeconds: 120})
		<-started

		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			st, err := syncer.State()
			if st == StatusSynced {
				if err != nil {
					t.Fatalf("unexpected err: %v", err)
				}
				_, cur, _ := syncer.At(2.5)
				if cur != "Second line" {
					t.Fatalf("got %q, want Second line", cur)
				}
				if !firstCanceled.Load() {
					t.Fatalf("expected first request context to be canceled")
				}
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for Second track synced state")
	})
}
