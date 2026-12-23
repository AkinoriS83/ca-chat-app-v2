// プレゼンス。相手がオンラインかどうかを、利用者ごとに持つ。一覧と、開いている会話は、同じ、この状態から示す。
// 状態と手順の、ほかの部分のファイルを、import しない。またがる出来事は、窓口(chat.ts)が配る。

import type { StoreFor } from './store';
import type { ChatState, Presence } from './types';

export class PresenceBoard {
  // 利用者ごとの、採った番号。状態には、含めない(画面に示さないため)。
  private readonly seqs = new Map<string, number>();

  constructor(private readonly store: StoreFor<'presence'>) {}

  // 届いた変化と、取得の結果を当てる(共通の手順)。番号が、持っているものより大きいものだけを採る。
  // 配信と、取得の応答は、別の経路で届き、届く順が決まっていないためである(PS-10)。
  //
  // 一覧にも、開いている会話にもない相手のものも、持つ。捨てると、後から届いた、古い取得の結果を採るためである。
  apply(incoming: readonly Presence[]): void {
    const presence: Record<string, boolean> = { ...this.store.state.presence };
    let adopted = false;
    for (const { userId, online, seq } of incoming) {
      const known = this.seqs.get(userId);
      if (known !== undefined && seq <= known) continue;
      this.seqs.set(userId, seq);
      presence[userId] = online;
      adopted = true;
    }
    if (!adopted) return;
    const patch: Pick<ChatState, 'presence'> = { presence };
    this.store.update(patch);
  }

  // 持っている番号を、すべて捨てる。示している状態は、残す。接続が成り立ったときと、画面を替えるときに呼ぶ。
  // サーバーを起動し直すと、番号が、初めに戻り、前の番号と比べられないためである(PS-11)。
  forgetSeqs(): void {
    this.seqs.clear();
  }
}
