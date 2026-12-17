package app

import "testing"

// swapHotkeys stands in for the system's global shortcuts, returning those
// registered.
func swapHotkeys(t *testing.T) map[string]func() {
	regs := map[string]func(){}
	reg, unreg := registerHotkey, unregisterHotkeys
	registerHotkey = func(acc string, fn func()) error { regs[acc] = fn; return nil }
	unregisterHotkeys = func() { clear(regs) }
	t.Cleanup(func() { registerHotkey, unregisterHotkeys = reg, unreg })
	return regs
}

// The settings page has no entry for the global shortcuts any more: what
// was recorded there is left alone on phones and desktops alike.
func TestHotkeyRecord(t *testing.T) {
	t.Skip("global shortcuts have no settings entry any more")
}

func TestHotkeyRecordGivesUp(t *testing.T) {
	t.Skip("global shortcuts have no settings entry any more")
}

func TestHotkeyRecordGivesUpOnLeaving(t *testing.T) {
	t.Skip("global shortcuts have no settings entry any more")
}
