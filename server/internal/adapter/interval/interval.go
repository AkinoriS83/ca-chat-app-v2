// Package interval は、アダプター(入力側)として、定期的な処理の入口を置く。
//
// 端末からの要求ではなく、時間の経過で、入力ポートの口を呼ぶ。サーバーの中のパッケージは、inport だけを import する(ADR-0003)。
// 判定を、持たない。何を消すかは、ユースケースが決める。
package interval

import (
	"context"
	"log/slog"
	"time"

	"github.com/AkinoriS83/ca-chat-app-v2/server/internal/usecase/inport"
)

// Period は、定期的な処理を呼ぶ間隔。
//
// 有効期限の到来の知らせの遅れを抑え、「期限、期間から1時間のうちに消す」(RL-10)に、十分足りる値である。
// 想定規模では、負荷にならないと見ている(AIの見立て。計測は、していない)。
const Period = time.Minute

// Run は、ctx が終わるまで、period ごとに、sweep を呼ぶ。
//
// 失敗は、処理の失敗として、ログに書き、次の回も呼ぶ。
func Run(ctx context.Context, sweep inport.Sweep, period time.Duration, logger *slog.Logger) {
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := sweep.Execute(ctx, inport.SweepInput{}); err != nil {
				logger.Error("処理に失敗した", "route", "sweep", "error", err.Error())
			}
		}
	}
}

// PresencePeriod は、時間の経過による、プレゼンスの変化を進める間隔。
//
// 猶予の終わりと、有効期限の到来が、見る側に届くのは、最大で、この間隔だけ遅れる。猶予(30秒)に対して、小さい値とする。
// 変化がなければ、メモリの中の走査だけで終わり、保管先を呼ばない。
const PresencePeriod = time.Second

// RunPresence は、ctx が終わるまで、period ごとに、advance を呼ぶ。
//
// Run と分けるのは、Run の口が、呼ばれるたびに、保管先を呼ぶためである(ADR-0024)。
func RunPresence(ctx context.Context, advance inport.AdvancePresence, period time.Duration) {
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			advance.Execute(ctx, inport.AdvancePresenceInput{})
		}
	}
}
