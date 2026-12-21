// 状態と手順の部分が、共に使う補助。状態を持たない。

import type { Result } from './types';

// 操作の完了を待つ時間(仕様「値」)。配信の接続が成り立つのと、合わせるための取得を待つ時間も、同じである。
export const WAIT_MS = 10_000;

// ログイン状態がない、または、無効な操作の拒否の符号。
const SESSION_INVALID = 'session_invalid';

// 加える取得(一覧の、先頭からの取得と、続きの取得、遡る取得)を、行う。
// 10秒のうちに、結果が届かない場合は、取得できなかったものとし、要求を取り消す。待ちが尽きた後の結果は、捨てる。
export function fetchWithin<T>(
  call: (signal: AbortSignal) => Promise<Result<T>>,
  done: (result: Result<T>) => void,
): void {
  const controller = new AbortController();
  let finished = false;
  const timer = setTimeout(() => {
    finished = true;
    controller.abort();
    done({ kind: 'unreachable' });
  }, WAIT_MS);
  void call(controller.signal).then((result) => {
    if (finished) return;
    finished = true;
    clearTimeout(timer);
    done(result);
  });
}

export function isSessionInvalid(result: Result<unknown>): boolean {
  return result.kind === 'rejected' && result.reason === SESSION_INVALID;
}
