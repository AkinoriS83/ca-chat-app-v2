// 接続。配信の接続を開き、切れたことを検知して、再接続を試みる(RC-D1、RC-D2)。切断の表示は、部分のうちでは、ここだけが書く。
// 状態と手順の、ほかの部分のファイルを、import しない。またがる出来事は、窓口(chat.ts)が配る。

import type { Attempt } from './attempt';
import { fetchWithin, isSessionInvalid, WAIT_MS } from './request';
import type { StoreFor } from './store';
import type { Message, NumberedProfile, Presence, Transport } from './types';

// 配信の接続から、何も(合図、メッセージ、プレゼンスの変化、プロフィールの変更)受け取らない場合に、切れたものとして扱うまでの時間。
// 30秒(仕様「値」)より短く、サーバーが合図を送る間隔(10秒)の2倍より長い。間隔を変える場合は、両方を見直す。
export const ALIVE_WAIT_MS = 25_000;

// 再接続を試みるまでの待ち(RC-D2)。失敗が続いた回数の位置の値を使い、尽きた後は、最後の値を使う。
export const RETRY_DELAYS_MS: readonly number[] = [1_000, 2_000, 4_000, 8_000, 16_000, 30_000];

type Timer = ReturnType<typeof setTimeout> | undefined;

// 再接続の、1回の試み。閉じた接続と、終えた試みから届いたものを、見分ける目印でもある。
type Trial = {
  connected: boolean; // 配信の接続が成り立った
  syncing: number; // 結果を待っている、合わせるための取得の数
};

// 窓口から受け取る関数。
export type ConnectionEvents = {
  // 接続が成り立った。受け取った側は、この呼び出しの中で、合わせるための取得を、試みに加える。
  established: (attempt: Attempt) => void;
  // 試みが失敗した。受け取った側は、合わせるための取得を、やめる。
  failed: () => void;
  // メッセージが届いた。
  arrived: (message: Message) => void;
  // プレゼンスの変化が届いた。
  presenceChanged: (presence: Presence) => void;
  // プロフィールの変更が届いた。
  profileChanged: (profile: NumberedProfile) => void;
  // ログイン状態を失った。
  sessionLost: () => void;
};

export class Connection {
  private closeStream: (() => void) | null = null;
  // 今の試み。試みていない間(次の試みを待っている、止めた)は、null である。
  private trial: Trial | null = null;
  // 続けて失敗した試みの数。復帰すると、0 に戻す。
  private failures = 0;
  // 接続が成り立つまでの待ち、受け取らない時間の待ち、次の試みまでの待ち。
  private connectTimer: Timer;
  private aliveTimer: Timer;
  private retryTimer: Timer;
  // 接続が成り立たなかった試みの後の、ログイン状態を知るための取得を、待っている。重ねては、求めない。
  private probing = false;
  // ログイン状態が替わるたびに、進める。替わる前の、ログイン状態を知るための取得の結果を、捨てるためである。
  private session = 0;

  constructor(
    private readonly store: StoreFor<'connection'>,
    private readonly transport: Transport,
    private readonly events: ConnectionEvents,
  ) {}

  // 再接続の1回の試みを始める(RC-D2)。チャットの画面に替えたときの、最初の接続も、試みとして扱う。
  // 接続を開き、成り立つのを、10秒まで待つ。成り立つと、受け取らない時間の待ちを始め、成り立ったことを知らせる。
  // 知らせを受けた側が、合わせるための取得を求めて、試みに加える。
  startAttempt(): void {
    this.retryTimer = undefined;
    const trial: Trial = { connected: false, syncing: 0 };
    this.trial = trial;
    const current = () => this.trial === trial;
    this.connectTimer = setTimeout(() => {
      if (current()) this.attemptFailed();
    }, WAIT_MS);
    this.closeStream = this.transport.openStream({
      onOpen: () => {
        if (!current() || trial.connected) return;
        clearTimeout(this.connectTimer);
        trial.connected = true;
        this.restartAliveWait();
        const attempt = this.attemptOf(trial);
        // 知らせの間は、自分も加わっておく。加わり終える前に、合わせ終えたことにしないためである。
        const joining = attempt.join();
        this.events.established(attempt);
        joining.done();
      },
      onAlive: () => {
        if (current() && trial.connected) this.restartAliveWait();
      },
      onMessage: (message) => {
        // 閉じた接続から届いたメッセージは、捨てる。合わせ終える前でも、届いたものは、今の通りに合わせる(RC-18)。
        if (!current()) return;
        if (trial.connected) this.restartAliveWait();
        this.events.arrived(message);
      },
      onPresence: (presence) => {
        // メッセージと同じ扱いである。
        if (!current()) return;
        if (trial.connected) this.restartAliveWait();
        this.events.presenceChanged(presence);
      },
      onProfile: (profile) => {
        // メッセージと同じ扱いである。
        if (!current()) return;
        if (trial.connected) this.restartAliveWait();
        this.events.profileChanged(profile);
      },
      onInvalidated: () => {
        if (current()) this.events.sessionLost();
      },
      onClose: () => {
        if (current()) this.attemptFailed();
      },
    });
  }

