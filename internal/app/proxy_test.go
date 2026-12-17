package app

import (
	"net/http"
	"net/url"
	"testing"

	"vinyl/internal/spotify"
)

// The proxy's field left the settings: a proxy saved before it did still
// takes the app's requests, and the web pages', as the app starts.
func TestProxySetting(t *testing.T) {
	var web []*url.URL
	was := webProxy
	webProxy = func(u *url.URL) { web = append(web, u) }
	defer func() { webProxy = was; spotify.SetProxy(nil) }()
	req, _ := http.NewRequest(http.MethodGet, "https://api-partner.spotify.com/pathfinder/v2/query", nil)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Proxy = "http://127.0.0.1:7890"
	a.applyProxy()
	through, _ := spotify.Proxy(req)
	if through == nil || through.String() != a.settings.Proxy || len(web) != 1 || web[0] == nil || web[0].String() != a.settings.Proxy {
		t.Fatalf("set %q, requests through %v, web pages given %v", a.settings.Proxy, through, web)
	}
}
