//go:build android

package player

import (
	"encoding/base64"
	"encoding/json"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"vinyl/internal/player/androidplayer"
)

// startNative starts the Android player in place of the page: the same local
// server, manifests, licence and certificate forwarding, and the same
// bookkeeping of outputs, with the platform's own media stack (ExoPlayer and
// Widevine through MediaDrm) doing what the page's EME did on desktops.
func (w *Web) startNative() bool {
	w.native = true
	androidplayer.OnEvent(w.nativeEvent)
	// Nothing has to load before commands can go: the plugin is registered
	// in the host before Go starts.
	w.once.Do(func() { close(w.ready) })
	go w.run()
	return true
}

// stopNative lets go of the native player when the Web closes.
func (w *Web) stopNative() {
	androidplayer.Release()
}

// nativeEvent takes what the native player reports, as the page reports its
// own through /event.
func (w *Web) nativeEvent(data []byte) {
	var e struct {
		Gen  int     `json:"gen"`
		Type string  `json:"type"`
		T    float64 `json:"t"`
		Msg  string  `json:"msg"`
		Seq  int     `json:"seq"`
	}
	if json.Unmarshal(data, &e) != nil {
		return
	}
	w.deliver(e.Gen, e.Type, time.Duration(e.T*float64(time.Second)), e.Msg, e.Seq)
}

var (
	nativeLoad   = regexp.MustCompile(`^vinyl\.load\((\d+)`)
	nativePlay   = regexp.MustCompile(`^vinyl\.play\((\d+)`)
	nativePause  = regexp.MustCompile(`^vinyl\.pause\((\d+)`)
	nativeSeek   = regexp.MustCompile(`^vinyl\.seek\((\d+),([-0-9.eE+]+)\)`)
	nativeRate   = regexp.MustCompile(`^vinyl\.rate\((\d+),([-0-9.eE+]+)\)`)
	nativeUnload = regexp.MustCompile(`^vinyl\.unload\((\d+)\)`)
	nativeVolume = regexp.MustCompile(`^vinyl\.volume\(([-0-9.eE+]+)\)`)
)

// nativeExec does to the native player what the page would do for a command
// the player sends it. Commands the native player has no part for yet —
// crossfade, the equalizer, normalization, what the system's media panel
// shows — do nothing.
func (w *Web) nativeExec(js string) {
	call := func(method string, args map[string]any) {
		if err := androidplayer.Call(method, args); err != nil {
			log.Printf("player: native %s: %v", method, err)
		}
	}
	gen := func(re *regexp.Regexp) (int, bool) {
		m := re.FindStringSubmatch(js)
		if m == nil {
			return 0, false
		}
		g, err := strconv.Atoi(m[1])
		return g, err == nil
	}
	switch {
	case strings.HasPrefix(js, "vinyl.load("):
		g, ok := gen(nativeLoad)
		if !ok {
			return
		}
		o := w.out(g)
		if o == nil {
			return
		}
		base := "http://" + w.addr
		args := map[string]any{
			"gen":        g,
			"licenseUrl": base + "/license?gen=" + strconv.Itoa(g),
			"certUrl":    base + "/cert?gen=" + strconv.Itoa(g),
		}
		// The track's metadata, if the player told it: the media item is made
		// with it, so the system's media panel has the title from the start.
		if info, ok := androidplayer.Pending(); ok {
			args["hasMeta"] = true
			args["title"] = info.Title
			args["artist"] = info.Artist
			args["album"] = info.Album
			args["durationMs"] = info.Duration.Milliseconds()
			if len(info.Artwork) > 0 {
				args["artwork"] = base64.StdEncoding.EncodeToString(info.Artwork)
			}
		}
		if o.file {
			args["hls"] = false
			args["url"] = base + "/m/" + strconv.Itoa(g) + "/0"
		} else {
			args["hls"] = true
			args["url"] = base + "/m/" + strconv.Itoa(g) + "/track.m3u8"
		}
		call("load", args)
	case strings.HasPrefix(js, "vinyl.play("):
		if g, ok := gen(nativePlay); ok {
			call("play", map[string]any{"gen": g})
		}
	case strings.HasPrefix(js, "vinyl.pause("):
		if g, ok := gen(nativePause); ok {
			call("pause", map[string]any{"gen": g})
		}
	case strings.HasPrefix(js, "vinyl.seek("):
		m := nativeSeek.FindStringSubmatch(js)
		if m == nil {
			return
		}
		g, _ := strconv.Atoi(m[1])
		secs, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			return
		}
		call("seek", map[string]any{"gen": g, "ms": int64(secs * 1000)})
	case strings.HasPrefix(js, "vinyl.rate("):
		m := nativeRate.FindStringSubmatch(js)
		if m == nil {
			return
		}
		g, _ := strconv.Atoi(m[1])
		r, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			return
		}
		call("rate", map[string]any{"gen": g, "rate": r})
	case strings.HasPrefix(js, "vinyl.unload("):
		if g, ok := gen(nativeUnload); ok {
			call("unload", map[string]any{"gen": g})
		}
	case strings.HasPrefix(js, "vinyl.volume("):
		m := nativeVolume.FindStringSubmatch(js)
		if m == nil {
			return
		}
		v, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			return
		}
		call("volume", map[string]any{"volume": v})
	}
}
