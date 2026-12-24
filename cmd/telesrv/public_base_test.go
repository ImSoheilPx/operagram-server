package main

import (
	"testing"

	"telesrv/internal/config"
	"telesrv/internal/links"
	"telesrv/internal/maptiles"
)

// OperaGram's code default public address is its own live domain. A config
// where the operator set TELESRV_PUBLIC_BASE_URL (and TELESRV_PUBLIC_WEB_BASE_URL)
// to those values must still advertise the built-in mini apps, map tiles,
// terms pages and web client; an install that never set them keeps the
// upstream "code default means unset" behaviour.
func TestPublicBaseDefaultNeedsExplicitSetting(t *testing.T) {
	explicit := config.Config{
		PublicBaseURL:            links.DefaultPublicBaseURL,
		PublicBaseURLExplicit:    true,
		PublicWebBaseURL:         links.DefaultWebBaseURL,
		PublicWebBaseURLExplicit: true,
		PublicLinkWebAddr:        "127.0.0.1:2401",
		BuiltinMiniAppsEnabled:   true,
		MapTilesEnabled:          true,
	}
	if got := miniAppsPublicBaseURL(explicit); got != links.DefaultPublicBaseURL {
		t.Fatalf("explicit mini app base = %q, want %q", got, links.DefaultPublicBaseURL)
	}
	wantTiles := links.DefaultPublicBaseURL + maptiles.PathTemplate
	if got := mapTilePublicURL(explicit); got != wantTiles {
		t.Fatalf("explicit map tile URL = %q, want %q", got, wantTiles)
	}
	if got := termsPublicBaseURL(explicit); got != links.DefaultPublicBaseURL {
		t.Fatalf("explicit terms base = %q, want %q", got, links.DefaultPublicBaseURL)
	}
	if got := langPackWebClientURL(explicit); got != links.DefaultWebBaseURL {
		t.Fatalf("explicit web client URL = %q, want %q", got, links.DefaultWebBaseURL)
	}

	implicit := explicit
	implicit.PublicBaseURLExplicit = false
	implicit.PublicWebBaseURLExplicit = false
	if got := miniAppsPublicBaseURL(implicit); got != "" {
		t.Fatalf("default mini app base = %q, want empty", got)
	}
	if got := mapTilePublicURL(implicit); got != "" {
		t.Fatalf("default map tile URL = %q, want empty", got)
	}
	if got := termsPublicBaseURL(implicit); got != "" {
		t.Fatalf("default terms base = %q, want empty", got)
	}
	if got := langPackWebClientURL(implicit); got != "" {
		t.Fatalf("default web client URL = %q, want empty", got)
	}
}
