package main

import (
	_ "embed"
	"errors"
	"log"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"floating-spotify-lyrics/internal/island"
	"floating-spotify-lyrics/internal/lyrics"
	"floating-spotify-lyrics/internal/spotify"
)

type appState struct {
	meta         *ui.Signal[string]
	lyric        *ui.Signal[string]
	next         *ui.Signal[string]
	playing      *ui.Signal[bool]
	showControls *ui.Signal[bool]
	visible      *ui.Signal[bool]

	win                *mygo.Window
	posStore           *island.PositionStore
	controlsMenuItem   *mygo.MenuItem
	visibilityMenuItem *mygo.MenuItem
	startPollOnce      sync.Once
	startPoll          func(*ui.Context)

	moveMu            sync.Mutex
	saveTimer         *time.Timer
	pendingPlacement  *island.Placement
	suppressSaveUntil time.Time
}

func newState() *appState {
	return &appState{
		meta:         ui.NewSignal("Waiting for Spotify"),
		lyric:        ui.NewSignal("Play a song to see lyrics"),
		next:         ui.NewSignal(""),
		playing:      ui.NewSignal(false),
		showControls: ui.NewSignal(false),
		visible:      ui.NewSignal(true),
		posStore:     island.NewPositionStore(island.DefaultPositionPath()),
	}
}

func (a *appState) currentHeight() int {
	if a.showControls.Peek() {
		return island.ExpandedHeight
	}
	return island.CompactHeight
}

func (a *appState) currentWidth() int {
	if a.win != nil {
		w, _ := a.win.Size()
		return island.ClampWidth(w)
	}
	return island.Width
}

func (a *appState) toggleControls() {
	next := !a.showControls.Peek()
	a.showControls.Set(next)
	if a.win != nil {
		w := a.currentWidth()
		h := a.currentHeight()
		a.win.SetMinimumSize(island.MinWidth, h)
		a.win.SetMaximumSize(island.MaxWidth, h)
		a.win.SetSize(w, h)
	}
	if a.controlsMenuItem != nil {
		if next {
			a.controlsMenuItem.SetLabel("Hide Controls")
		} else {
			a.controlsMenuItem.SetLabel("Show Controls")
		}
	}
}

func (a *appState) setVisible(show bool) {
	a.visible.Set(show)
	if a.win != nil {
		if show {
			a.win.ShowInactive()
		} else {
			a.win.Hide()
		}
	}
	if a.visibilityMenuItem != nil {
		if show {
			a.visibilityMenuItem.SetLabel("Hide Island")
		} else {
			a.visibilityMenuItem.SetLabel("Show Island")
		}
	}
}

func (a *appState) toggleVisibility() {
	a.setVisible(!a.visible.Peek())
}

func defaultIslandPosition(width int) island.Point {
	primary := mygo.Screen.PrimaryDisplay()
	return island.DefaultPosition(toIslandRect(primary.WorkArea), width)
}

func (a *appState) resetPosition() {
	w := a.currentWidth()
	def := defaultIslandPosition(w)

	a.moveMu.Lock()
	if a.saveTimer != nil {
		a.saveTimer.Stop()
		a.saveTimer = nil
	}
	a.pendingPlacement = nil
	a.suppressSaveUntil = time.Now().Add(250 * time.Millisecond)
	a.moveMu.Unlock()

	if a.posStore != nil {
		if w == island.Width {
			_ = a.posStore.Clear()
		} else {
			_ = a.posStore.SavePlacement(island.Placement{X: def.X, Y: def.Y, Width: w})
		}
	}
	if a.win != nil {
		a.win.SetPosition(def.X, def.Y)
	}
	if !a.visible.Peek() {
		a.setVisible(true)
	}
}

func (a *appState) scheduleSavePlacement(x, y, width int) {
	a.moveMu.Lock()
	defer a.moveMu.Unlock()

	if time.Now().Before(a.suppressSaveUntil) {
		return
	}
	a.pendingPlacement = &island.Placement{X: x, Y: y, Width: island.ClampWidth(width)}
	if a.saveTimer != nil {
		a.saveTimer.Stop()
	}
	a.saveTimer = time.AfterFunc(250*time.Millisecond, a.flushPosition)
}

