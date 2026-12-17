package app

import (
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"

	"vinyl/internal/l10n"
	"vinyl/internal/spotify"
)

// playerBarMobile is the player along the foot of a narrow window: the
// cover, what plays and play/pause, over a line that shows and seeks the
// progress. A tap on what plays opens Now Playing, where the other controls
// are.
func (a *app) playerBarMobile(c *ui.Context) {
	p := a.pal
	pl := a.pl
	tr := pl.Current()
	a.tickTimes(c)
	h := a.barH(c)
	edge := ui.Box(c.Key("bottom-edge")).Absolute().Left(0).Right(0).Bottom(0).Height(h).
		Material(glass.ScrollEdge{Hard: true, Bottom: true, Background: p.bg})
	edge.Opacity(edgeShown(edge, a.underBottom))
	ui.Column(c).Absolute().Left(0).Right(0).Bottom(0).Height(h).Children(func() {
		// The line over the bar: how far the song is, and a drag on it seeks.
		ui.Row(c).Padding(7, 10, 0, 10).Children(func() {
			a.scrubber(c.Key("bar-scrub"), &a.barScrub, p.press, p.text.Alpha(0.75), 10, p.accent).Grow(1)
		})
		ui.Row(c).Grow(1).Padding(0, 12, 0, 12).Gap(8).AlignItems(ui.Center).Children(func() {
			if tr == nil {
				ui.Row(c).Grow(1).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(42, 42).Radius(7).Background(p.hover).Center().Children(func() {
						ui.Icon(c, iconNote).Size(16, 16).TextColor(p.faint)
					})
					ui.Text(c, l10n.T("未在播放")).FontSize(13).TextColor(p.muted)
				})
				return
			}
			info := ui.ButtonBase(c.Key("info")).Grow(1).Basis(0).MinWidth(0).Gap(10).AlignItems(ui.Center).FocusRing(false).Label(l10n.T("打开正在播放"))
			info.Children(func() {
				ui.Box(c).Size(42, 42).Shrink(0).Children(func() {
					a.cover(c, tr.Album.PicURL, 120, 42, 7).Shadow(0, 2, 6, 0, p.cardShade)
				})
				ui.Column(c).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, tr.Name).FontSize(13.5).FontWeight(600).SingleLine()
					switch {
					case pl.Loading():
						ui.Text(c, l10n.T("正在缓冲…")).FontSize(11.5).TextColor(p.muted).SingleLine()
					case pl.Err() != "":
						ui.Text(c, pl.Err()).FontSize(11.5).TextColor(p.accent).SingleLine()
					default:
						a.artistLinks(c.Key("by"), tr.Artists, 11.5, p.muted, p.text)
					}
				})
			})
			if info.Clicked() {
				a.nowPlaying = true
			}
			if playButton(c.Key("play"), pl.Playing(), 26, p.text).Clicked() {
				pl.TogglePlay()
			}
			if iconButton(c.Key("next"), iconNext, 21, p.text.Alpha(0.85), l10n.T("下一首")).Clicked() {
				pl.Next()
			}
		})
	})
}

