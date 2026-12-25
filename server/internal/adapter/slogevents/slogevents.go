// Package slogevents は、アダプター(出力側)として、出来事を、ログに記録する(仕様「記録」)。
//
// 標準ライブラリ(log/slog)で、処理の失敗のログと同じ出力に、1行に1つ、書く。発生時刻は、ログの時刻の項目である。
// 出来事の項目に、入力の内容を入れる場所はなく、連絡先、秘密、資格、表示名と識別名は、記録に入らない(RL-27、RL-D7、PF-16)。
package slogevents

import (
	"context"
	"log/slog"
	"strings"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/outport"
)

// Recorder は、outport.EventRecorder の実装。
type Recorder struct {
	logger *slog.Logger
}

var _ outport.EventRecorder = (*Recorder)(nil)

// New は、Recorder を作る。
func New(logger *slog.Logger) *Recorder {
	return &Recorder{logger: logger}
}

// kindName は、出来事の種類を、記録に書く名前に直す。
func kindName(kind outport.EventKind) string {
	switch kind {
	case outport.EventLoginSucceeded:
		return "login_succeeded"
	case outport.EventLoginFailed:
		return "login_failed"
	case outport.EventLogout:
		return "logout"
	case outport.EventRegistrationCompleted:
		return "registration_completed"
	case outport.EventSessionRejected:
		return "session_rejected"
	case outport.EventRateLimited:
		return "rate_limited"
	case outport.EventGuidanceFailed:
		return "guidance_failed"
	case outport.EventPresenceDeliveryFailed:
		return "presence_delivery_failed"
	case outport.EventSecretResetCompleted:
		return "secret_reset_completed"
	case outport.EventSecretResetRejected:
		return "secret_reset_rejected"
	case outport.EventSecretChanged:
		return "secret_changed"
	case outport.EventSecretChangeFailed:
		return "secret_change_failed"
	case outport.EventContactChangeFailed:
		return "contact_change_failed"
	case outport.EventContactChanged:
		return "contact_changed"
	case outport.EventContactChangeRejected:
		return "contact_change_rejected"
	case outport.EventProfileChanged:
		return "profile_changed"
	case outport.EventProfileDeliveryFailed:
		return "profile_delivery_failed"
	default:
		return "unknown"
	}
}

// changedNames は、プロフィールのうち、変えた項目の名前を、コンマで区切って返す。なければ、空を返す。
func changedNames(event outport.Event) string {
	var names []string
	if event.Profile.Handle {
		names = append(names, "handle")
	}
	if event.Profile.DisplayName {
		names = append(names, "display_name")
	}
	return strings.Join(names, ",")
}

// Record は、出来事を記録する。項目は、event、source、user_id、limit、changed、error とし、ない項目は、書かない。
func (r *Recorder) Record(ctx context.Context, event outport.Event) {
	attrs := []slog.Attr{slog.String("event", kindName(event.Kind))}
	if event.Source != "" {
		attrs = append(attrs, slog.String("source", event.Source))
	}
	if event.User != "" {
		attrs = append(attrs, slog.String("user_id", string(event.User)))
	}
	if event.Limit != "" {
		attrs = append(attrs, slog.String("limit", event.Limit))
	}
	if changed := changedNames(event); changed != "" {
		attrs = append(attrs, slog.String("changed", changed))
	}
	level := slog.LevelInfo
	if event.Err != nil {
		attrs = append(attrs, slog.String("error", event.Err.Error()))
		level = slog.LevelError
	}
	r.logger.LogAttrs(ctx, level, "出来事を記録した", attrs...)
}
