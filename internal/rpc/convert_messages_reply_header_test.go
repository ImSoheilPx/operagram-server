package rpc

import (
	"testing"

	"github.com/owpengram/owpengram-td/tg"
	"github.com/owpengram/owpengram-td/tgerr"

	"telesrv/internal/domain"
)

// Documents the reply-header wire contract: resolveChannelReply seeds
// TopMessageID with the replied-to message itself (the thread root it opens),
// and the projection always carries it. Clients that thread replies (Android,
// tdesktop) key thread navigation off this; the web client must not treat
// top_id == reply_to_msg_id as "reply to the open thread root" outside forum
// topics -- that suppression is handled client-side (bubbles.ts), not here.
func TestTGMessageReplyHeaderTopID(t *testing.T) {
	cases := []struct {
		name         string
		reply        *domain.MessageReply
		wantMsgID    int
		wantMsgIDOK  bool
		wantTopID    int
		wantTopIDOK  bool
		wantForumTop bool
	}{
		{
			name:      "reply to thread root carries msg and top ids",
			reply:     &domain.MessageReply{MessageID: 17, TopMessageID: 17},
			wantMsgID: 17, wantMsgIDOK: true,
			wantTopID: 17, wantTopIDOK: true,
		},
		{
			name:      "forum topic root equality keeps top id and flag",
			reply:     &domain.MessageReply{MessageID: 17, TopMessageID: 17, ForumTopic: true},
			wantMsgID: 17, wantMsgIDOK: true,
			wantTopID: 17, wantTopIDOK: true,
			wantForumTop: true,
		},
		{
			name:      "deeper thread root is kept",
			reply:     &domain.MessageReply{MessageID: 18, TopMessageID: 5},
			wantMsgID: 18, wantMsgIDOK: true,
			wantTopID: 5, wantTopIDOK: true,
		},
		{
			name:      "topic marker without target keeps top id",
			reply:     &domain.MessageReply{TopMessageID: 5, ForumTopic: true},
			wantMsgID: 0, wantMsgIDOK: false,
			wantTopID: 5, wantTopIDOK: true,
			wantForumTop: true,
		},
		{
			name:      "top id zero stays unset",
			reply:     &domain.MessageReply{MessageID: 9},
			wantMsgID: 9, wantMsgIDOK: true,
			wantTopID: 0, wantTopIDOK: false,
		},
		{
			name:  "nil reply yields nil header",
			reply: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tgMessageReplyHeader(domain.Message{ReplyTo: tc.reply})
			if tc.reply == nil {
				if got != nil {
					t.Fatalf("nil reply produced %T", got)
				}
				return
			}
			header, ok := got.(*tg.MessageReplyHeader)
			if !ok {
				t.Fatalf("got %T, want *tg.MessageReplyHeader", got)
			}
			msgID, msgIDOK := header.GetReplyToMsgID()
			if msgID != tc.wantMsgID || msgIDOK != tc.wantMsgIDOK {
				t.Fatalf("reply_to_msg_id = (%d,%v), want (%d,%v)", msgID, msgIDOK, tc.wantMsgID, tc.wantMsgIDOK)
			}
			topID, topIDOK := header.GetReplyToTopID()
			if topID != tc.wantTopID || topIDOK != tc.wantTopIDOK {
				t.Fatalf("reply_to_top_id = (%d,%v), want (%d,%v)", topID, topIDOK, tc.wantTopID, tc.wantTopIDOK)
			}
			forum := header.ForumTopic
			if forum != tc.wantForumTop {
				t.Fatalf("forum_topic = %v, want %v", forum, tc.wantForumTop)
			}
		})
	}
}

// The per-user purchase cap must surface its own wire code so clients can
// render a precise message instead of the generic invalid-gift toast.
func TestStarGiftLifecycleErrUserLimit(t *testing.T) {
	if err := starGiftLifecycleErr(domain.ErrStarGiftUserLimit); !tgerr.Is(err, "STARGIFT_USER_LIMIT") {
		t.Fatalf("user limit err = %v, want STARGIFT_USER_LIMIT", err)
	}
	// The shared unavailable family keeps its previous generic mapping.
	if err := starGiftLifecycleErr(domain.ErrStarGiftUnavailable); !tgerr.Is(err, "STARGIFT_INVALID") {
		t.Fatalf("unavailable err = %v, want STARGIFT_INVALID", err)
	}
}