// nowPlayingMobile is Now Playing on a narrow window: the track on top —
// cover, name, the seek line and the controls — over the active pane, the
// lyrics or the queue; the stage fills it whole, with the controls along the
// foot.
func (a *app) nowPlayingMobile(c *ui.Context, tr *spotify.Track, art *artwork, tint, accent ui.Color, w, h float32) {
	pl := a.pl
	top := topBar(c)
	sb := a.safeBottom(c)
	// The top strip: back, and the tabs of the panes.
	ui.Row(c).Height(top).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		ui.Row(c.Key("close-reveal")).Absolute().Top(0).Left(6).Height(top).AlignItems(ui.Center).Children(func() {
			if iconButton(c.Key("close"), iconBack, 18, white.Alpha(0.8), l10n.T("返回")).Clicked() {
				a.nowPlaying = false
			}
		})
		ui.Row(c.Key("tabs")).Gap(2).Children(func() { a.paneTabs(c) })
	})
	pad := float32(18)
	if a.npPane == paneStage {
		// The stage takes the view; the ports are along the foot.
		ui.Column(c).Grow(1).Padding(0, pad, 6+sb, pad).Gap(8).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinHeight(0).Children(func() { a.stage(c, tr, accent) })
			a.nowPlayingControls(c, accent, w)
		})
		return
	}
	// The cover, as big as the window has room for above the controls.
	cover := min(w-2*pad, max(140, h*0.32))
	ui.Column(c).Grow(1).Padding(0, pad, 6+sb, pad).Gap(8).Children(func() {
		ui.Row(c).Justify(ui.Center).Children(func() { a.npCover(c, tr, art, cover) })
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				if r := pl.Radio(); r != "" {
					a.radioChip(c, r)
				}
				ui.Text(c, tr.Name).FontSize(19).FontWeight(700).LetterSpacing(-0.3).SingleLine()
				a.artistLinks(c.Key("by"), tr.Artists, 13.5, white.Alpha(0.6), white)
			})
			a.likeButton(c.Key("like"), tr, 21, white.Alpha(0.7))
			a.nowPlayingSongMenu(c.Key("more"), tr, 21, white.Alpha(0.7), tint).Margin(0, -6, 0, 0)
		})
		a.nowPlayingControls(c, accent, w)
		// The lyrics or the queue, in what is left under the controls.
		ui.Column(c.Key("pane")).Grow(1).Shrink(1).MinHeight(0).Children(func() {
			if a.npPane == paneLyrics {
				a.lyricsPane(c, tr, h)
				return
			}
			a.queuePane(c)
		})
	})
}

// nowPlayingControls is the seek line and the transport of Now Playing on a
// narrow window.
func (a *app) nowPlayingControls(c *ui.Context, accent ui.Color, w float32) {
	pl := a.pl
	a.scrubber(c.Key("np-scrub"), &a.npScrub, white.Alpha(0.18), white.Alpha(0.9), 16, accent.Mix(white, 0.35))
	ui.Row(c).Children(func() {
		ui.Text(c, clock(pl.Position())).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(0.5))
		ui.Spacer(c)
		status := "-" + clock(pl.Duration()-pl.Position())
		if pl.Loading() {
			status = l10n.T("正在缓冲…")
		}
		ui.Text(c, status).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(0.5))
	})
	ui.Row(c).Justify(ui.Center).Padding(6, 0, 0, 0).Children(func() {
		a.transport(c, white, white.Alpha(0.45), a.pal.accent, 26)
	})
}

