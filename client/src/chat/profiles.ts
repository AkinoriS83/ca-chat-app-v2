// プロフィール。利用者(本人と、ほかの利用者)の表示名と識別名を、利用者ごとに持つ。画面が示す表示名と識別名は、すべて、この状態から引く。
// 状態と手順の、ほかの部分のファイルを、import しない。またがる出来事は、窓口(chat.ts)が配る。

import type { StoreFor } from './store';
import type { ChatState, DatedProfile, Profile } from './types';

export class ProfileBook {
  // 利用者ごとの、採ったプロフィールの、更新の日時。状態には、含めない(画面に示さないため)。
  private readonly dates = new Map<string, string>();

  constructor(private readonly store: StoreFor<'profiles'>) {}

  // 届いた変更、取得の結果、操作の応答のプロフィールを当てる(共通の手順)。更新の日時が、持っているものより新しいものと、
  // 持っていない利用者のものだけを採る。配信と、取得の応答は、別の経路で届き、届く順が決まっていないためである(PF-12)。
  //
  // 日時は、桁の揃った形であり、文字列のまま比べる。
  // 一覧にも、開いている会話にもない相手のものも、持つ。捨てると、後から届いた、古い取得の結果を採るためである。
  apply(incoming: readonly DatedProfile[]): void {
    const profiles: Record<string, Profile> = { ...this.store.state.profiles };
    let adopted = false;
    for (const { id, handle, displayName, updatedAt } of incoming) {
      const known = this.dates.get(id);
      if (known !== undefined && updatedAt <= known) continue;
      this.dates.set(id, updatedAt);
      profiles[id] = { id, handle, displayName };
      adopted = true;
    }
    if (adopted) this.store.update({ profiles });
  }

  // 画面を替えるときの操作。どちらも、状態を書かない。状態の profiles は、窓口が、画面を替える1回の更新で替える。
  // 接続が成り立ったときには、呼ばない。更新の日時は、保管された値であり、サーバーを起動し直しても、戻らないためである(ADR-0030)。

  // チャットの画面に替えるときに呼ぶ。持っている更新の日時を、すべて捨てて、本人のものだけを持つ。
  // 戻り値は、状態の profiles に置く値である。
  restart(me: DatedProfile): ChatState['profiles'] {
    const { id, handle, displayName, updatedAt } = me;
    this.dates.clear();
    this.dates.set(id, updatedAt);
    return { [id]: { id, handle, displayName } };
  }

  // ログイン状態を失ったときに呼ぶ。持っている更新の日時を、すべて捨てる。
  forgetDates(): void {
    this.dates.clear();
  }
}
