//go:build !android

package player

// startNative is Android's: elsewhere the page plays, in a web view.
func (w *Web) startNative() bool { return false }

// stopNative is Android's: there is no native player to let go of.
func (w *Web) stopNative() {}

// nativeExec is only reached on Android.
func (w *Web) nativeExec(string) {}