// playerBarDock is the player bar of a narrow window: the progress runs as
// a thin line along its top edge, the controls sit over the song's name and
// its time, and what plays is beside them with its cover and heart.
func (a *app) playerBarDock(c *ui.Context) {
	p := a.pal
	pl := a.pl
	tr := pl.Current()
	a.tickTimes(c)
	sb := a.safeBottom(c)
	title := ""
	if tr != nil {
		switch {
		case pl.Loading():
			title = l10n.T("正在缓冲…")
		case pl.Err() != "":
			title = pl.Err()
		default:
			title = tr.Name
		}
	}
	// The bar is frosted, as macOS 26's hard scroll edge over the page: what
	// scrolls under it blurs through under the app's background, with a
	// hairline along its top. It reaches past the safe area to the screen's
	// edge, under the system's gesture bar: the root lays its content out
	// above the insets, so only a negative bottom margin takes the material
	// down there, as mygo's BottomBar does; the padding keeps what it holds
	// above them.
	edge := ui.Box(c.Key("bottom-edge")).Absolute().Left(0).Right(0).Bottom(0).Height(playerBarHeight+sb).
		Margin(0, 0, -sb, 0).Material(glass.ScrollEdge{Hard: true, Bottom: true, Background: p.bg})
	edge.Opacity(1)
	ui.Column(c).Absolute().Left(0).Right(0).Bottom(0).Height(playerBarHeight+sb).
		Padding(0, 0, sb, 0).Margin(0, 0, -sb, 0).Children(func() {
		// The progress, a thin line along the top edge of the bar: a drag on
		// it seeks.
		ui.Row(c).Padding(6, 10, 0, 10).Children(func() {
			a.scrubber(c.Key("bar-scrub"), &a.barScrub, p.press, p.text.Alpha(0.75), 12, p.accent).Grow(1)
		})
		ui.Row(c).Grow(1).Padding(0, 12, 0, 12).Gap(10).AlignItems(ui.Center).Children(func() {
			// What plays.
			ui.Row(c).Grow(1).Basis(0).MinWidth(96).Children(func() {
				if tr == nil {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(44, 44).Radius(8).Background(p.hover).Center().Children(func() {
							ui.Icon(c, iconNote).Size(16, 16).TextColor(p.faint)
						})
						ui.Text(c, l10n.T("未在播放")).FontSize(12.5).TextColor(p.muted)
					})
					return
				}
				info := ui.ButtonBase(c.Key("info")).Gap(8).AlignItems(ui.Center).FocusRing(false).Shrink(1).MinWidth(0).Label(l10n.T("打开正在播放"))
				info.Children(func() {
					ui.Box(c).Size(44, 44).Shrink(0).Children(func() {
						a.cover(c, tr.Album.PicURL, 120, 44, 7).Shadow(0, 2, 6, 0, p.cardShade)
					})
					ui.Column(c).Shrink(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, tr.Name).FontSize(13).FontWeight(600).SingleLine()
						switch {
						case pl.Loading():
							ui.Text(c, l10n.T("正在缓冲…")).FontSize(11).TextColor(p.muted).SingleLine()
						case pl.Err() != "":
							ui.Text(c, pl.Err()).FontSize(11).TextColor(p.accent).SingleLine()
						default:
							a.artistLinks(c.Key("by"), tr.Artists, 11, p.muted, p.text)
						}
					})
				})
				if info.Clicked() {
					a.nowPlaying = true
				}
				a.likeButton(c.Key("like"), tr, 16, p.muted).Margin(0, 0, 0, 2).Shrink(0)
			})

			// The controls, over the song's name and its time.
			ui.Column(c).Basis(280).Shrink(1).Gap(1).AlignItems(ui.Stretch).Children(func() {
				a.transport(c, p.text, p.muted, p.accent, 16)
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, clock(pl.Position())).FontSize(10.5).FontFeatures("tnum").TextColor(p.faint).Width(30).TextAlign(ui.End)
					ui.Text(c, title).FontSize(12).FontWeight(600).TextColor(p.text).SingleLine().Grow(1).Shrink(1).MinWidth(0).TextAlign(ui.Center)
					ui.Text(c, clock(pl.Duration())).FontSize(10.5).FontFeatures("tnum").TextColor(p.faint).Width(30)
				})
			})

			// The rest of the controls, as many as fit.
			ui.Row(c).Grow(1).Basis(0).Justify(ui.End).AlignItems(ui.Center).Gap(2).Children(func() {
				lyr := p.muted
				if a.nowPlaying {
					lyr = p.accent
				}
				if iconButton(c.Key("lyrics"), iconLyrics, 16, lyr, lyricsName(tr)).Clicked() && tr != nil {
					a.nowPlaying, a.npPane = true, a.lyricsPaneChosen()
				}
				if iconButton(c.Key("queue"), iconQueue, 16, p.muted, l10n.T("播放队列")).Clicked() && tr != nil {
					a.nowPlaying, a.npPane = true, paneQueue
				}
				a.connectButton(c)
				a.volumeButton(c, p.text.Alpha(0.75))
			})
		})
	})
}
