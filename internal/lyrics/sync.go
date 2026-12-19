package lyrics

import (
	"context"
	"sync"
)

// Syncer maintains the synchronized lyric lines and loading state for the active Track.
type Syncer struct {
	mu       sync.RWMutex
	lines    []Line
	status   Status
	source   Source
	provider string
	err      error
	fetcher  *Fetcher
	cancel   context.CancelFunc
	gen      uint64
}

// NewSyncer returns a Syncer backed by the default Fetcher.
func NewSyncer() *Syncer {
	return NewSyncerWithFetcher(NewDefaultFetcher())
}

// NewSyncerWithFetcher returns a Syncer backed by f.
func NewSyncerWithFetcher(f *Fetcher) *Syncer {
	if f == nil {
		f = NewFetcher(DefaultLocalDirs(), nil)
	}
	return &Syncer{
		status:  StatusIdle,
		fetcher: f,
	}
}

// LoadLocal synchronously loads a Manual Override LRC file for artist and title.
func (s *Syncer) LoadLocal(artist, title string) {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.gen++
	fetcher := s.fetcher
	s.mu.Unlock()

	if fetcher == nil {
		fetcher = NewFetcher(DefaultLocalDirs(), nil)
	}
	if lines, ok := fetcher.LookupLocal(artist, title); ok {
		s.mu.Lock()
		s.lines = lines
		s.status = StatusSynced
		s.source = SourceManualOverride
		s.provider = ""
		s.err = nil
		s.mu.Unlock()
		return
	}

	s.mu.Lock()
	s.lines = nil
	s.status = StatusNotFound
	s.source = SourceNone
	s.provider = ""
	s.err = nil
	s.mu.Unlock()
}

// LoadTrack resolves lyrics for q using a fast local/cache check first,
// falling back to an asynchronous, cancellable remote fetch on cache miss.
func (s *Syncer) LoadTrack(q Query) {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.gen++
	gen := s.gen
	fetcher := s.fetcher
	s.mu.Unlock()

	if fetcher == nil {
		s.Reset()
		return
	}

	if res, ok := fetcher.LookupLocalOrCache(q); ok {
		s.mu.Lock()
		if s.gen == gen {
			s.applyResultLocked(res)
		}
		s.mu.Unlock()
		return
	}

	ctx, cancel := context.WithCancel(context.Background())

	s.mu.Lock()
	if s.gen != gen {
		s.mu.Unlock()
		cancel()
		return
	}
	s.cancel = cancel
	s.lines = nil
	s.status = StatusLoading
	s.source = SourceNone
	s.provider = ""
	s.err = nil
	s.mu.Unlock()

	go func() {
		defer cancel()
		res := fetcher.FetchRemote(ctx, q)
		if ctx.Err() != nil {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.gen != gen {
			return
		}
		s.cancel = nil
		s.applyResultLocked(res)
	}()
}

// Reset cancels any in-flight fetch and clears the active lyric state.
func (s *Syncer) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.gen++
	s.lines = nil
	s.status = StatusIdle
	s.source = SourceNone
	s.provider = ""
	s.err = nil
}

// State returns the current resolution status and any fetch error.
func (s *Syncer) State() (Status, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.status, s.err
}

func (s *Syncer) applyResultLocked(res Result) {
	s.lines = res.Lines
	s.status = res.Status
	s.source = res.Source
	s.provider = res.Provider
	s.err = res.Err
}

// At returns the previous, current, and next lyric lines for positionSeconds.
func (s *Syncer) At(positionSeconds float64) (previous, current, next string) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if len(s.lines) == 0 {
		return "", "", ""
	}
	index := -1
	for i := range s.lines {
		if s.lines[i].At <= positionSeconds {
			index = i
		} else {
			break
		}
	}
	if index < 0 {
		return "", s.lines[0].Text, lineAt(1, s.lines)
	}
	previous = lineAt(index-1, s.lines)
	current = s.lines[index].Text
	next = lineAt(index+1, s.lines)
	return
}

func lineAt(i int, lines []Line) string {
	if i < 0 || i >= len(lines) {
		return ""
	}
	return lines[i].Text
}
