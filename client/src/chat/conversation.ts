// 開いている会話。会話を開き、遡り、復帰のときに合わせ、届いたメッセージを合わせる。送信も、ここが持つ
// (メッセージと、完了を待っている送信を、1回の更新で替えるためである。WS-11)。
// 状態と手順の、ほかの部分のファイルを、import しない。またがる出来事は、窓口(chat.ts)が配る。

import type { Attempt, Sync } from './attempt';
import { fetchWithin, isSessionInvalid, WAIT_MS } from './request';
import type { StoreFor } from './store';
import type {
  HistoryPage,
  Message,
  NumberedProfile,
  Outgoing,
  Presence,
  RejectReason,
  Result,
  Transport,
} from './types';

// 本文の長さの上限(符号位置の数)。端末が持つ、検証の写しは、これだけである。正は、サーバーである。
export const MAX_BODY_LENGTH = 4000;

const KNOWN_REASONS: readonly RejectReason[] = [
  'body_empty',
  'body_too_long',
  'body_invalid_char',
  'partner_is_self',
  'partner_not_found',
  'rate_limited',
];

// 開いている会話が書ける、状態の項目。
type Own = 'partnerId' | 'history' | 'older' | 'messages' | 'outgoing' | 'inputError';

// 窓口から受け取る関数。
export type ConversationEvents = {
  // 送信が完了した。開いている会話に当てた後に、呼ぶ。
  sent: (message: Message) => void;
  // 会話を開く取得の結果を当てるときに、プレゼンスが添えられていれば、渡す。捨てる結果からは、呼ばない。
  presenceFetched: (presence: Presence) => void;
  // 同じく、相手のプロフィールが添えられていれば、渡す。捨てる結果からは、呼ばない。
  profileFetched: (partner: NumberedProfile) => void;
  // ログイン状態を失った。
  sessionLost: () => void;
  // 送信の識別子を作る。
  newSendId: () => string;
};

export class OpenConversation {
  // 相手を替えるたびと、ログイン状態を失うたびに、進める。替える前の要求の結果を、捨てるためである。
  private epoch = 0;
  // 会話を開く取得と、合わせるための取得を求めるたびに、進める。それより前に求めた、会話を開く取得の結果を、捨てるためである。
  private headGen = 0;
  // 置き換えるたびに、進める。それより前に求めた、遡る取得の結果を、捨てるためである。
  private olderGen = 0;
  // 開いている会話で、取得した範囲(会話を開く取得と、遡る取得の結果)の、最も古い位置。
  // 会話を開く取得が、まだ成功していない場合は、null である。結果が、メッセージがないことを示した場合は、1 とする。
  // 取得した範囲より古いメッセージを加えないための判定に使う。位置で判定すれば、遡る起点の中身を、端末が解釈せずに済む。
  private oldestFetched: number | null = null;
  // より古いメッセージを求める起点。状態には、含めない(画面に示さないため)。
  private olderBefore: string | null = null;
  // 送信の識別子ごとの、送信を求めた回数。送り直す前の要求の、失敗の結果を、捨てるためである。
  private readonly attempts = new Map<string, number>();
  // 引き受けている、合わせるための、会話を開く取得。引き受けていなければ、null である。
  private conversationSync: Sync | null = null;

  constructor(
    private readonly store: StoreFor<Own>,
    private readonly transport: Transport,
    private readonly events: ConversationEvents,
  ) {}

  // 会話を開く。履歴を取得する。
  //
  // 合わせるための、会話を開く取得を引き受けていた場合は、結果を待たずに、終えたことにして手放し、求め直さない。開き直した
  // 取得は、接続が成り立った後に求めたものであり、配信との間に、欠けを生じない。試みは、残りの取得だけで、合わせ終える。
  // 開き直した取得の成否を、試みの成否に含めると、利用者の操作の失敗で、接続を閉じることになる。
  open(partnerId: string): void {
    this.epoch++;
    this.attempts.clear();
    this.olderBefore = null;
    this.oldestFetched = null;
    const epoch = this.epoch;
    this.store.update({ partnerId, history: 'loading', older: 'unknown', messages: [], outgoing: [], inputError: null });
    const gen = this.fetchHeadOfConversation(partnerId, (result) => {
      // 替える前の要求の結果と、合わせるための取得を求めた後に届いた結果は、捨てる。
      if (this.epoch !== epoch || this.headGen !== gen) return;
      if (isSessionInvalid(result)) {
        this.events.sessionLost();
        return;
      }
      // 10秒のうちに、結果が届かない場合も、取得できなかったことを示す(WS-38)。
      if (result.kind !== 'ok') {
        this.store.update({ history: 'failed' });
        return;
      }
      this.applyHead(result.value);
    });
    const sync = this.conversationSync;
    if (sync) {
      this.conversationSync = null;
      sync.done();
    }
  }