func (a *appState) flushPosition() {
	a.moveMu.Lock()
	if a.saveTimer != nil {
		a.saveTimer.Stop()
		a.saveTimer = nil
	}
	pl := a.pendingPlacement
	a.pendingPlacement = nil
	a.moveMu.Unlock()

	if pl != nil && a.posStore != nil {
		_ = a.posStore.SavePlacement(*pl)
	}
}

func (a *appState) quit() {
	a.flushPosition()
	mygo.App.Quit()
}

func (a *appState) buildContextMenu(m *ui.Menu) {
	ctrlLabel := "Show Controls"
	if a.showControls.Peek() {
		ctrlLabel = "Hide Controls"
	}
	m.Item(ctrlLabel).OnClick(a.toggleControls)
	m.Item("Reset to Top Center").OnClick(a.resetPosition)
	m.Item("Hide Island").OnClick(func() { a.setVisible(false) })
	m.Separator()
	m.Item("Quit Floating Spotify Lyrics").OnClick(a.quit)
}

var (
	chevronDownIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" width="16" height="16" fill="none"><path d="M4 6 L8 10 L12 6" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	chevronUpIcon   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" width="16" height="16" fill="none"><path d="M4 10 L8 6 L12 10" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	prevIcon        = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" width="16" height="16" fill="currentColor"><rect x="3" y="3.5" width="1.8" height="9" rx="0.9"/><path d="M12.5 3.5 L5.5 8 L12.5 12.5 Z"/></svg>`))
	nextIcon        = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" width="16" height="16" fill="currentColor"><path d="M3.5 3.5 L10.5 8 L3.5 12.5 Z"/><rect x="11.2" y="3.5" width="1.8" height="9" rx="0.9"/></svg>`))
	playIcon        = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" width="16" height="16" fill="currentColor"><path d="M5 3.5 L12.5 8 L5 12.5 Z"/></svg>`))
	pauseIcon       = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" width="16" height="16" fill="currentColor"><rect x="4" y="3.5" width="2.5" height="9" rx="0.8"/><rect x="9.5" y="3.5" width="2.5" height="9" rx="0.8"/></svg>`))
)

func controlButton[V ui.SVGValue](label string, icon V, width float32, bgAlpha, hoverAlpha, pressAlpha float32, onClick func()) {
	ui.ButtonBase().
		Label(label).
		OnClick(onClick).
		Style(
			s.Width(width), s.Height(20),
			s.Radius(10),
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.RGBA(255, 255, 255, bgAlpha)),
			s.Hover(s.Background(s.RGBA(255, 255, 255, hoverAlpha))),
			s.Pressed(s.Background(s.RGBA(255, 255, 255, pressAlpha))),
			s.Cursor(s.CursorPointer),
		).
		Children(func() {
			ui.Icon(icon).Style(s.Width(11), s.Height(11), s.TextColor(s.RGB(238, 240, 246)))
		})
}

