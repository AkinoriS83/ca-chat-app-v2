// 状態と手順が使う型。Svelte と、ブラウザの通信の機能に依らない。

export type User = { id: string; displayName: string };

export type Message = {
  partnerId: string; // この端末の利用者から見た、会話の相手
  position: number; // 保管した順の位置(会話ごとの連番)
  senderId: string;
  body: string;
  sentAt: string; // 協定世界時の、RFC 3339 の形
  sendId?: string; // 自分が送信者である場合にだけ、入る
};

export type RejectReason =
  | 'body_empty'
  | 'body_too_long'
  | 'body_invalid_char'
  | 'partner_is_self'
  | 'partner_not_found'
  | 'other';

// 完了を待っている、または、完了しなかった送信。会話の順序には、含めない(WS-D3)。
export type Outgoing = {
  sendId: string;
  body: string;
  status: 'sending' | 'failed' | 'rejected';
  reason?: RejectReason;
};

export type ChatState = {
  users: User[] | 'loading' | 'failed';
  me: User | null; // 選んだ利用者(WS-T2)
  partner: User | null; // 開いている会話の相手(WS-T3)
  history: 'none' | 'loading' | 'loaded' | 'failed';
  messages: Message[]; // 開いている会話の、完了したメッセージ。position の昇順
  outgoing: Outgoing[]; // 送信を求めた順
  inputError: 'body_too_long' | null; // 送る前に、端末が示す理由
};

export type Result<T> =
  | { kind: 'ok'; value: T }
  | { kind: 'rejected'; reason: string } // 拒否の応答
  | { kind: 'failed' } // 処理の失敗の応答
  | { kind: 'unreachable' }; // 応答を得られなかった

// 通信に求める操作。api/ が実装する。
export interface Transport {
  listUsers(): Promise<Result<User[]>>;
  readHistory(me: string, partner: string, signal: AbortSignal): Promise<Result<Message[]>>;
  sendMessage(me: string, partner: string, sendId: string, body: string): Promise<Result<Message>>;
  // 配信の接続を開く。戻り値は、接続を閉じる関数。
  openStream(me: string, onMessage: (m: Message) => void): () => void;
}