  // より古いメッセージへ遡る。遡れる場合と、取得できなかった場合にだけ、行う。重ねては、取得しない。
  loadOlder(): void {
    const { partnerId, older } = this.store.state;
    if (partnerId === null || (older !== 'available' && older !== 'failed')) return;
    const epoch = this.epoch;
    const olderGen = this.olderGen;
    this.store.update({ older: 'loading' });
    fetchWithin(
      (signal) => this.transport.readHistory(partnerId, this.olderBefore, signal),
      (result) => {
        // 会話を開き直した後(同じ会話を含む)と、ログイン状態を失った後に届いた結果は、捨てる(CL-15)。
        // 復帰で置き換えた後に届いた結果も、捨てる。取り除いた範囲より古いメッセージが戻り、起点が、古いものに替わって、
        // 間のメッセージが示されなくなるためである(RC-05)。
        if (this.epoch !== epoch || this.olderGen !== olderGen) return;
        if (isSessionInvalid(result)) {
          this.events.sessionLost();
          return;
        }
        if (result.kind !== 'ok') {
          this.store.update({ older: 'failed' });
          return;
        }
        this.olderBefore = result.value.next;
        const oldest = oldestPosition(result.value.items);
        if (oldest !== null && this.oldestFetched !== null && oldest < this.oldestFetched) this.oldestFetched = oldest;
        for (const message of result.value.items) this.merge(message);
        this.store.update({ older: result.value.next === null ? 'none' : 'available' });
      },
    );
  }

  // 合わせるための、会話を開く取得を求める(RC-D3)。開いている会話がある場合にだけ、求める。
  //
  // 求めた時点で、待っている、会話を開く取得の結果を捨てる。接続が成り立つ前に求めた結果を、後から当てると、
  // 古い内容が、新しい内容に重なりうるためである。取得できなかったことを示している会話は、待っている表示に替える。
  sync(attempt: Attempt): void {
    const { partnerId } = this.store.state;
    if (partnerId === null) return;
    const sync = attempt.join();
    this.conversationSync = sync;
    if (this.store.state.history === 'failed') this.store.update({ history: 'loading' });
    this.fetchHeadOfConversation(partnerId, (result) => {
      // 手放した取得(試みが失敗した、会話を開き直した、ログイン状態が替わった)の結果は、捨てる。
      if (this.conversationSync !== sync) return;
      if (isSessionInvalid(result)) {
        this.events.sessionLost();
        return;
      }
      if (result.kind !== 'ok') {
        // 片付けは、試みが失敗したことの知らせを受けて、行う(abandonSync)。
        sync.fail();
        return;
      }
      this.conversationSync = null;
      this.applyHead(result.value);
      sync.done();
    });
  }

  // 合わせるための、会話を開く取得を、やめる(試みが失敗した)。手放して、結果を捨てる。
  // 求めた時点で結果を捨てた、会話を開く取得を待っていた会話は、取得できなかったことを示す。
  abandonSync(): void {
    if (!this.conversationSync) return;
    this.conversationSync = null;
    if (this.store.state.history === 'loading') this.store.update({ history: 'failed' });
  }

  // 開いている会話に、メッセージを合わせる(完了の応答、履歴、配信に、共通の手順)。
  // 一覧への反映は、窓口が、一覧に配って行う。
  merge(message: Message): void {
    const { partnerId } = this.store.state;
    // 開いている会話のものでないメッセージは、開いている会話には、加えない。
    if (partnerId === null || message.partnerId !== partnerId) return;

    let messages = this.store.state.messages;
    // 同じ位置のメッセージが、既にある場合は、加えない。ない場合は、位置の昇順の位置に加える。届いた順には、依らない(WS-12)。
    // 取得した範囲より古い位置のメッセージ(復帰で置き換えた後に、完了した送信など)は、加えない。加えると、間が欠けて見える。
    // 遡ると、会話の順序の位置に示される。完了を待っている表示は、取り除く。
    const beforeFetched = this.oldestFetched !== null && message.position < this.oldestFetched;
    if (!beforeFetched && !messages.some((m) => m.position === message.position)) {
      const index = messages.findIndex((m) => m.position > message.position);
      messages =
        index === -1
          ? [...messages, message]
          : [...messages.slice(0, index), message, ...messages.slice(index)];
    }
    // 同じ送信の識別子の、完了を待っている送信は、取り除く(完了)。
    // 完了の応答と、同じメッセージの配信は、どちらが先に届いても、1つのメッセージになる(WS-11)。
    let outgoing = this.store.state.outgoing;
    if (message.sendId !== undefined && outgoing.some((o) => o.sendId === message.sendId)) {
      outgoing = outgoing.filter((o) => o.sendId !== message.sendId);
      this.attempts.delete(message.sendId);
    }
    if (messages !== this.store.state.messages || outgoing !== this.store.state.outgoing) {
      this.store.update({ messages, outgoing });
    }
  }