func (a *appState) view() {
	c := ui.Current()
	c.Root().Style(s.Background(s.Transparent))
	if a.startPoll != nil {
		a.startPollOnce.Do(func() {
			a.startPoll(c)
		})
	}

	toggleIcon := ui.NewMemo(func() *ui.SVG {
		if a.showControls.Get() {
			return chevronUpIcon
		}
		return chevronDownIcon
	})
	playPauseIcon := ui.NewMemo(func() *ui.SVG {
		if a.playing.Get() {
			return pauseIcon
		}
		return playIcon
	})

	ui.Column().
		DragWindow().
		OnWindowDoubleClick(a.resetPosition).
		ContextMenu(a.buildContextMenu).
		Style(
			s.Width(s.Fill), s.Height(s.Fill),
			s.Padding(8, 12),
			s.When(a.showControls, s.PaddingBottom(0)),
			s.Gap(4),
			s.Radius(float32(islandCornerRadius(runtime.GOOS))),
			s.Background(s.RGB(12, 13, 16)),
			s.BorderWidth(1), s.BorderStyle(s.Solid), s.BorderColor(s.RGBA(255, 255, 255, 0.10)),
			s.Overflow(s.Clip),
		).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Box().Style(
					s.Width(6), s.Height(6), s.Radius(3),
					s.Background(s.RGB(110, 114, 126)),
					s.When(a.playing, s.Background(s.RGB(30, 215, 96))),
				)
				ui.Text(a.meta).Style(
					s.Grow(1), s.Shrink(1), s.MinWidth(0),
					s.TextColor(s.RGB(156, 162, 174)),
					s.FontSize(10.5),
					s.SingleLine(true), s.Ellipsis("…"), s.Overflow(s.Clip),
				)
				ui.ButtonBase().
					Label("Toggle Playback Controls").
					OnClick(a.toggleControls).
					Style(
						s.Width(20), s.Height(18), s.Radius(8),
						s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.RGBA(255, 255, 255, 0.06)),
						s.Hover(s.Background(s.RGBA(255, 255, 255, 0.14))),
						s.Pressed(s.Background(s.RGBA(255, 255, 255, 0.22))),
						s.Cursor(s.CursorPointer),
					).
					Children(func() {
						ui.Icon(toggleIcon).Style(s.Width(10), s.Height(10), s.TextColor(s.RGB(205, 210, 220)))
					})
			})

			ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Overflow(s.Clip)).Children(func() {
				ui.Text(a.lyric).Style(
					s.Width(s.Fill),
					s.TextColor(s.RGB(248, 250, 252)),
					s.FontSize(12), s.FontWeight(s.Bold),
					s.SingleLine(true), s.Ellipsis("…"), s.Overflow(s.Clip),
				)
				ui.Text(a.next).Style(
					s.Width(s.Fill),
					s.TextColor(s.RGB(128, 134, 146)),
					s.FontSize(10.5),
					s.SingleLine(true), s.Ellipsis("…"), s.Overflow(s.Clip),
				)
			})

			ui.Show(a.showControls, func() {
				ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Gap(0)).Children(func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.RGBA(255, 255, 255, 0.08)))
					ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
						controlButton("Previous", prevIcon, 28, 0.06, 0.14, 0.22, func() {
							go func() { _ = spotify.Control("previous") }()
						})
						controlButton("Play or Pause", playPauseIcon, 36, 0.12, 0.20, 0.28, func() {
							go func() { _ = spotify.Control("playpause") }()
						})
						controlButton("Next", nextIcon, 28, 0.06, 0.14, 0.22, func() {
							go func() { _ = spotify.Control("next") }()
						})
					})
				})
			})
		})
}

func toIslandRect(r mygo.Rectangle) island.Rect {
	return island.Rect{X: r.X, Y: r.Y, Width: r.Width, Height: r.Height}
}

func resolveStartPlacement(store *island.PositionStore) (island.Point, int) {
	primary := mygo.Screen.PrimaryDisplay()
	displays := mygo.Screen.Displays()
	bounds := make([]island.Rect, 0, len(displays))
	for _, d := range displays {
		bounds = append(bounds, toIslandRect(d.Bounds))
	}
	width := island.Width
	var saved *island.Point
	if store != nil {
		if pl, ok := store.LoadPlacement(); ok {
			width = island.ClampWidth(pl.Width)
			saved = &island.Point{X: pl.X, Y: pl.Y}
		}
	}
	pos := island.ResolveInitialPosition(saved, toIslandRect(primary.WorkArea), bounds, width, island.CompactHeight)
	return pos, width
}

func setupTray(state *appState) {
	state.controlsMenuItem = &mygo.MenuItem{
		Label: "Show Controls",
		Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			state.toggleControls()
		},
	}
	state.visibilityMenuItem = &mygo.MenuItem{
		Label: "Hide Island",
		Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			state.toggleVisibility()
		},
	}
	trayMenu := mygo.NewMenu([]*mygo.MenuItem{
		state.controlsMenuItem,
		{
			Label: "Reset to Top Center",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				state.resetPosition()
			},
		},
		state.visibilityMenuItem,
		mygo.Separator(),
		{
			Label: "Quit Floating Spotify Lyrics",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				state.quit()
			},
		},
	})

	if _, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "floating-spotify-lyrics-tray",
		Icon:           trayIcon,
		IconIsTemplate: true,
		ToolTip:        "Floating Spotify Lyrics",
		Menu:           trayMenu,
	}); err != nil {
		log.Printf("tray setup failed: %v", err)
	}
}

//go:embed tray.png
var trayIcon []byte

