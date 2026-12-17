package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
)

// drawerKey names the drawer's state in the root's local store.
type drawerKey struct{ open *bool }

// drawerState is where the drawer is: shown at all, open or opening, and
// the offset a finger dragged it to.
type drawerState struct {
	shown  bool
	opened bool
	offset ui.Point
}

func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// drawerLayer is the sidebar as a drawer on a narrow window: it slides in
// over the page from the left, over a dimmed backdrop that closes it, and a
// drag to the left puts it away, as an app's navigation drawer does. It sits
// under Now Playing and over the page.
func (a *app) drawerLayer(c *ui.Context) {
	if !a.narrow(c) {
		a.drawer = false
		return
	}
	st := ui.Local(c.Root(), drawerKey{&a.drawer}, func() drawerState { return drawerState{} })
	if !a.drawer && !st.shown {
		return
	}
	p := a.pal
	w, _ := c.Size()
	width := min(float32(300), w*0.82)
	gone := -width
	born := !st.shown
	if born {
		st.shown, st.opened = true, false
		st.offset = ui.Point{X: gone}
	}
	top, _, bottom, _ := c.SafeArea()
	ui.Overlay(c, func() {
		back := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Modal()
		if back.Clicked() || back.OverlayShortcut(0, ui.KeyEscape) {
			a.drawer = false
		}
		var panel ui.Element
		back.Children(func() {
			panel = ui.Column(c.Key("drawer-panel")).Absolute().Left(0).Top(0).Bottom(0).Width(width).
				Background(p.sidebar).BorderWidth(0, 1, 0, 0).BorderColor(p.hairline).
				Shadow(0, 0, 24, 0, ui.RGBA(0, 0, 0, 0.28)).Role(ui.RoleDialog).Label(l10n.T("菜单")).
				Padding(top, 0, bottom, 0)
			bounds := ui.Rect{X: gone, W: width}
			panel.Draggable(&st.offset, ui.DraggableOptions{Axis: ui.Horizontal, Bounds: &bounds, Rigid: true,
				Snap: ui.Nearest(ui.Point{}, ui.Point{X: gone})})
			panel.Children(func() { a.sidebarBody(c, false) })
		})
		switch {
		case born:
			c.AnimationFrame()
		case !a.drawer:
			st.offset = ui.Point{X: gone}
			st.opened = false
		case !st.opened:
			st.opened = true
			st.offset = ui.Point{}
		case st.offset.X == gone && !panel.Dragging():
			a.drawer = false // dragged away
			st.opened = false
		}
		shown := panel.DragOffset().X
		frac := 1 - absF(shown)/width
		back.Background(ui.RGBA(0, 0, 0, 0.42*max(0, min(1, frac))))
		if !a.drawer && !born && absF(shown) >= width-0.5 {
			st.shown = false
		}
	})
}

// closeDrawer shuts the drawer, as a page opening does: the page it opened
// takes the place of the list it came from.
func (a *app) closeDrawer() { a.drawer = false }

var _ = time.Millisecond
