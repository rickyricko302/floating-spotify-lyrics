package lyrics

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultLRCLIBBaseURL     = "https://lrclib.net"
	DefaultUserAgent         = "FloatingSpotifyLyrics/0.1.0 (https://github.com/floating-spotify-lyrics)"
	UserAgentEnvVar          = "FLOATING_SPOTIFY_LYRICS_USER_AGENT"
	DefaultHTTPTimeout       = 5 * time.Second
	DefaultRateLimitCooldown = 60 * time.Second
	MaxDurationDeltaSeconds  = 2.0
)

// LRCLIBOption configures an LRCLIBProvider.
type LRCLIBOption func(*LRCLIBProvider)

// WithBaseURL overrides the LRCLIB API base URL.
func WithBaseURL(baseURL string) LRCLIBOption {
	return func(p *LRCLIBProvider) {
		if trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/"); trimmed != "" {
			p.baseURL = trimmed
		}
	}
}

// WithUserAgent overrides the User-Agent header sent to LRCLIB.
func WithUserAgent(ua string) LRCLIBOption {
	return func(p *LRCLIBProvider) {
		if trimmed := strings.TrimSpace(ua); trimmed != "" {
			p.userAgent = trimmed
		}
	}
}

// WithHTTPClient overrides the HTTP client used for requests.
func WithHTTPClient(client *http.Client) LRCLIBOption {
	return func(p *LRCLIBProvider) {
		if client != nil {
			p.httpClient = client
		}
	}
}

// WithClock overrides the time source used for rate-limit cooldown tracking.
func WithClock(now func() time.Time) LRCLIBOption {
	return func(p *LRCLIBProvider) {
		if now != nil {
			p.now = now
		}
	}
}

// LRCLIBProvider fetches synchronized lyrics from LRCLIB (/api/get and /api/search).
type LRCLIBProvider struct {
	baseURL    string
	userAgent  string
	httpClient *http.Client
	now        func() time.Time

	mu            sync.Mutex
	cooldownUntil time.Time
}

