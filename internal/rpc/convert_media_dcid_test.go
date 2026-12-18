package rpc

import (
	"testing"

	"github.com/owpengram/owpengram-td/tg"

	"telesrv/internal/domain"
)

// TestWireMediaDCIDProjection pins the media dc_id projection: stored rows keep
// historical dc_ids from earlier deployments, but clients must always see the
// advertised DC so downloads route through the authorized home session instead
// of a second, never-registered media connection (AUTH_KEY_UNREGISTERED loop).
func TestWireMediaDCIDProjection(t *testing.T) {
	defer func(prev int) { mediaWireDCID = prev }(mediaWireDCID)

	mediaWireDCID = 2
	doc, ok := tgDocument(domain.Document{ID: 1, DCID: 1}).(*tg.Document)
	if !ok {
		t.Fatalf("tgDocument returned %T, want *tg.Document", tgDocument(domain.Document{ID: 1, DCID: 1}))
	}
	if doc.DCID != 2 {
		t.Fatalf("tgDocument DCID = %d, want advertised 2", doc.DCID)
	}
	photo, ok := tgPhoto(domain.Photo{ID: 1, DCID: 1, Sizes: []domain.PhotoSize{{Kind: domain.PhotoSizeKindCached, Type: "x"}}}).(*tg.Photo)
	if !ok {
		t.Fatalf("tgPhoto returned %T, want *tg.Photo", tgPhoto(domain.Photo{ID: 1, DCID: 1}))
	}
	if photo.DCID != 2 {
		t.Fatalf("tgPhoto DCID = %d, want advertised 2", photo.DCID)
	}
	chat, ok := tgChatPhoto(domain.Channel{PhotoID: 1, PhotoDCID: 1}).(*tg.ChatPhoto)
	if !ok {
		t.Fatalf("tgChatPhoto returned %T, want *tg.ChatPhoto", tgChatPhoto(domain.Channel{PhotoID: 1, PhotoDCID: 1}))
	}
	if chat.DCID != 2 {
		t.Fatalf("tgChatPhoto DCID = %d, want advertised 2", chat.DCID)
	}

	// With no advertised DC configured (focused unit tests), the stored value
	// passes through unchanged.
	mediaWireDCID = 0
	passthrough, ok := tgDocument(domain.Document{ID: 1, DCID: 1}).(*tg.Document)
	if !ok {
		t.Fatalf("tgDocument passthrough returned %T, want *tg.Document", tgDocument(domain.Document{ID: 1, DCID: 1}))
	}
	if passthrough.DCID != 1 {
		t.Fatalf("tgDocument passthrough DCID = %d, want stored 1", passthrough.DCID)
	}
}
