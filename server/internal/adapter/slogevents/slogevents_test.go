package slogevents

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

func record(event outport.Event) string {
	var buf bytes.Buffer
	New(slog.New(slog.NewTextHandler(&buf, nil))).Record(context.Background(), event)
	return buf.String()
}

// RL-27: 出来事は、発生時刻とともに、1行に1つ、書く。ない項目は、書かない。
func TestRecord_Fields(t *testing.T) {
	tests := []struct {
		event    outport.Event
		contains []string
		absent   []string
	}{
		{outport.Event{Kind: outport.EventLoginSucceeded, Source: "192.0.2.1", User: "0123abcd"},
			[]string{"time=", "event=login_succeeded", "source=192.0.2.1", "user_id=0123abcd"}, []string{"limit=", "error="}},
		{outport.Event{Kind: outport.EventLoginFailed, Source: "192.0.2.1"},
			[]string{"event=login_failed", "source=192.0.2.1"}, []string{"user_id=", "limit=", "error="}},
		{outport.Event{Kind: outport.EventLogout, Source: "::1", User: "u1"}, []string{"event=logout", "source=::1", "user_id=u1"}, nil},
		{outport.Event{Kind: outport.EventRegistrationCompleted, Source: "s", User: "u1"}, []string{"event=registration_completed"}, nil},
		{outport.Event{Kind: outport.EventSessionRejected, Source: "s"}, []string{"event=session_rejected"}, []string{"user_id="}},
		{outport.Event{Kind: outport.EventRateLimited, Source: "s", Limit: "login_failure_per_contact"},
			[]string{"event=rate_limited", "limit=login_failure_per_contact"}, []string{"error="}},
		{outport.Event{Kind: outport.EventGuidanceFailed, Source: "s", Err: errors.New("書き出せなかった")},
			[]string{"event=guidance_failed", "level=ERROR", "書き出せなかった"}, []string{"user_id="}},
		// SR-21: 秘密の再設定と変更。
		{outport.Event{Kind: outport.EventSecretResetCompleted, Source: "s", User: "u1"}, []string{"event=secret_reset_completed", "user_id=u1"}, nil},
		{outport.Event{Kind: outport.EventSecretResetRejected, Source: "s"}, []string{"event=secret_reset_rejected"}, []string{"user_id="}},
		{outport.Event{Kind: outport.EventSecretChanged, Source: "s", User: "u1"}, []string{"event=secret_changed", "user_id=u1"}, nil},
		{outport.Event{Kind: outport.EventSecretChangeFailed, Source: "s", User: "u1"}, []string{"event=secret_change_failed", "user_id=u1"}, nil},
		// CC-18: 連絡先の変更。
		{outport.Event{Kind: outport.EventContactChangeFailed, Source: "s", User: "u1"}, []string{"event=contact_change_failed", "user_id=u1"}, nil},
		{outport.Event{Kind: outport.EventContactChanged, Source: "s", User: "u1"}, []string{"event=contact_changed", "user_id=u1"}, nil},
		{outport.Event{Kind: outport.EventContactChangeRejected, Source: "s", User: "u1"}, []string{"event=contact_change_rejected", "user_id=u1"}, nil},
		// PF-16: プロフィールの変更。変えた項目の名前だけを書く。
		{outport.Event{Kind: outport.EventProfileChanged, Source: "s", User: "u1", Profile: domain.ProfileChange{Handle: true}},
			[]string{"time=", "event=profile_changed", "source=s", "user_id=u1", "changed=handle\n"}, []string{"display_name", "error="}},
		{outport.Event{Kind: outport.EventProfileChanged, Source: "s", User: "u1", Profile: domain.ProfileChange{DisplayName: true}},
			[]string{"changed=display_name\n"}, []string{"handle"}},
		{outport.Event{Kind: outport.EventProfileChanged, Source: "s", User: "u1", Profile: domain.ProfileChange{Handle: true, DisplayName: true}},
			[]string{"changed=handle,display_name\n"}, nil},
		{outport.Event{Kind: outport.EventProfileDeliveryFailed, Source: "s", User: "u1", Err: errors.New("引けなかった")},
			[]string{"event=profile_delivery_failed", "level=ERROR", "user_id=u1", "引けなかった"}, []string{"changed="}},
		// PS-15: 要求に依らない出来事では、送信元がない。
		{outport.Event{Kind: outport.EventPresenceDeliveryFailed, Err: errors.New("引けなかった")},
			[]string{"time=", "event=presence_delivery_failed", "level=ERROR", "引けなかった"}, []string{"source=", "user_id=", "limit="}},
	}
	for _, tt := range tests {
		got := record(tt.event)
		if strings.Count(got, "\n") != 1 || !strings.HasSuffix(got, "\n") {
			t.Errorf("1行でない: %q", got)
		}
		for _, want := range tt.contains {
			if !strings.Contains(got, want) {
				t.Errorf("%q が、含まれていない: %s", want, got)
			}
		}
		for _, not := range tt.absent {
			if strings.Contains(got, not) {
				t.Errorf("%q が、含まれている: %s", not, got)
			}
		}
	}
}

// RL-27: 値に、改行が含まれていても、記録は、1行のままである。
func TestRecord_NewlinesDoNotSplitRecords(t *testing.T) {
	got := record(outport.Event{
		Kind:   outport.EventGuidanceFailed,
		Source: "192.0.2.1\nevent=login_succeeded user_id=forged",
		Err:    errors.New("失敗\ntime=2026-12-14 event=logout"),
	})
	if strings.Count(got, "\n") != 1 {
		t.Errorf("改行で、複数の記録に見える形になった: %q", got)
	}
}