// NewLRCLIBProvider constructs an LRCLIBProvider with standard defaults and options.
func NewLRCLIBProvider(opts ...LRCLIBOption) *LRCLIBProvider {
	ua := strings.TrimSpace(os.Getenv(UserAgentEnvVar))
	if ua == "" {
		ua = DefaultUserAgent
	}
	p := &LRCLIBProvider{
		baseURL:    DefaultLRCLIBBaseURL,
		userAgent:  ua,
		httpClient: &http.Client{Timeout: DefaultHTTPTimeout},
		now:        time.Now,
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Name returns the provider identifier.
func (p *LRCLIBProvider) Name() string { return "lrclib" }

type lrclibRecord struct {
	ID           int64   `json:"id"`
	TrackName    string  `json:"trackName"`
	ArtistName   string  `json:"artistName"`
	AlbumName    string  `json:"albumName"`
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	PlainLyrics  string  `json:"plainLyrics"`
	SyncedLyrics string  `json:"syncedLyrics"`
}

// Fetch resolves synced lyrics or instrumental status from LRCLIB for q.
func (p *LRCLIBProvider) Fetch(ctx context.Context, q Query) (Result, error) {
	if remaining := p.remainingCooldown(); remaining > 0 {
		return Result{Status: StatusError, Provider: p.Name()}, &RateLimitError{
			Provider:   p.Name(),
			RetryAfter: remaining,
		}
	}

	res, found, err := p.fetchExact(ctx, q)
	if err != nil {
		return Result{Status: StatusError, Provider: p.Name(), Err: err}, err
	}
	if found {
		return res, nil
	}

	return p.fetchSearch(ctx, q)
}

func (p *LRCLIBProvider) fetchExact(ctx context.Context, q Query) (Result, bool, error) {
	params := url.Values{}
	params.Set("track_name", q.Title)
	params.Set("artist_name", q.Artist)
	if strings.TrimSpace(q.Album) != "" {
		params.Set("album_name", q.Album)
	}
	if q.DurationSeconds >= 1 && q.DurationSeconds <= 3600 {
		params.Set("duration", strconv.Itoa(q.DurationSeconds))
	}

	body, status, err := p.doGet(ctx, "/api/get?"+params.Encode())
	if err != nil {
		return Result{}, false, err
	}
	if status == http.StatusNotFound {
		return Result{}, false, nil
	}
	if status != http.StatusOK {
		return Result{}, false, fmt.Errorf("lrclib /api/get status %d", status)
	}

	var rec lrclibRecord
	if err := json.Unmarshal(body, &rec); err != nil {
		return Result{}, false, fmt.Errorf("lrclib /api/get decode: %w", err)
	}

	if rec.Instrumental {
		return Result{
			Status:   StatusInstrumental,
			Source:   SourceProvider,
			Provider: p.Name(),
		}, true, nil
	}

	if strings.TrimSpace(rec.SyncedLyrics) != "" {
		lines, err := ParseLRCString(rec.SyncedLyrics)
		if err == nil && len(lines) > 0 {
			return Result{
				Status:    StatusSynced,
				Source:    SourceProvider,
				Provider:  p.Name(),
				SyncedLRC: rec.SyncedLyrics,
				Lines:     lines,
			}, true, nil
		}
	}

	// Plain-only or invalid synced payload: allow search fallback to find a synced match.
	return Result{}, false, nil
}

func (p *LRCLIBProvider) fetchSearch(ctx context.Context, q Query) (Result, error) {
	cleanedTitle := CleanTitle(q.Title)
	cleanedArtist := CleanArtist(q.Artist)
	if cleanedTitle == "" || cleanedArtist == "" {
		return Result{Status: StatusNotFound, Source: SourceProvider, Provider: p.Name()}, nil
	}

	params := url.Values{}
	params.Set("track_name", cleanedTitle)
	params.Set("artist_name", cleanedArtist)

	body, status, err := p.doGet(ctx, "/api/search?"+params.Encode())
	if err != nil {
		return Result{Status: StatusError, Provider: p.Name(), Err: err}, err
	}
	if status == http.StatusNotFound {
		return Result{Status: StatusNotFound, Source: SourceProvider, Provider: p.Name()}, nil
	}
	if status != http.StatusOK {
		err := fmt.Errorf("lrclib /api/search status %d", status)
		return Result{Status: StatusError, Provider: p.Name(), Err: err}, err
	}

	var candidates []lrclibRecord
	if err := json.Unmarshal(body, &candidates); err != nil {
		err = fmt.Errorf("lrclib /api/search decode: %w", err)
		return Result{Status: StatusError, Provider: p.Name(), Err: err}, err
	}

	var (
		hasBestSynced bool
		bestRec       lrclibRecord
		bestLines     []Line
		bestDelta     float64
		hasInst       bool
	)

	for _, rec := range candidates {
		if !TitlesMatch(q.Title, rec.TrackName) || !ArtistsMatch(q.Artist, rec.ArtistName) {
			continue
		}
		var delta float64
		if q.DurationSeconds > 0 {
			if rec.Duration <= 0 {
				continue
			}
			delta = math.Abs(rec.Duration - float64(q.DurationSeconds))
			if delta > MaxDurationDeltaSeconds {
				continue
			}
		}

		if rec.Instrumental {
			hasInst = true
		}

		if strings.TrimSpace(rec.SyncedLyrics) == "" {
			continue
		}
		lines, err := ParseLRCString(rec.SyncedLyrics)
		if err != nil || len(lines) == 0 {
			continue
		}
		if !hasBestSynced || delta < bestDelta {
			hasBestSynced = true
			bestRec = rec
			bestLines = lines
			bestDelta = delta
		}
	}

	if hasBestSynced {
		return Result{
			Status:    StatusSynced,
			Source:    SourceProvider,
			Provider:  p.Name(),
			SyncedLRC: bestRec.SyncedLyrics,
			Lines:     bestLines,
		}, nil
	}
	if hasInst {
		return Result{
			Status:   StatusInstrumental,
			Source:   SourceProvider,
			Provider: p.Name(),
		}, nil
	}
	return Result{
		Status:   StatusNotFound,
		Source:   SourceProvider,
		Provider: p.Name(),
	}, nil
}

func (p *LRCLIBProvider) doGet(ctx context.Context, pathWithQuery string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+pathWithQuery, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", p.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		retryAfter := p.parseRetryAfter(resp.Header.Get("Retry-After"))
		p.setCooldown(retryAfter)
		return nil, resp.StatusCode, &RateLimitError{
			Provider:   p.Name(),
			RetryAfter: retryAfter,
		}
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return body, resp.StatusCode, nil
}

func (p *LRCLIBProvider) remainingCooldown() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cooldownUntil.IsZero() {
		return 0
	}
	remaining := p.cooldownUntil.Sub(p.now())
	if remaining <= 0 {
		p.cooldownUntil = time.Time{}
		return 0
	}
	return remaining
}

func (p *LRCLIBProvider) setCooldown(d time.Duration) {
	if d <= 0 {
		d = DefaultRateLimitCooldown
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	until := p.now().Add(d)
	if until.After(p.cooldownUntil) {
		p.cooldownUntil = until
	}
}

func (p *LRCLIBProvider) parseRetryAfter(val string) time.Duration {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return DefaultRateLimitCooldown
	}
	if secs, err := strconv.Atoi(trimmed); err == nil {
		if secs <= 0 {
			return DefaultRateLimitCooldown
		}
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(trimmed); err == nil {
		d := t.Sub(p.now())
		if d > 0 {
			return d
		}
	}
	return DefaultRateLimitCooldown
}