  // 開いている会話についての、状態に含めない値を、消す。前の要求の結果を、捨てるようにする。
  reset(): void {
    this.epoch++;
    this.attempts.clear();
    this.conversationSync = null;
  }

  // 入力欄の内容が変わったときに、送る前に示した理由を消す。
  inputChanged(): void {
    if (this.store.state.inputError !== null) this.store.update({ inputError: null });
  }

  // 送信する。受け付けた場合(入力欄を、空にしてよい場合)に、true を返す。
  send(body: string): boolean {
    if (this.store.state.meId === null || this.store.state.partnerId === null) return false;

    // 長さは、サーバーと同じく、改行を揃えた後の、符号位置の数で数える。
    if (countCodePoints(body.replace(/\r\n?/g, '\n')) > MAX_BODY_LENGTH) {
      this.store.update({ inputError: 'body_too_long' });
      return false;
    }

    const sendId = this.events.newSendId();
    this.store.update({
      inputError: null,
      outgoing: [...this.store.state.outgoing, { sendId, body, status: 'sending' }],
    });
    this.dispatch(sendId, body);
    return true;
  }

  // 送り直す。同じ送信の識別子、同じ本文のまま、送信を求め直す(WS-D2)。
  // 送り直せるのは、送信できなかった送信と、上限を超えて拒否された送信である。ほかの拒否(本文、相手)は、
  // 同じ内容を送り直しても通らないが、上限は、時間を置けば通る。時間を置いて、自動で送り直すことは、しない(RC-D4)。
  retry(sendId: string): void {
    const target = this.store.state.outgoing.find((o) => o.sendId === sendId);
    if (!target || !canRetry(target)) return;
    this.replaceOutgoing(sendId, { sendId, body: target.body, status: 'sending' });
    this.dispatch(sendId, target.body);
  }

  // 送信できなかったメッセージと、拒否されたメッセージの表示を消す。
  dismiss(sendId: string): void {
    const target = this.store.state.outgoing.find((o) => o.sendId === sendId);
    if (!target || target.status === 'sending') return;
    this.attempts.delete(sendId);
    this.store.update({ outgoing: this.store.state.outgoing.filter((o) => o.sendId !== sendId) });
  }

  // 会話を開く取得(起点なし)を求める。戻り値は、求めた時点の目印であり、結果を当てる前に、今のものと比べる。
  private fetchHeadOfConversation(partnerId: string, done: (result: Result<HistoryPage>) => void): number {
    this.headGen++;
    const gen = this.headGen;
    fetchWithin((signal) => this.transport.readHistory(partnerId, null, signal), done);
    return gen;
  }

  // 会話を開く取得の結果を、開いている会話に当てる。会話を開いたときと、合わせるときに、共通の手順である。
  //
  // 会話を開く取得が、まだ成功していない場合と、結果の最も古い位置が、基準の次の位置より後ろにある場合
  // (前に示していたものとの間に、取得していないメッセージがある)は、置き換える。結果より古い位置のメッセージを取り除き、
  // 遡るための起点と、遡れるかどうかを、結果のものにする。そのほかの場合は、加える。起点と、遡る操作の状態は、変えない。
  private applyHead(result: HistoryPage): void {
    if (result.presence) this.events.presenceFetched(result.presence);
    if (result.partner) this.events.profileFetched(result.partner);
    const oldest = oldestPosition(result.items);
    const replace =
      this.store.state.history !== 'loaded' ||
      (oldest !== null && oldest > contiguousEnd(this.store.state.messages, this.oldestFetched ?? 1) + 1);
    if (!replace) {
      for (const message of result.items) this.merge(message);
      return;
    }
    this.olderGen++;
    this.olderBefore = result.next;
    this.oldestFetched = oldest ?? 1;
    if (oldest !== null) this.store.update({ messages: this.store.state.messages.filter((m) => m.position >= oldest) });
    for (const message of result.items) this.merge(message);
    this.store.update({ history: 'loaded', older: result.next === null ? 'none' : 'available' });
  }

