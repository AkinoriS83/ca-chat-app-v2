// 状態と手順。1つの端末の状態を持ち、利用者の操作と、通信の結果に応じて、状態を進める。
// Svelte と、ブラウザの通信の機能に依らない。ui/ と api/ を、import しない(ADR-0004)。

import type { ChatState, Message, Outgoing, RejectReason, Result, Transport, User } from './types';

// 本文の長さの上限(符号位置の数)。端末が持つ、検証の写しは、これだけである。正は、サーバーである。
export const MAX_BODY_LENGTH = 4000;

// 送信の完了と、履歴の取得を待つ時間(仕様「値」)。
export const WAIT_MS = 10_000;

const KNOWN_REASONS: readonly RejectReason[] = [
  'body_empty',
  'body_too_long',
  'body_invalid_char',
  'partner_is_self',
  'partner_not_found',
];

export type ChatDeps = {
  transport: Transport;
  // 送信の識別子を作る関数。起動のときに、ブラウザの標準の機能を渡す。
  newSendId: () => string;
};

type Listener = (state: ChatState) => void;

const initialState: ChatState = {
  users: 'loading',
  me: null,
  partner: null,
  history: 'none',
  messages: [],
  outgoing: [],
  inputError: null,
};

export class Chat {
  private state: ChatState = initialState;
  private readonly listeners = new Set<Listener>();

  // 利用者、または、相手を替えるたびに、進める。替える前の要求の結果を、捨てるためである。
  private epoch = 0;
  private closeStream: (() => void) | null = null;
  // 開いている配信の接続の、目印。閉じた接続から届いたメッセージを、見分ける。
  private streamToken: object | null = null;
  // 送信の識別子ごとの、送信を求めた回数。送り直す前の要求の、失敗の結果を、捨てるためである。
  private readonly attempts = new Map<string, number>();

  constructor(private readonly deps: ChatDeps) {}

  getState(): ChatState {
    return this.state;
  }

  // 状態が変わるたびに、新しい値を知らせる。戻り値は、知らせを止める関数。
  subscribe(listener: Listener): () => void {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  }

  // 起動: 固定ユーザーの一覧を取得する。
  async start(): Promise<void> {
    const result = await this.deps.transport.listUsers();
    this.update({ users: result.kind === 'ok' ? result.value : 'failed' });
  }

  // 利用者を選ぶ、選び直す(WS-T2)。
  selectUser(userId: string): void {
    const user = this.findUser(userId);
    if (!user) return;

    // 開いている配信の接続を閉じる。サーバーは、前の利用者としての登録を解除する。
    // 前の利用者に宛てたメッセージは、この時点から、示さない(WS-31)。
    this.closeStream?.();
    this.closeStream = null;

    this.epoch++;
    this.attempts.clear();
    this.update({ me: user, partner: null, history: 'none', messages: [], outgoing: [], inputError: null });

    const token = {};
    this.streamToken = token;
    this.closeStream = this.deps.transport.openStream(user.id, (message) => {
      // 閉じた接続から届いたメッセージは、捨てる。
      if (this.streamToken !== token) return;
      this.merge(message);
    });
  }

  // 相手を選んで、会話を開く。同じ相手を選び直すと、会話を開き直す(WS-T3)。
  selectPartner(partnerId: string): void {
    const me = this.state.me;
    const partner = this.findUser(partnerId);
    if (!me || !partner || partner.id === me.id) return;

    this.epoch++;
    const epoch = this.epoch;
    this.attempts.clear();
    this.update({ partner, history: 'loading', messages: [], outgoing: [], inputError: null });

    const controller = new AbortController();
    // 10秒のうちに、結果が届かない場合は、取得できなかったことを示し、要求を取り消す(WS-38)。
    const timer = setTimeout(() => {
      if (this.epoch !== epoch || this.state.history !== 'loading') return;
      this.update({ history: 'failed' });
      controller.abort();
    }, WAIT_MS);

    void this.deps.transport.readHistory(me.id, partner.id, controller.signal).then((result) => {
      clearTimeout(timer);
      // 替える前の要求の結果と、待ちが尽きた後の結果は、捨てる。
      if (this.epoch !== epoch || this.state.history !== 'loading') return;
      if (result.kind !== 'ok') {
        this.update({ history: 'failed' });
        return;
      }
      for (const message of result.value) this.merge(message);
      this.update({ history: 'loaded' });
    });
  }

  // 入力欄の内容が変わったときに、送る前に示した理由を消す。
  inputChanged(): void {
    if (this.state.inputError !== null) this.update({ inputError: null });
  }

  // 送信する。受け付けた場合(入力欄を、空にしてよい場合)に、true を返す。
  send(body: string): boolean {
    if (!this.state.me || !this.state.partner) return false;

    // 長さは、サーバーと同じく、改行を揃えた後の、符号位置の数で数える。
    if (countCodePoints(body.replace(/\r\n?/g, '\n')) > MAX_BODY_LENGTH) {
      this.update({ inputError: 'body_too_long' });
      return false;
    }

    const sendId = this.deps.newSendId();
    this.update({
      inputError: null,
      outgoing: [...this.state.outgoing, { sendId, body, status: 'sending' }],
    });
    this.dispatch(sendId, body);
    return true;
  }

