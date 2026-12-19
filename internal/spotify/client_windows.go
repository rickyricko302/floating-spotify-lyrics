//go:build windows

package spotify

import (
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	modCombase = syscall.NewLazyDLL("combase.dll")

	procRoInitialize             = modCombase.NewProc("RoInitialize")
	procRoUninitialize           = modCombase.NewProc("RoUninitialize")
	procRoGetActivationFactory   = modCombase.NewProc("RoGetActivationFactory")
	procWindowsCreateString      = modCombase.NewProc("WindowsCreateString")
	procWindowsDeleteString      = modCombase.NewProc("WindowsDeleteString")
	procWindowsGetStringRawBuffer = modCombase.NewProc("WindowsGetStringRawBuffer")
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	iidIAsyncInfo = guid{0x00000036, 0x0000, 0x0000, [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	// IGlobalSystemMediaTransportControlsSessionManagerStatics {2050c4ee-11a0-57de-aed7-c97c70338245}
	iidGSMTCManagerStatics = guid{0x2050c4ee, 0x11a0, 0x57de, [8]byte{0xae, 0xd7, 0xc9, 0x7c, 0x70, 0x33, 0x82, 0x45}}
)

const (
	roInitMultithreaded = 1
	sOK                 = 0
	sFalse              = 1
	rpcEChangedMode     = 0x80010106

	asyncTimeout = 3 * time.Second
)

func nativePtr(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

func hresultFailed(hr uintptr) bool {
	return int32(uint32(hr)) < 0
}

//go:uintptrescapes
func comCall(obj uintptr, index int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(nativePtr(obj))
	fn := *(*uintptr)(unsafe.Add(nativePtr(vtbl), index*int(unsafe.Sizeof(uintptr(0)))))
	var a [16]uintptr
	a[0] = obj
	n := copy(a[1:], args)
	r, _, _ := syscall.SyscallN(fn, a[:n+1]...)
	return r
}

func comRelease(obj uintptr) {
	if obj != 0 {
		comCall(obj, 2)
	}
}

func comQueryInterface(obj uintptr, iid *guid) (uintptr, error) {
	if obj == 0 {
		return 0, fmt.Errorf("nil COM object")
	}
	var out uintptr
	hr := comCall(obj, 0, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if hresultFailed(hr) || out == 0 {
		return 0, fmt.Errorf("QueryInterface failed (HRESULT %#08x)", uint32(hr))
	}
	return out, nil
}

func createHString(s string) (uintptr, error) {
	u := utf16.Encode([]rune(s))
	if len(u) == 0 {
		return 0, nil
	}
	var h uintptr
	hr, _, _ := procWindowsCreateString.Call(
		uintptr(unsafe.Pointer(&u[0])),
		uintptr(len(u)),
		uintptr(unsafe.Pointer(&h)),
	)
	if hresultFailed(hr) {
		return 0, fmt.Errorf("WindowsCreateString failed (HRESULT %#08x)", uint32(hr))
	}
	return h, nil
}

func deleteHString(h uintptr) {
	if h != 0 {
		_, _, _ = procWindowsDeleteString.Call(h)
	}
}

func readAndDeleteHString(h uintptr) string {
	if h == 0 {
		return ""
	}
	defer deleteHString(h)
	var length uint32
	buf, _, _ := procWindowsGetStringRawBuffer.Call(h, uintptr(unsafe.Pointer(&length)))
	if buf == 0 || length == 0 {
		return ""
	}
	units := unsafe.Slice((*uint16)(nativePtr(buf)), length)
	return string(utf16.Decode(units))
}

func withWinRT(fn func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procRoInitialize.Call(roInitMultithreaded)
	code := uint32(hr)
	switch code {
	case sOK, sFalse:
		defer procRoUninitialize.Call()
	case rpcEChangedMode:
		// Thread already initialized in STA; WinRT calls remain valid on this thread.
	default:
		if hresultFailed(hr) {
			return fmt.Errorf("RoInitialize failed (HRESULT %#08x)", code)
		}
	}
	return fn()
}

func waitAsync(op uintptr, getResults func(op uintptr) error) error {
	if op == 0 {
		return fmt.Errorf("nil IAsyncOperation")
	}
	defer comRelease(op)

	asyncInfo, err := comQueryInterface(op, &iidIAsyncInfo)
	if err != nil {
		return err
	}
	defer func() {
		comCall(asyncInfo, 10) // IAsyncInfo::Close
		comRelease(asyncInfo)
	}()

	deadline := time.Now().Add(asyncTimeout)
	for {
		var status uint32
		hr := comCall(asyncInfo, 7, uintptr(unsafe.Pointer(&status))) // IAsyncInfo::get_Status
		if hresultFailed(hr) {
			return fmt.Errorf("IAsyncInfo::Status failed (HRESULT %#08x)", uint32(hr))
		}
		switch status {
		case 0: // Started
			if time.Now().After(deadline) {
				return fmt.Errorf("WinRT async operation timed out")
			}
			time.Sleep(10 * time.Millisecond)
		case 1: // Completed
			return getResults(op)
		default: // 2 Canceled, 3 Error
			var errCode int32
			_ = comCall(asyncInfo, 8, uintptr(unsafe.Pointer(&errCode)))
			return fmt.Errorf("WinRT async operation failed (status=%d, error=%#08x)", status, uint32(errCode))
		}
	}
}

func waitAsyncPtr(op uintptr) (uintptr, error) {
	var res uintptr
	err := waitAsync(op, func(op uintptr) error {
		hr := comCall(op, 8, uintptr(unsafe.Pointer(&res))) // IAsyncOperation::GetResults
		if hresultFailed(hr) {
			return fmt.Errorf("GetResults failed (HRESULT %#08x)", uint32(hr))
		}
		return nil
	})
	return res, err
}

func waitAsyncBool(op uintptr) (bool, error) {
	var res byte
	err := waitAsync(op, func(op uintptr) error {
		hr := comCall(op, 8, uintptr(unsafe.Pointer(&res))) // IAsyncOperation<boolean>::GetResults
		if hresultFailed(hr) {
			return fmt.Errorf("GetResults failed (HRESULT %#08x)", uint32(hr))
		}
		return nil
	})
	return res != 0, err
}

func requestSessionManager() (uintptr, error) {
	classID, err := createHString("Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager")
	if err != nil {
		return 0, err
	}
	defer deleteHString(classID)

	var factory uintptr
	hr, _, _ := procRoGetActivationFactory.Call(
		classID,
		uintptr(unsafe.Pointer(&iidGSMTCManagerStatics)),
		uintptr(unsafe.Pointer(&factory)),
	)
	if hresultFailed(hr) || factory == 0 {
		return 0, fmt.Errorf("RoGetActivationFactory(SessionManager) failed (HRESULT %#08x)", uint32(hr))
	}
	defer comRelease(factory)

	var op uintptr
	hr = comCall(factory, 6, uintptr(unsafe.Pointer(&op))) // RequestAsync
	if hresultFailed(hr) {
		return 0, fmt.Errorf("SessionManager.RequestAsync failed (HRESULT %#08x)", uint32(hr))
	}
	return waitAsyncPtr(op)
}

func sessionAppID(session uintptr) string {
	var h uintptr
	hr := comCall(session, 6, uintptr(unsafe.Pointer(&h))) // get_SourceAppUserModelId
	if hresultFailed(hr) {
		return ""
	}
	return readAndDeleteHString(h)
}

func sessionPlaybackStatus(session uintptr) (int32, error) {
	var info uintptr
	hr := comCall(session, 9, uintptr(unsafe.Pointer(&info))) // GetPlaybackInfo
	if hresultFailed(hr) || info == 0 {
		return 0, fmt.Errorf("GetPlaybackInfo failed (HRESULT %#08x)", uint32(hr))
	}
	defer comRelease(info)

	var status int32
	hr = comCall(info, 7, uintptr(unsafe.Pointer(&status))) // get_PlaybackStatus
	if hresultFailed(hr) {
		return 0, fmt.Errorf("get_PlaybackStatus failed (HRESULT %#08x)", uint32(hr))
	}
	return status, nil
}

// findSpotifySession locates an active Spotify SMTC session. Caller must comRelease the returned pointer.
func findSpotifySession() (uintptr, error) {
	mgr, err := requestSessionManager()
	if err != nil {
		return 0, err
	}
	defer comRelease(mgr)

	var current uintptr
	if hr := comCall(mgr, 6, uintptr(unsafe.Pointer(&current))); !hresultFailed(hr) && current != 0 {
		if IsSpotifyAppUserModelID(sessionAppID(current)) {
			return current, nil
		}
		comRelease(current)
	}

	var list uintptr
	hr := comCall(mgr, 7, uintptr(unsafe.Pointer(&list))) // GetSessions
	if hresultFailed(hr) || list == 0 {
		return 0, ErrNotRunning
	}
	defer comRelease(list)

	var count uint32
	hr = comCall(list, 7, uintptr(unsafe.Pointer(&count))) // IVectorView::get_Size
	if hresultFailed(hr) || count == 0 {
		return 0, ErrNotRunning
	}

	var fallback uintptr
	for i := uint32(0); i < count; i++ {
		var sess uintptr
		if hr := comCall(list, 6, uintptr(i), uintptr(unsafe.Pointer(&sess))); hresultFailed(hr) || sess == 0 {
			continue
		}
		if !IsSpotifyAppUserModelID(sessionAppID(sess)) {
			comRelease(sess)
			continue
		}
		if status, err := sessionPlaybackStatus(sess); err == nil && status == 4 {
			if fallback != 0 {
				comRelease(fallback)
			}
			return sess, nil
		}
		if fallback == 0 {
			fallback = sess
		} else {
			comRelease(sess)
		}
	}
	if fallback != 0 {
		return fallback, nil
	}
	return 0, ErrNotRunning
}

const unixEpochFiletimeTicks = 116444736000000000

func filetimeTicksToTime(ticks int64) time.Time {
	if ticks < unixEpochFiletimeTicks {
		return time.Time{}
	}
	ft := syscall.Filetime{
		LowDateTime:  uint32(ticks),
		HighDateTime: uint32(uint64(ticks) >> 32),
	}
	return time.Unix(0, ft.Nanoseconds())
}

func readMediaProperties(session uintptr) (title, artist, album string, err error) {
	var op uintptr
	hr := comCall(session, 7, uintptr(unsafe.Pointer(&op))) // TryGetMediaPropertiesAsync
	if hresultFailed(hr) {
		return "", "", "", fmt.Errorf("TryGetMediaPropertiesAsync failed (HRESULT %#08x)", uint32(hr))
	}
	props, err := waitAsyncPtr(op)
	if err != nil {
		return "", "", "", err
	}
	if props == 0 {
		return "", "", "", nil
	}
	defer comRelease(props)

	var hTitle, hArtist, hAlbum uintptr
	if !hresultFailed(comCall(props, 6, uintptr(unsafe.Pointer(&hTitle)))) {
		title = readAndDeleteHString(hTitle)
	}
	if !hresultFailed(comCall(props, 9, uintptr(unsafe.Pointer(&hArtist)))) {
		artist = readAndDeleteHString(hArtist)
	}
	if !hresultFailed(comCall(props, 10, uintptr(unsafe.Pointer(&hAlbum)))) {
		album = readAndDeleteHString(hAlbum)
	}
	return title, artist, album, nil
}

func readTimeline(session uintptr) (pos, dur time.Duration, lastUpdated time.Time) {
	var tl uintptr
	hr := comCall(session, 8, uintptr(unsafe.Pointer(&tl))) // GetTimelineProperties
	if hresultFailed(hr) || tl == 0 {
		return 0, 0, time.Time{}
	}
	defer comRelease(tl)

	var startTicks, endTicks, posTicks, updatedTicks int64
	_ = comCall(tl, 6, uintptr(unsafe.Pointer(&startTicks)))   // get_StartTime
	_ = comCall(tl, 7, uintptr(unsafe.Pointer(&endTicks)))     // get_EndTime
	_ = comCall(tl, 10, uintptr(unsafe.Pointer(&posTicks)))    // get_Position
	_ = comCall(tl, 11, uintptr(unsafe.Pointer(&updatedTicks))) // get_LastUpdatedTime

	durTicks := endTicks - startTicks
	if durTicks < 0 {
		durTicks = 0
	}
	relPosTicks := posTicks - startTicks
	if relPosTicks < 0 {
		relPosTicks = 0
	}
	return time.Duration(relPosTicks) * 100 * time.Nanosecond,
		time.Duration(durTicks) * 100 * time.Nanosecond,
		filetimeTicksToTime(updatedTicks)
}

func (c *Client) Current() (Track, error) {
	var track Track
	err := withWinRT(func() error {
		session, err := findSpotifySession()
		if err != nil {
			return err
		}
		defer comRelease(session)

		status, err := sessionPlaybackStatus(session)
		if err != nil {
			return err
		}
		state, active := SMTCPlaybackState(status)
		if !active {
			return nil
		}

		title, artist, album, err := readMediaProperties(session)
		if err != nil {
			return err
		}
		if title == "" {
			return nil
		}

		pos, dur, lastUpdated := readTimeline(session)
		track = Track{
			Name:     title,
			Artist:   artist,
			Album:    album,
			State:    state,
			Position: InterpolatePosition(pos, dur, lastUpdated, time.Now(), state == "playing"),
			Duration: dur.Milliseconds(),
		}
		return nil
	})
	if err != nil {
		return Track{}, err
	}
	return track, nil
}

func Control(action string) error {
	var slot int
	switch action {
	case "playpause":
		slot = 20 // TryTogglePlayPauseAsync
	case "next":
		slot = 16 // TrySkipNextAsync
	case "previous":
		slot = 17 // TrySkipPreviousAsync
	default:
		return fmt.Errorf("unsupported Spotify action %q", action)
	}

	return withWinRT(func() error {
		session, err := findSpotifySession()
		if err != nil {
			return err
		}
		defer comRelease(session)

		var op uintptr
		hr := comCall(session, slot, uintptr(unsafe.Pointer(&op)))
		if hresultFailed(hr) {
			return fmt.Errorf("Spotify SMTC %s failed (HRESULT %#08x)", action, uint32(hr))
		}
		_, err = waitAsyncBool(op)
		return err
	})
}
