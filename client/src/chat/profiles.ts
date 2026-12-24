// プロフィール。採ったプロフィールを、利用者ごとに持つ。本人を含む。本人の表示、一覧、開いている会話、
// メッセージの送信者の表示名は、同じ、この状態から示す。プロフィールを当てるのは、この部分だけである。
// 状態と手順の、ほかの部分のファイルを、import しない。またがる出来事は、窓口(chat.ts)が配る。

import type { StoreFor } from './store';
import type { ChatState, NumberedProfile, Profile } from './types';

type Own = Pick<ChatState, 'profiles'>;

export class ProfileBoard {
  // 利用者ごとの、採った番号。番号のないプロフィール(相手の特定の結果)だけを持つ利用者は、項目がない。
  // 状態には、含めない(画面に示さないため)。
  //
  // 接続が成り立ったときにも、捨てない。番号は、プロフィールとともに保管されており、サーバーを起動し直しても、
  // 初めに戻らず、接続をまたいで比べられるためである。プレゼンスの番号とは、異なる(ADR-0030)。
  private readonly seqs = new Map<string, number>();

  constructor(private readonly store: StoreFor<'profiles'>) {}

  // 番号のあるプロフィール(配信、応答、取得の結果)を当てる(共通の手順)。番号が、持っているものより大きいものだけを採る。
  // 配信と、応答は、別の経路で届き、届く順が決まっていないためである(PF-12)。
  // 番号のないプロフィールを持っている場合は、採る(PF-11)。
  //
  // 一覧にも、開いている会話にもない利用者のものも、持つ。捨てると、後から届いた、古い取得の結果を採るためである。
  apply(incoming: readonly NumberedProfile[]): void {
    const profiles: Record<string, Profile> = { ...this.store.state.profiles };
    let adopted = false;
    for (const profile of incoming) {
      const known = this.seqs.get(profile.id);
      if (known !== undefined && profile.seq <= known) continue;
      this.seqs.set(profile.id, profile.seq);
      profiles[profile.id] = withoutSeq(profile);
      adopted = true;
    }
    if (!adopted) return;
    const patch: Own = { profiles };
    this.store.update(patch);
  }

  // 番号のないプロフィール(相手の特定の結果)を当てる。番号のあるものを持っていない場合にだけ、採る。
  // 番号がないものどうしは、後のもので、置き換える(PF-11)。
  applyUnnumbered(profile: Profile): void {
    if (this.seqs.has(profile.id)) return;
    const patch: Own = { profiles: { ...this.store.state.profiles, [profile.id]: profile } };
    this.store.update(patch);
  }

  // 画面を替えるときに、持っている番号を、すべて捨て、me(ログイン状態を得た場合の、本人)だけを持つ。
  // 戻り値は、入れ直した後の、状態の値である。画面を替える、1回の更新で、窓口が書く。
  reset(me: NumberedProfile | null): Own {
    this.seqs.clear();
    if (me === null) return { profiles: {} };
    this.seqs.set(me.id, me.seq);
    return { profiles: { [me.id]: withoutSeq(me) } };
  }
}

function withoutSeq({ id, handle, displayName }: NumberedProfile): Profile {
  return { id, handle, displayName };
}