  private dispatch(sendId: string, body: string): void {
    const { meId, partnerId } = this.store.state;
    if (meId === null || partnerId === null) return;
    const epoch = this.epoch;
    const attempt = (this.attempts.get(sendId) ?? 0) + 1;
    this.attempts.set(sendId, attempt);
    const isCurrentAttempt = () => this.epoch === epoch && this.attempts.get(sendId) === attempt;

    // 10秒のうちに、結果が届かない場合は、送信できなかったことを示す。要求は、取り消さない(WS-10)。
    const timer = setTimeout(() => {
      if (isCurrentAttempt()) this.markFailed(sendId);
    }, WAIT_MS);

    void this.transport.sendMessage(partnerId, sendId, body).then((result) => {
      clearTimeout(timer);
      // 相手を替えた後と、ログイン状態を失った後に届いた結果は、捨てる。
      if (this.epoch !== epoch) return;
      if (isSessionInvalid(result)) {
        this.events.sessionLost();
        return;
      }
      this.applySendResult(sendId, result, isCurrentAttempt());
    });
  }

  private applySendResult(sendId: string, result: Result<Message>, currentAttempt: boolean): void {
    switch (result.kind) {
      case 'ok':
        // 完了。送信できなかったことを示した後に届いた場合も、完了として扱う。
        this.merge(result.value);
        this.removeOutgoing(sendId);
        this.events.sent(result.value);
        return;
      case 'rejected':
        if (!this.store.state.outgoing.some((o) => o.sendId === sendId)) return;
        this.replaceOutgoing(sendId, {
          sendId,
          body: this.bodyOf(sendId),
          status: 'rejected',
          reason: toRejectReason(result.reason),
        });
        return;
      case 'failed':
      case 'unreachable':
        // 処理の失敗の応答と、応答を得られなかった場合は、10秒を待たずに示す(WS-10)。
        // 送り直す前の要求の失敗は、送り直した要求の結果を、待つ。
        if (currentAttempt) this.markFailed(sendId);
        return;
    }
  }

  private markFailed(sendId: string): void {
    const target = this.store.state.outgoing.find((o) => o.sendId === sendId);
    if (!target || target.status !== 'sending') return;
    this.replaceOutgoing(sendId, { sendId, body: target.body, status: 'failed' });
  }

  private removeOutgoing(sendId: string): void {
    this.attempts.delete(sendId);
    if (this.store.state.outgoing.some((o) => o.sendId === sendId)) {
      this.store.update({ outgoing: this.store.state.outgoing.filter((o) => o.sendId !== sendId) });
    }
  }

  private replaceOutgoing(sendId: string, next: Outgoing): void {
    this.store.update({ outgoing: this.store.state.outgoing.map((o) => (o.sendId === sendId ? next : o)) });
  }

  private bodyOf(sendId: string): string {
    return this.store.state.outgoing.find((o) => o.sendId === sendId)?.body ?? '';
  }
}

// 送り直せる送信か。
function canRetry(o: Outgoing): boolean {
  return o.status === 'failed' || (o.status === 'rejected' && o.reason === 'rate_limited');
}

function toRejectReason(code: string): RejectReason {
  return (KNOWN_REASONS as readonly string[]).includes(code) ? (code as RejectReason) : 'other';
}

// Unicode の符号位置の数を数える。
function countCodePoints(text: string): number {
  return Array.from(text).length;
}

// メッセージの、最も古い位置。ない場合は、null である。
function oldestPosition(messages: Message[]): number | null {
  return messages.length === 0 ? null : Math.min(...messages.map((m) => m.position));
}

// 基準(RC-D3)。from から、示しているメッセージの位置が、欠けなく続いている範囲の、末尾の位置を返す。
// from のメッセージを示していなければ、from の前の位置を返す。messages は、位置の昇順である。
//
// 数え始めるのは、取得した範囲の、最も古い位置である。配信で届いたメッセージと、切断を示している間に完了した送信は、
// 離れた位置に加わりうるため、数え始める位置にしない。示している最新の位置を基準にすると、間のメッセージを、
// 取得済みと取り違える。
function contiguousEnd(messages: Message[], from: number): number {
  let end = from - 1;
  for (const m of messages) {
    if (m.position < from) continue;
    if (m.position !== end + 1) break;
    end = m.position;
  }
  return end;
}