  // 送り直す。同じ送信の識別子、同じ本文のまま、送信を求め直す(WS-D2)。
  retry(sendId: string): void {
    const target = this.state.outgoing.find((o) => o.sendId === sendId);
    if (!target || target.status !== 'failed') return;
    this.replaceOutgoing(sendId, { sendId, body: target.body, status: 'sending' });
    this.dispatch(sendId, target.body);
  }

  // 送信できなかったメッセージと、拒否されたメッセージの表示を消す。
  dismiss(sendId: string): void {
    const target = this.state.outgoing.find((o) => o.sendId === sendId);
    if (!target || target.status === 'sending') return;
    this.attempts.delete(sendId);
    this.update({ outgoing: this.state.outgoing.filter((o) => o.sendId !== sendId) });
  }

  private dispatch(sendId: string, body: string): void {
    const { me, partner } = this.state;
    if (!me || !partner) return;
    const epoch = this.epoch;
    const attempt = (this.attempts.get(sendId) ?? 0) + 1;
    this.attempts.set(sendId, attempt);
    const isCurrentAttempt = () => this.epoch === epoch && this.attempts.get(sendId) === attempt;

    // 10秒のうちに、結果が届かない場合は、送信できなかったことを示す。要求は、取り消さない(WS-10)。
    const timer = setTimeout(() => {
      if (isCurrentAttempt()) this.markFailed(sendId);
    }, WAIT_MS);

    void this.deps.transport.sendMessage(me.id, partner.id, sendId, body).then((result) => {
      clearTimeout(timer);
      // 利用者、または、相手を替えた後に届いた結果は、捨てる。
      if (this.epoch !== epoch) return;
      this.applySendResult(sendId, result, isCurrentAttempt());
    });
  }

  private applySendResult(sendId: string, result: Result<Message>, currentAttempt: boolean): void {
    switch (result.kind) {
      case 'ok':
        // 完了。送信できなかったことを示した後に届いた場合も、完了として扱う。
        this.merge(result.value);
        this.removeOutgoing(sendId);
        return;
      case 'rejected':
        if (!this.state.outgoing.some((o) => o.sendId === sendId)) return;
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
    const target = this.state.outgoing.find((o) => o.sendId === sendId);
    if (!target || target.status !== 'sending') return;
    this.replaceOutgoing(sendId, { sendId, body: target.body, status: 'failed' });
  }

  // メッセージを合わせる(完了の応答、履歴、配信に、共通の手順)。
  private merge(message: Message): void {
    const partner = this.state.partner;
    // 開いている会話のものでないメッセージは、捨てる(WS-D5)。
    if (!partner || message.partnerId !== partner.id) return;

    let messages = this.state.messages;
    // 同じ位置のメッセージが、既にある場合は、加えない。ない場合は、位置の昇順の位置に加える。届いた順には、依らない(WS-12)。
    if (!messages.some((m) => m.position === message.position)) {
      const index = messages.findIndex((m) => m.position > message.position);
      messages =
        index === -1
          ? [...messages, message]
          : [...messages.slice(0, index), message, ...messages.slice(index)];
    }
    // 同じ送信の識別子の、完了を待っている送信は、取り除く(完了)。
    // 完了の応答と、同じメッセージの配信は、どちらが先に届いても、1つのメッセージになる(WS-11)。
    let outgoing = this.state.outgoing;
    if (message.sendId !== undefined && outgoing.some((o) => o.sendId === message.sendId)) {
      outgoing = outgoing.filter((o) => o.sendId !== message.sendId);
      this.attempts.delete(message.sendId);
    }
    if (messages !== this.state.messages || outgoing !== this.state.outgoing) {
      this.update({ messages, outgoing });
    }
  }

  private removeOutgoing(sendId: string): void {
    this.attempts.delete(sendId);
    if (this.state.outgoing.some((o) => o.sendId === sendId)) {
      this.update({ outgoing: this.state.outgoing.filter((o) => o.sendId !== sendId) });
    }
  }

  private replaceOutgoing(sendId: string, next: Outgoing): void {
    this.update({ outgoing: this.state.outgoing.map((o) => (o.sendId === sendId ? next : o)) });
  }

  private bodyOf(sendId: string): string {
    return this.state.outgoing.find((o) => o.sendId === sendId)?.body ?? '';
  }

  private findUser(userId: string): User | undefined {
    const users = this.state.users;
    return Array.isArray(users) ? users.find((u) => u.id === userId) : undefined;
  }

  private update(patch: Partial<ChatState>): void {
    this.state = { ...this.state, ...patch };
    for (const listener of this.listeners) listener(this.state);
  }
}

function toRejectReason(code: string): RejectReason {
  return (KNOWN_REASONS as readonly string[]).includes(code) ? (code as RejectReason) : 'other';
}

// Unicode の符号位置の数を数える。
export function countCodePoints(text: string): number {
  return Array.from(text).length;
}
