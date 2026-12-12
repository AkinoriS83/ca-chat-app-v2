// 通信。操作の要求(fetch)と、配信の受信(WebSocket)。chat/ が定義する Transport を実装する。
// 要求は、同じオリジンの、相対の経路へ送る(ADR-0005)。

import type { Message, Result, Transport, User } from '../chat/types';

// 仮の身元(選んだ固定ユーザーのID)を、要求に入れる箇所。仮実装(WS-T2)であり、フェーズ1で、認証に替える。
const IDENTITY_HEADER = 'X-Provisional-User';
const STREAM_IDENTITY_PARAM = 'user';

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

function isUser(value: unknown): value is User {
  return isRecord(value) && typeof value.id === 'string' && typeof value.displayName === 'string';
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

// 応答を、Result に直す。
// 200 は ok、400 番台は rejected(符号を、理由とする)、500 番台は failed、応答を得られなかった場合は unreachable。
// 応答の本体を、読めなかった場合は、failed とする。
async function request<T>(
  path: string,
  init: RequestInit,
  parse: (body: unknown) => T | undefined,
): Promise<Result<T>> {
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
    return isRecord(body) && typeof body.error === 'string'
      ? { kind: 'rejected', reason: body.error }
      : { kind: 'failed' };
  }
  return { kind: 'failed' };
}

function messagesPath(partner: string): string {
  return `/api/partners/${encodeURIComponent(partner)}/messages`;
}

export function createTransport(): Transport {
  return {
    listUsers() {
      return request('/api/users', { method: 'GET' }, (body) =>
        isRecord(body) && Array.isArray(body.users) && body.users.every(isUser)
          ? (body.users as User[])
          : undefined,
      );
    },

    readHistory(me, partner, signal) {
      return request(
        messagesPath(partner),
        { method: 'GET', headers: { [IDENTITY_HEADER]: me }, signal },
        (body) =>
          isRecord(body) && Array.isArray(body.messages) && body.messages.every(isMessage)
            ? (body.messages as Message[])
            : undefined,
      );
    },

    sendMessage(me, partner, sendId, body) {
      return request(
        messagesPath(partner),
        {
          method: 'POST',
          headers: { [IDENTITY_HEADER]: me, 'Content-Type': 'application/json' },
          body: JSON.stringify({ sendId, body }),
        },
        (responseBody) =>
          isRecord(responseBody) && isMessage(responseBody.message) ? responseBody.message : undefined,
      );
    },

    openStream(me, onMessage) {
      const scheme = location.protocol === 'https:' ? 'wss:' : 'ws:';
      const socket = new WebSocket(
        `${scheme}//${location.host}/api/stream?${STREAM_IDENTITY_PARAM}=${encodeURIComponent(me)}`,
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
        // 知らない種類のメッセージは、読み飛ばす。
        if (isRecord(frame) && frame.type === 'message' && isMessage(frame.message)) {
          onMessage(frame.message);
        }
      });
      // 接続が切れた場合は、何もしない。表示も、再接続も、行わない(WS-D6)。
      return () => {
        closed = true;
        socket.close();
      };
    },
  };
}