  // 配信の接続を閉じ、試みと、その待ちを、すべてやめて、接続についての、状態に含めない値を、消す。
  // 前の、ログイン状態を知るための取得の結果を、捨てるようにする。
  reset(): void {
    this.stopStream();
    this.failures = 0;
    this.session++;
    this.probing = false;
  }

  // 受け取らない時間の待ちを、始め直す。尽きると、閉じられた場合と、同じに扱う(RC-D1)。
  private restartAliveWait(): void {
    clearTimeout(this.aliveTimer);
    const trial = this.trial;
    this.aliveTimer = setTimeout(() => {
      if (this.trial === trial) this.attemptFailed();
    }, ALIVE_WAIT_MS);
  }

  // 配信の接続を閉じ、試みの待ちを、すべてやめる。この後に、閉じた接続から届いたものは、捨てる。
  private stopStream(): void {
    clearTimeout(this.connectTimer);
    clearTimeout(this.aliveTimer);
    clearTimeout(this.retryTimer);
    this.connectTimer = this.aliveTimer = this.retryTimer = undefined;
    this.closeStream?.();
    this.closeStream = null;
    this.trial = null;
  }

  // 成り立った試みを、合わせるための取得に渡す形にする。約束は、attempt.ts にある。
  private attemptOf(trial: Trial): Attempt {
    return {
      join: () => {
        trial.syncing++;
        return {
          // 終えた試み(失敗した、止めた)への結果は、捨てる。
          done: () => {
            if (this.trial !== trial) return;
            trial.syncing--;
            if (trial.syncing === 0) this.synced();
          },
          fail: () => {
            if (this.trial === trial) this.attemptFailed();
          },
        };
      },
    };
  }

  // 接続が切れた、または、試みが失敗した(閉じられた。10秒のうちに成り立たない。受け取らない時間の待ちが尽きた。
  // 合わせるための取得が失敗した)。示していた内容は、変えない(RC-01)。
  //
  // 接続を閉じ、合わせるための取得を、やめさせ、切断を示して、次の試みを待つ。待ちは、失敗した時点から数える。
  // 復帰している状態で切れた場合と、最初の接続が成り立たない場合は、続けて失敗した数が0であり、1秒後に試みる。
  private attemptFailed(): void {
    const wasConnected = this.trial?.connected ?? false;
    this.stopStream();
    this.events.failed();
    if (this.store.state.connection !== 'lost') this.store.update({ connection: 'lost' });
    const delay = RETRY_DELAYS_MS[Math.min(this.failures, RETRY_DELAYS_MS.length - 1)];
    this.failures++;
    this.retryTimer = setTimeout(() => this.startAttempt(), delay);
    if (!wasConnected) this.probeSession();
  }

  // 合わせ終えた(加わった、合わせるための取得が、すべて終わった)。続けて失敗した数を、0 に戻し、切断を示していれば、
  // 復帰を示す。それより前には、表示を変えない(RC-18)。
  private synced(): void {
    this.failures = 0;
    if (this.store.state.connection === 'lost') this.store.update({ connection: 'restored' });
  }

  // 接続が成り立たなかった試みの後に、一覧を、先頭から1度取得して、ログイン状態が無効であるかを知る。
  //
  // 結果は、画面に示さない。示すと、切断を示している間、試みのたびに、一覧を置き換え、続きとして示していた会話を、
  // 繰り返し外すためである。ログイン状態が無効であるとして拒否された場合だけ、ログイン状態を失ったものとして扱う。
  // ほかの結果は、成功を含めて、捨て、試みの成否と、次の試みの時点を、変えない。次の試みと重なっても、扱いは、変えない。
  private probeSession(): void {
    if (this.probing) return;
    this.probing = true;
    const session = this.session;
    fetchWithin(
      (signal) => this.transport.listConversations(null, signal),
      (result) => {
        if (this.session !== session) return;
        this.probing = false;
        if (isSessionInvalid(result)) this.events.sessionLost();
      },
    );
  }
}
