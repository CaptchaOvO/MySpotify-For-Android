package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// On a phone the player bar reaches under the system's gesture bar: its
// controls sit just above that inset while its surface fills the strip below
// them, to the screen's edge. The window's root lays its content out above
// the insets, so the bar needs a negative bottom margin to get there; without
// it the whole bar, controls included, stands one inset higher.
func TestPlayerBarReachesUnderTheGestureBar(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]spotify.Track{{ID: "7", Name: "那些你很冒险的梦", Artists: []spotify.Artist{{Name: "林俊杰"}}, Duration: 199000}})
	const w, h, sb = 390, 844, 24
	tt := ui.NewTester(a.view, w, h)
	tt.SetInsets(28, 0, sb, 0)
	tt.Frame()
	r, ok := tt.Find(l10n.T("音量"))
	if !ok {
		t.Fatal("no speaker in the bar")
	}
	bottom := r.Y + r.H
	if bottom > h-sb+0.5 {
		t.Errorf("the speaker's bottom %.1f is under the gesture bar, which starts at %d", bottom, h-sb)
	}
	if bottom < h-sb-24 {
		t.Errorf("the speaker's bottom %.1f stands too high above the gesture bar at %d: the bar doesn't reach under it", bottom, h-sb)
	}
	// The bar's frosted surface fills the strip the system's gesture bar
	// covers, so none of the page shows there: the frame's foot is the bar's
	// own color, the material over the app's background.
	img := tt.Image()
	want := a.pal.bg
	got := img.RGBAAt(w/2, h-2)
	if d := absDiff(got.R, want.R) + absDiff(got.G, want.G) + absDiff(got.B, want.B); d > 24 {
		t.Errorf("the foot of the screen shows %v, not the bar's surface %v", got, want)
	}
}

// The strip behind the status bar is the page's own top, not a band of the
// window's background: the home page's wash fills it up to the screen's edge,
// while the page's top bar keeps its buttons below the system's bar.
func TestPageFillsBehindTheStatusBar(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.homeTint = ui.RGB(120, 60, 220)
	a.homeSections = testSections(2)
	const w, h, st, sb = 390, 844, 28, 24
	tt := ui.NewTester(a.view, w, h)
	tt.SetInsets(st, 0, sb, 0)
	tt.Frame()
	got, bg := tt.Image().RGBAAt(w/2, 2), a.pal.bg
	if got.R == bg.R && got.G == bg.G && got.B == bg.B {
		t.Errorf("the strip behind the status bar is the plain background %v, not the page's wash", got)
	}
	r, ok := tt.Find(l10n.T("菜单"))
	if !ok {
		t.Fatal("no menu button")
	}
	if r.Y < st-0.5 || r.Y+r.H > st+buttonsHeight+0.5 {
		t.Errorf("the menu button is at %+v, not in the bar below the status bar (%d..%d)", r, st, st+buttonsHeight)
	}
}

// Now Playing fills the screen's edges too: its backdrop reaches behind the
// status bar and under the gesture bar, its controls kept clear of both.
func TestNowPlayingFillsBehindTheStatusBar(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]spotify.Track{{ID: "7", Name: "那些你很冒险的梦", Artists: []spotify.Artist{{Name: "林俊杰"}}, Duration: 199000}})
	a.nowPlaying = true
	a.npChangedAt = a.npChangedAt.Add(-2 * npSettle)
	const w, h, st, sb = 390, 844, 28, 24
	tt := ui.NewTester(a.view, w, h)
	tt.SetInsets(st, 0, sb, 0)
	tt.Frame()
	img, bg := tt.Image(), a.pal.bg
	for _, y := range []int{2, h - 2} {
		if got := img.RGBAAt(6, y); got.R == bg.R && got.G == bg.G && got.B == bg.B {
			t.Errorf("y=%d shows the plain background %v, not Now Playing", y, got)
		}
	}
	r, ok := tt.Find(l10n.T("返回"))
	if !ok {
		t.Fatal("no back button")
	}
	if r.Y < st-0.5 {
		t.Errorf("the back button is at %+v, under the status bar", r)
	}
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
