package lyrics

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// DefaultLocalDirs returns the directories searched for user Manual Override .lrc files.
func DefaultLocalDirs() []string {
	home, _ := os.UserHomeDir()
	return []string{
		filepath.Join(home, "Music", "Lyrics"),
		filepath.Join(home, "Music"),
	}
}

// Fetcher resolves Synced Lyrics using Manual Overrides, DiskCache, and remote Providers.
type Fetcher struct {
	localDirs []string
	cache     *DiskCache
	providers []Provider
}

// NewFetcher constructs a Fetcher with explicit local directories, cache, and provider chain.
func NewFetcher(localDirs []string, cache *DiskCache, providers ...Provider) *Fetcher {
	dirs := make([]string, len(localDirs))
	copy(dirs, localDirs)
	provs := make([]Provider, 0, len(providers))
	for _, p := range providers {
		if p != nil {
			provs = append(provs, p)
		}
	}
	return &Fetcher{
		localDirs: dirs,
		cache:     cache,
		providers: provs,
	}
}

// NewDefaultFetcher constructs the production Fetcher with local override dirs, disk cache, and LRCLIB.
func NewDefaultFetcher() *Fetcher {
	return NewFetcher(
		DefaultLocalDirs(),
		NewDiskCache(DefaultCacheDir()),
		NewLRCLIBProvider(),
	)
}

// LookupLocal checks local directories for Manual Override .lrc files matching artist and title.
func (f *Fetcher) LookupLocal(artist, title string) ([]Line, bool) {
	if f == nil {
		return nil, false
	}
	names := localCandidateNames(artist, title)
	for _, dir := range f.localDirs {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		for _, name := range names {
			lines, err := ParseLRCFile(filepath.Join(dir, name))
			if err == nil && len(lines) > 0 {
				return lines, true
			}
		}
	}
	return nil, false
}

func localCandidateNames(artist, title string) []string {
	safeArtist := sanitizeFilename(artist)
	safeTitle := sanitizeFilename(title)
	normArtist := normalizeUnicode(artist)
	normTitle := normalizeUnicode(title)

	raw := make([]string, 0, 4)
	if safeArtist != "" && safeTitle != "" {
		raw = append(raw, safeArtist+" - "+safeTitle+".lrc")
	}
	if safeTitle != "" {
		raw = append(raw, safeTitle+".lrc")
	}
	if normArtist != "" && normTitle != "" {
		raw = append(raw, normArtist+"-"+normTitle+".lrc")
	}
	if normTitle != "" {
		raw = append(raw, normTitle+".lrc")
	}

	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, name := range raw {
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}

// LookupLocalOrCache checks Manual Overrides first, then the DiskCache.
func (f *Fetcher) LookupLocalOrCache(q Query) (Result, bool) {
	if f == nil {
		return Result{}, false
	}
	if lines, ok := f.LookupLocal(q.Artist, q.Title); ok {
		return Result{
			Status: StatusSynced,
			Source: SourceManualOverride,
			Lines:  lines,
		}, true
	}
	if f.cache != nil {
		if res, ok := f.cache.Get(q); ok {
			return res, true
		}
	}
	return Result{}, false
}

// FetchRemote queries configured Providers in order and persists non-error outcomes to DiskCache.
func (f *Fetcher) FetchRemote(ctx context.Context, q Query) Result {
	if f == nil || len(f.providers) == 0 {
		return Result{Status: StatusNotFound}
	}

	var lastErr error
	for _, provider := range f.providers {
		if ctx.Err() != nil {
			return Result{Status: StatusError, Err: ctx.Err()}
		}

		res, err := provider.Fetch(ctx, q)
		if ctx.Err() != nil {
			return Result{Status: StatusError, Provider: provider.Name(), Err: ctx.Err()}
		}
		if err != nil {
			lastErr = err
			continue
		}

		switch res.Status {
		case StatusSynced, StatusInstrumental:
			if res.Provider == "" {
				res.Provider = provider.Name()
			}
			if res.Source == "" {
				res.Source = SourceProvider
			}
			if f.cache != nil {
				_ = f.cache.Set(q, res)
			}
			return res
		case StatusNotFound:
			continue
		default:
			if res.Err != nil {
				lastErr = res.Err
			}
		}
	}

	if lastErr != nil {
		return Result{Status: StatusError, Err: lastErr}
	}

	notFound := Result{Status: StatusNotFound, Source: SourceProvider}
	if f.cache != nil {
		_ = f.cache.Set(q, notFound)
	}
	return notFound
}

// Resolve runs the full lookup chain: Manual Override -> DiskCache -> Providers.
func (f *Fetcher) Resolve(ctx context.Context, q Query) Result {
	if res, ok := f.LookupLocalOrCache(q); ok {
		return res
	}
	return f.FetchRemote(ctx, q)
}