func unavailablePrompt(err error) (meta, lyric, next string) {
	switch {
	case errors.Is(err, spotify.ErrNotRunning):
		return "Waiting for Spotify", "Play a song to see lyrics", ""
	case errors.Is(err, spotify.ErrPermissionDenied):
		return "Spotify unavailable", "Allow Automation access", "System Settings → Privacy → Automation"
	default:
		return "Spotify unavailable", "Unable to read Spotify playback", ""
	}
}

func shouldDisableFocus(goos string) bool {
	return goos == "windows"
}

func islandCornerRadius(goos string) int {
	if goos == "windows" {
		return island.WindowsCornerRadius
	}
	return island.CornerRadius
}

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	state := newState()
	player := spotify.NewClient()
	syncer := lyrics.NewSyncerWithFetcher(lyrics.NewDefaultFetcher())

	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		state.setVisible(true)
	})
	state.startPoll = func(c *ui.Context) {
		go poll(c, player, syncer, state)
	}

	mygo.App.WhenReady(func() {
		startPos, startWidth := resolveStartPlacement(state.posStore)
		state.win = mygo.NewWindow(mygo.WindowOptions{
			Title:        "Floating Spotify Lyrics",
			Width:        startWidth,
			Height:       island.CompactHeight,
			MinWidth:     island.MinWidth,
			MinHeight:    island.CompactHeight,
			MaxWidth:     island.MaxWidth,
			MaxHeight:    island.CompactHeight,
			Position:     &mygo.Point{X: startPos.X, Y: startPos.Y},
			Frameless:    true,
			Transparent:  true,
			AlwaysOnTop:  true,
			Panel:        true,
			DisableFocus: shouldDisableFocus(runtime.GOOS),
			CornerRadius: islandCornerRadius(runtime.GOOS),
			Content:      ui.View(state.view),
		})
		saveBounds := func() {
			x, y := state.win.Position()
			w, _ := state.win.Size()
			state.scheduleSavePlacement(x, y, w)
		}
		state.win.OnMove(saveBounds)
		state.win.OnResize(saveBounds)
		mygo.App.OnBeforeQuit(func(_ *mygo.QuitEvent) {
			state.flushPosition()
		})

		setupTray(state)
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func poll(c *ui.Context, player *spotify.Client, syncer *lyrics.Syncer, state *appState) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	var trackKey string

	for range ticker.C {
		track, err := player.Current()
		if err != nil {
			syncer.Reset()
			trackKey = ""
			meta, lyric, next := unavailablePrompt(err)
			c.Post(func() {
				state.meta.Set(meta)
				state.lyric.Set(lyric)
				state.next.Set(next)
				state.playing.Set(false)
			})
			continue
		}
		if track.Name == "" {
			syncer.Reset()
			trackKey = ""
			c.Post(func() {
				state.meta.Set("Waiting for Spotify")
				state.lyric.Set("Play a song to see lyrics")
				state.next.Set("")
				state.playing.Set(false)
			})
			continue
		}

		q := lyrics.Query{
			Title:           track.Name,
			Artist:          track.Artist,
			Album:           track.Album,
			DurationSeconds: track.DurationSeconds(),
		}
		key := q.Key()
		var metaUpdate *string
		if key != trackKey {
			trackKey = key
			meta := track.Name
			if track.Artist != "" {
				meta += " · " + track.Artist
			}
			metaUpdate = &meta
			syncer.LoadTrack(q)
		}
		playing := track.State == "playing"

		status, fetchErr := syncer.State()
		var lyric, next string
		switch status {
		case lyrics.StatusSynced:
			_, lyric, next = syncer.At(track.Position)
		case lyrics.StatusLoading:
			lyric = "Fetching lyrics..."
		case lyrics.StatusInstrumental:
			lyric = "Instrumental"
		case lyrics.StatusNotFound:
			lyric = "No synced lyrics found"
		case lyrics.StatusError:
			lyric = "Lyrics unavailable (offline)"
			var rl *lyrics.RateLimitError
			if errors.As(fetchErr, &rl) {
				lyric = "Rate limited by lyrics provider"
			}
		default:
			lyric = "Play a song to see lyrics"
		}

		c.Post(func() {
			if metaUpdate != nil {
				state.meta.Set(*metaUpdate)
			}
			state.playing.Set(playing)
			state.lyric.Set(lyric)
			state.next.Set(next)
		})
	}
}
