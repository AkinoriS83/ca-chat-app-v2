// 通信。操作の要求(fetch)と、配信の受信(WebSocket)。chat/ が定義する Transport を実装する。
// 要求は、同じオリジンの、相対の経路へ送る(ADR-0005)。ログイン状態を示す資格(Cookie)は、ブラウザが付ける。
// このプログラムは、資格を読めず、扱わない(ADR-0013)。

import type {
  Conversation,
  ConversationPage,
  Field,
  HistoryPage,
  Message,
  NumberedProfile,
  Page,
  Presence,
  Profile,
  Result,
  Transport,
} from '../chat/types';

// ログイン状態を見分ける値を、要求に入れる場所。操作の要求は、ヘッダーに、配信の接続の要求は、問い合わせの引数に入れる。
// ブラウザは、WebSocket の接続の要求に、ヘッダーを加えられないためである。
const SESSION_MARK_HEADER = 'X-Session-Mark';
const STREAM_MARK_PARAM = 'mark';

const FIELDS: readonly Field[] = ['handle', 'displayName', 'secret'];

type Session = { mark: string; me: NumberedProfile };

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

function isProfile(value: unknown): value is Profile {
  return (
    isRecord(value) &&
    typeof value.id === 'string' &&
    typeof value.handle === 'string' &&
    typeof value.displayName === 'string'
  );
}

function isNumberedProfile(value: unknown): value is NumberedProfile {
  return isRecord(value) && typeof value.seq === 'number' && isProfile(value);
}

function isSession(value: unknown): value is Session {
  return isRecord(value) && typeof value.mark === 'string' && isNumberedProfile(value.me);
}

function isMessage(value: unknown): value is Message {
  return (
    isRecord(value) &&
    typeof value.partnerId === 'string' &&
    typeof value.position === 'number' &&
    typeof value.senderId === 'string' &&
    typeof value.body === 'string' &&
    typeof value.sentAt === 'string' &&
    (value.sendId === undefined || typeof value.sendId === 'string')
  );
}

function isPresence(value: unknown): value is Presence {
  return (
    isRecord(value) &&
    typeof value.userId === 'string' &&
    typeof value.online === 'boolean' &&
    typeof value.seq === 'number'
  );
}

// 応答の中の、1つの会話。相手のプロフィールと、プレゼンスが、添えられている。
type ConversationEntry = Omit<Conversation, 'partnerId'> & { partner: NumberedProfile; presence: Presence };

function isConversationEntry(value: unknown): value is ConversationEntry {
  return (
    isRecord(value) &&
    isNumberedProfile(value.partner) &&
    typeof value.lastPosition === 'number' &&
    typeof value.lastSentAt === 'string' &&
    isPresence(value.presence)
  );
}

// 分けて取得する応答。items は、key の項目の配列であり、要素は、すべて isItem を満たす。
// next は、文字列か null でなければ、処理の失敗とする(項目がない場合を含む)。
function parsePage<T>(body: unknown, key: string, isItem: (value: unknown) => value is T): Page<T> | undefined {
  if (!isRecord(body)) return undefined;
  const items = body[key];
  if (!Array.isArray(items) || !items.every(isItem)) return undefined;
  if (body.next !== null && typeof body.next !== 'string') return undefined;
  return { items, next: body.next };
}

// 一覧の応答。相手のプロフィールと、プレゼンスは、番号を、画面に示す状態に含めないために、会話から分ける。
// me は、番号のあるプロフィールでなければ、処理の失敗とする(項目がない場合を含む)。
function parseConversations(body: unknown): ConversationPage | undefined {
  const page = parsePage(body, 'conversations', isConversationEntry);
  if (!page || !isRecord(body) || !isNumberedProfile(body.me)) return undefined;
  return {
    items: page.items.map(({ partner, lastPosition, lastSentAt }) => ({
      partnerId: partner.id,
      lastPosition,
      lastSentAt,
    })),
    next: page.next,
    presences: page.items.map((entry) => entry.presence),
    me: body.me,
    partners: page.items.map((entry) => entry.partner),
  };
}

