package rpc

import (
	"context"
	"testing"

	"github.com/owpengram/owpengram-td/bin"
	"github.com/owpengram/owpengram-td/clock"
	"github.com/owpengram/owpengram-td/tg"
	"go.uber.org/zap/zaptest"

	appusers "telesrv/internal/app/users"
	"telesrv/internal/domain"
	"telesrv/internal/store/memory"
)

func TestAccountUpdateEmojiStatusPersistsDocument(t *testing.T) {
	ctx := context.Background()
	userStore := memory.NewUserStore()
	owner, err := userStore.Create(ctx, domain.User{AccessHash: 21, Phone: "15550003211", FirstName: "Owner", PremiumUntil: 2_000_000_000})
	if err != nil {
		t.Fatalf("create owner: %v", err)
	}
	router := New(Config{}, Deps{Users: appusers.NewService(userStore)}, zaptest.NewLogger(t), clock.System)

	ok, err := router.onAccountUpdateEmojiStatus(WithUserID(ctx, owner.ID), &tg.EmojiStatus{DocumentID: 5368324170671202286})
	if err != nil || !ok {
		t.Fatalf("update emoji status = ok %v err %v, want true/nil", ok, err)
	}
	saved, found, err := userStore.ByID(ctx, owner.ID)
	if err != nil || !found {
		t.Fatalf("load saved user found=%v err=%v", found, err)
	}
	if saved.EmojiStatus().DocumentID != 5368324170671202286 {
		t.Fatalf("saved emoji status = %+v", saved.EmojiStatus())
	}

	// Clear.
	ok, err = router.onAccountUpdateEmojiStatus(WithUserID(ctx, owner.ID), &tg.EmojiStatusEmpty{})
	if err != nil || !ok {
		t.Fatalf("clear emoji status = ok %v err %v, want true/nil", ok, err)
	}
}

// Wearing an owned unique Star Gift as the emoji status (inputEmojiStatusCollectible):
// accepted for the owner with the gift's collectible snapshot persisted, refused
// for someone else's gift.
func TestAccountUpdateCollectibleEmojiStatus(t *testing.T) {
	ctx := context.Background()
	userStore := memory.NewUserStore()
	owner, err := userStore.Create(ctx, domain.User{AccessHash: 23, Phone: "15550003213", FirstName: "Owner", PremiumUntil: 2_000_000_000})
	if err != nil {
		t.Fatalf("create owner: %v", err)
	}
	other, err := userStore.Create(ctx, domain.User{AccessHash: 24, Phone: "15550003214", FirstName: "Other", PremiumUntil: 2_000_000_000})
	if err != nil {
		t.Fatalf("create other: %v", err)
	}
	gift := collectibleEmojiTestGift(owner.ID)
	gifts := &collectibleEmojiGiftService{gifts: map[int64]domain.UniqueStarGift{gift.ID: gift}}
	router := New(Config{}, Deps{Users: appusers.NewService(userStore), Gifts: gifts}, zaptest.NewLogger(t), clock.System)

	// Someone else cannot wear the owner's gift.
	if _, err := router.onAccountUpdateEmojiStatus(WithUserID(ctx, other.ID), &tg.InputEmojiStatusCollectible{CollectibleID: gift.ID}); tgErrType(err) != "COLLECTIBLE_INVALID" {
		t.Fatalf("foreign gift: err = %v (type %s), want COLLECTIBLE_INVALID", err, tgErrType(err))
	}

	ok, err := router.onAccountUpdateEmojiStatus(WithUserID(ctx, owner.ID), &tg.InputEmojiStatusCollectible{CollectibleID: gift.ID})
	if err != nil || !ok {
		t.Fatalf("owner wear gift = ok %v err %v, want true/nil", ok, err)
	}
	saved, _, _ := userStore.ByID(ctx, owner.ID)
	status := saved.EmojiStatus()
	if status.Collectible.CollectibleID != gift.ID || status.DocumentID != 7101 || status.Collectible.PatternDocumentID != 7201 || status.Collectible.Slug != "PlushPepe-1" {
		t.Fatalf("saved collectible status = %+v", status)
	}
	if status.Collectible.Valid() != true || !status.Valid() {
		t.Fatalf("saved collectible status invalid: %+v", status)
	}

	// The collectible statuses list advertises the owned gift and honours the hash.
	uctx := WithUserID(ctx, owner.ID)
	class, err := router.onAccountGetCollectibleEmojiStatuses(uctx, 0)
	if err != nil {
		t.Fatalf("getCollectibleEmojiStatuses: %v", err)
	}
	list, ok := class.(*tg.AccountEmojiStatuses)
	if !ok || len(list.Statuses) != 1 {
		t.Fatalf("collectible statuses = %T %+v", class, class)
	}
	if _, ok := list.Statuses[0].(*tg.EmojiStatusCollectible); !ok {
		t.Fatalf("collectible status type = %T", list.Statuses[0])
	}
	if _, ok := mustGetCollectibleStatuses(t, router, uctx, list.Hash).(*tg.AccountEmojiStatusesNotModified); !ok {
		t.Fatalf("same hash must answer notModified, got %T", mustGetCollectibleStatuses(t, router, uctx, list.Hash))
	}
}

func mustGetCollectibleStatuses(t *testing.T, router *Router, uctx context.Context, hash int64) tg.AccountEmojiStatusesClass {
	t.Helper()
	out, err := router.onAccountGetCollectibleEmojiStatuses(uctx, hash)
	if err != nil {
		t.Fatalf("getCollectibleEmojiStatuses(%d): %v", hash, err)
	}
	return out
}

// The wire path: a client sends account.updateEmojiStatus with a plain
// emojiStatus#e7ff068a, wrapped or not, at the layers the apps announce.
func TestAccountUpdateEmojiStatusWireDispatch(t *testing.T) {
	ctx := context.Background()
	userStore := memory.NewUserStore()
	owner, err := userStore.Create(ctx, domain.User{AccessHash: 22, Phone: "15550003212", FirstName: "Owner", PremiumUntil: 2_000_000_000})
	if err != nil {
		t.Fatalf("create owner: %v", err)
	}
	router := New(Config{}, Deps{Users: appusers.NewService(userStore)}, zaptest.NewLogger(t), clock.System)
	uctx := WithUserID(ctx, owner.ID)

	for _, layer := range []int{0, 225, 233, 237} {
		var query bin.Object = &tg.AccountUpdateEmojiStatusRequest{EmojiStatus: &tg.EmojiStatus{DocumentID: 5368324170671202286}}
		if layer != 0 {
			query = &tg.InvokeWithLayerRequest{Layer: layer, Query: &tg.InitConnectionRequest{
				APIID: 123, DeviceModel: "d", SystemVersion: "1", AppVersion: "1", SystemLangCode: "en", LangPack: "en", LangCode: "en", Query: query,
			}}
		}
		var b bin.Buffer
		if err := query.Encode(&b); err != nil {
			t.Fatalf("layer %d encode: %v", layer, err)
		}
		out, err := router.Dispatch(uctx, [8]byte{9}, 7, &b)
		if err != nil {
			t.Fatalf("layer %d dispatch: %v (type %s)", layer, err, tgErrType(err))
		}
		t.Logf("layer %d ok: %T", layer, out)
		if saved, _, _ := userStore.ByID(ctx, owner.ID); saved.EmojiStatus().DocumentID != 5368324170671202286 {
			t.Fatalf("layer %d saved emoji status = %+v", layer, saved.EmojiStatus())
		}
	}
}
