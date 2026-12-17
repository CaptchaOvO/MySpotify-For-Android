// Package androidplayer is the Android player: the platform's own media
// stack, ExoPlayer with Widevine through MediaDrm, doing what the page's EME
// does on desktops. Its Kotlin is in android/, named by mygo-plugin.json,
// and plays the same local server player's tracks the page played: the same
// manifests, the same /license and /cert URLs, the same events.
//
// It also puts what plays in the Android system's media panel — the media
// notification, the lock screen and the headset's buttons — a MediaSession
// that the app's mygo.NowPlaying calls reach through this package, where
// mygo itself has none on phones.
package androidplayer

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// pluginID is the id in mygo-plugin.json.
const pluginID = "vinylplayer"

func available() bool { return mygo.Native(pluginID).Available() }

// Call calls a method of the native player and waits for its answer.
func Call(method string, args map[string]any) error {
	return mygo.Native(pluginID).Call(context.Background(), method, args, nil)
}

// OnEvent hears what the native player reports, as JSON, on the main thread.
func OnEvent(fn func(data []byte)) (off func()) {
	return mygo.Native(pluginID).On("event", fn)
}

// Release stops the native player and lets go of it. It does not wait: it is
// called while the Web closes, which can be on the main goroutine.
func Release() {
	go func() {
		_ = Call("release", nil)
	}()
}

// NowPlaying is what the system's media panel shows, as the app tells it.
type NowPlaying struct {
	Title, Artist, Album string
	Artwork              []byte // JPEG or PNG, or nil
	Duration             time.Duration
}

// pending is the track last told, for the load that follows: what the
// plugin builds the ExoPlayer media item from, its cover included.
var pending struct {
	sync.Mutex
	info NowPlaying
	ok   bool
}

// SetNowPlaying shows info in the system's media panel, and keeps it for the
// next load. On desktops, and before the plugin is there, it does nothing.
func SetNowPlaying(info NowPlaying) {
	pending.Lock()
	pending.info, pending.ok = info, true
	pending.Unlock()
	if !available() {
		return
	}
	args := map[string]any{
		"title":      info.Title,
		"artist":     info.Artist,
		"album":      info.Album,
		"durationMs": info.Duration.Milliseconds(),
	}
	if len(info.Artwork) > 0 {
		args["artwork"] = base64.StdEncoding.EncodeToString(info.Artwork)
	}
	go func() {
		if err := Call("meta", args); err != nil {
			// Log once would do; the player logs what the plugin answers.
			_ = err
		}
	}()
}

// ClearNowPlaying takes the track off the system's media panel.
func ClearNowPlaying() {
	pending.Lock()
	pending.ok = false
	pending.Unlock()
	if !available() {
		return
	}
	go func() { _ = Call("meta", map[string]any{"clear": true}) }()
}

// Pending returns the track last told, for a load: its metadata travels in
// the load call, so that the media item is made with it.
func Pending() (NowPlaying, bool) {
	pending.Lock()
	defer pending.Unlock()
	return pending.info, pending.ok
}

// OnCommand hears what the system asked to do with what plays: "play",
// "pause", "next", "prev" or "seek", with where to seek to. On desktops it
// does nothing and returns a no-op.
func OnCommand(fn func(cmd string, pos time.Duration)) (off func()) {
	if !available() {
		return func() {}
	}
	return mygo.Native(pluginID).On("command", func(data []byte) {
		var e struct {
			Cmd   string  `json:"cmd"`
			PosMs float64 `json:"posMs"`
		}
		if json.Unmarshal(data, &e) != nil || e.Cmd == "" {
			return
		}
		fn(e.Cmd, time.Duration(e.PosMs*float64(time.Millisecond)))
	})
}