// 履歴の応答。presence は、プレゼンスか null、partner は、番号のあるプロフィールか null でなければ、処理の失敗とする(項目がない場合を含む)。
function parseHistory(body: unknown): HistoryPage | undefined {
  const page = parsePage(body, 'messages', isMessage);
  if (!page || !isRecord(body)) return undefined;
  const { presence, partner } = body;
  if (presence !== null && !isPresence(presence)) return undefined;
  if (partner !== null && !isNumberedProfile(partner)) return undefined;
  return { ...page, presence, partner };
}

// 成功の応答のうち、内容を使わないもの(本体は、空のオブジェクト)。
function parseEmpty(body: unknown): null | undefined {
  return isRecord(body) ? null : undefined;
}

function messagesPath(partner: string): string {
  return `/api/partners/${encodeURIComponent(partner)}/messages`;
}

export function createTransport(): Transport {
  // ログイン状態を見分ける値。ページの中にだけ持つ。ブラウザの保管の機能には、置かない。
  let mark: string | null = null;

  // 要求を送り、応答を、Result に直す。見分ける値を、要求に付けるのは、この関数だけである。
  // 200 は ok、400 番台は rejected(符号を、理由とする)、500 番台は failed、応答を得られなかった場合は unreachable。
  // 応答の本体を、読めなかった場合は、failed とする。
  async function request<T>(
    method: 'GET' | 'POST',
    path: string,
    parse: (body: unknown) => T | undefined,
    options: { json?: unknown; signal?: AbortSignal } = {},
  ): Promise<Result<T>> {
    const headers: Record<string, string> = {};
    if (mark !== null) headers[SESSION_MARK_HEADER] = mark;
    const init: RequestInit = { method, headers, signal: options.signal };
    if (options.json !== undefined) {
      headers['Content-Type'] = 'application/json';
      init.body = JSON.stringify(options.json);
    }

    let response: Response;
    try {
      response = await fetch(path, init);
    } catch {
      // 通信の失敗と、取り消し。
      return { kind: 'unreachable' };
    }
    let body: unknown;
    try {
      body = await response.json();
    } catch {
      return { kind: 'failed' };
    }
    if (response.status === 200) {
      const value = parse(body);
      return value === undefined ? { kind: 'failed' } : { kind: 'ok', value };
    }
    if (response.status >= 400 && response.status < 500) {
      if (!isRecord(body) || typeof body.error !== 'string') return { kind: 'failed' };
      if (!Array.isArray(body.fields)) return { kind: 'rejected', reason: body.error };
      const fields = FIELDS.filter((field) => (body.fields as unknown[]).includes(field));
      return { kind: 'rejected', reason: body.error, fields };
    }
    return { kind: 'failed' };
  }

  // ログイン状態の応答から、見分ける値を覚えて、本人のプロフィールを返す。
  function remember(session: Session): NumberedProfile {
    mark = session.mark;
    return session.me;
  }

  return {
    currentSession(signal) {
      return request(
        'GET',
        '/api/session',
        (body) => {
          if (!isRecord(body)) return undefined;
          if (body.session === null) return null;
          return isSession(body.session) ? remember(body.session) : undefined;
        },
        { signal },
      );
    },

    login(contact, secret, signal) {
      return request(
        'POST',
        '/api/session/login',
        (body) => (isRecord(body) && isSession(body.session) ? remember(body.session) : undefined),
        { json: { contact, secret }, signal },
      );
    },

    logout(signal) {
      return request('POST', '/api/session/logout', parseEmpty, { json: {}, signal });
    },

    requestRegistration(contact, language, signal) {
      return request('POST', '/api/registrations', parseEmpty, { json: { contact, language }, signal });
    },

    checkRegistration(credential, signal) {
      return request('POST', '/api/registrations/check', parseEmpty, { json: { credential }, signal });
    },

    completeRegistration(credential, handle, displayName, secret, signal) {
      return request('POST', '/api/registrations/complete', parseEmpty, {
        json: { credential, handle, displayName, secret },
        signal,
      });
    },

    requestSecretReset(contact, language, signal) {
      return request('POST', '/api/secret-resets', parseEmpty, { json: { contact, language }, signal });
    },

    checkSecretReset(credential, signal) {
      return request('POST', '/api/secret-resets/check', parseEmpty, { json: { credential }, signal });
    },

    completeSecretReset(credential, secret, signal) {
      return request('POST', '/api/secret-resets/complete', parseEmpty, { json: { credential, secret }, signal });
    },

    changeSecret(currentSecret, newSecret, signal) {
      return request('POST', '/api/account/secret', parseEmpty, { json: { currentSecret, newSecret }, signal });
    },

    requestContactChange(currentSecret, newContact, language, signal) {
      return request('POST', '/api/account/contact-changes', parseEmpty, {
        json: { currentSecret, newContact, language },
        signal,
      });
    },

    completeContactChange(credential, signal) {
      return request('POST', '/api/account/contact-changes/complete', parseEmpty, { json: { credential }, signal });
    },

    editProfile(handle, displayName, signal) {
      return request(
        'POST',
        '/api/account/profile',
        (body) => (isRecord(body) && isNumberedProfile(body.profile) ? body.profile : undefined),
        { json: { handle, displayName }, signal },
      );
    },

    findPartner(handle, signal) {
      return request(
        'POST',
        '/api/partner-lookup',
        (body) => (isRecord(body) && isProfile(body.partner) ? body.partner : undefined),
        { json: { handle }, signal },
      );
    },

    listConversations(after, signal) {
      const query = after === null ? '' : `?after=${encodeURIComponent(after)}`;
      return request('GET', `/api/conversations${query}`, parseConversations, { signal });
    },

    readHistory(partner, before, signal) {
      const query = before === null ? '' : `?before=${encodeURIComponent(before)}`;
      return request('GET', messagesPath(partner) + query, parseHistory, { signal });
    },

    sendMessage(partner, sendId, body) {
      return request(
        'POST',
        messagesPath(partner),
        (responseBody) =>
          isRecord(responseBody) && isMessage(responseBody.message) ? responseBody.message : undefined,
        { json: { sendId, body } },
      );
    },

    openStream(handlers) {
      const scheme = location.protocol === 'https:' ? 'wss:' : 'ws:';
      const socket = new WebSocket(
        `${scheme}//${location.host}/api/stream?${STREAM_MARK_PARAM}=${encodeURIComponent(mark ?? '')}`,
      );
      let closed = false;
      socket.addEventListener('message', (event) => {
        if (closed || typeof event.data !== 'string') return;
        let frame: unknown;
        try {
          frame = JSON.parse(event.data);
        } catch {
          return;
        }
        if (!isRecord(frame)) return;
        // 知らない種類のものは、読み飛ばす。
        if (frame.type === 'alive') {
          handlers.onAlive();
        } else if (frame.type === 'message' && isMessage(frame.message)) {
          handlers.onMessage(frame.message);
        } else if (frame.type === 'presence' && isPresence(frame.presence)) {
          handlers.onPresence(frame.presence);
        } else if (frame.type === 'profile' && isNumberedProfile(frame.profile)) {
          handlers.onProfile(frame.profile);
        } else if (frame.type === 'session_invalidated') {
          handlers.onInvalidated();
        }
      });
      socket.addEventListener('open', () => {
        if (!closed) handlers.onOpen();
      });
      // 閉じられたことを伝える。成り立たなかった場合も、close が届く。検知と再接続は、状態と手順が行う。
      socket.addEventListener('close', () => {
        if (closed) return;
        closed = true;
        handlers.onClose();
      });
      return () => {
        closed = true;
        socket.close();
      };
    },

    forgetSession() {
      mark = null;
    },
  };
}
