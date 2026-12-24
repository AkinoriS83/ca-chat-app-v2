// 一覧。会話の一覧を取得し(最初の取得、続き、取得し直し)、復帰のときに合わせ、届いたメッセージを反映する。
// 状態と手順の、ほかの部分のファイルを、import しない。またがる出来事は、窓口(chat.ts)が配る。

import type { Attempt, Sync } from './attempt';
import { fetchWithin, isSessionInvalid } from './request';
import type { StoreFor } from './store';
import type { ChatState, Conversation, Message, NumberedProfile, Page, Presence, Transport } from './types';

// 一覧が書ける、状態の項目。
type Own = 'conversations' | 'conversationList' | 'moreConversations';
type Patch = Partial<Pick<ChatState, Own>>;

// 窓口から受け取る関数。
export type ListEvents = {
  // 取得の結果を当てるときに、添えられていたプレゼンスを渡す。捨てる結果からは、呼ばない。
  presencesFetched: (presences: Presence[]) => void;
  // 同じく、添えられていたプロフィール(本人と、返った会話の相手)を渡す。捨てる結果からは、呼ばない。
  profilesFetched: (profiles: NumberedProfile[]) => void;
  // ログイン状態を失った。
  sessionLost: () => void;
};

export class ConversationList {
  // ログイン状態が替わるたびと、合わせるための一覧の取得を求めた時点と、その結果で置き換えた時点で、進める。
  // それより前に求めた、一覧の取得(最初の取得、取得し直し、続き)の結果を、捨てるためである。会話を替えても、進めない。
  private listGen = 0;
  // 一覧の続きの取得を求めた時点の listGen。
  private moreGen = -1;
  // 一覧の続きを求める起点。状態には、含めない(画面に示さないため)。
  private moreAfter: string | null = null;
  // 先頭からの取得(最初の取得と、取得し直し)を、待っている。重ねては、取得しない。
  private headFetching = false;
  // 先頭からの取得の間に、一覧にない相手から届いた、相手のID。
  private arrivedDuringHead = new Set<string>();
  // 一覧にない相手から届いた、最も大きい位置のメッセージ。その相手が、どの取得の結果で一覧に加わっても、当てる。
  private readonly arrived = new Map<string, Message>();
  // 引き受けている、合わせるための、一覧の取得。引き受けていなければ、null である。
  private listSync: Sync | null = null;
  // 合わせるための、一覧の取得を求めてから、置き換えるまでの間に届いたメッセージ。相手ごとに、位置の最も大きいもの。
  private arrivedDuringSync = new Map<string, Message>();

  constructor(
    private readonly store: StoreFor<Own>,
    private readonly transport: Transport,
    private readonly events: ListEvents,
  ) {}

  // 一覧の最初の取得を求める(チャットの画面に替えたとき)。
  fetchFirst(): void {
    this.fetchHead(true);
  }

  // 一覧の最初の取得を、やり直す。取得できなかった場合にだけ、行う。
  retry(): void {
    if (this.store.state.screen !== 'chat' || this.store.state.conversationList !== 'failed') return;
    this.fetchHead(true);
  }

  // 一覧の続きを、取得する。続きが求められる場合と、取得できなかった場合にだけ、行う。重ねては、取得しない。
  loadMore(): void {
    const { screen, moreConversations } = this.store.state;
    if (screen !== 'chat' || (moreConversations !== 'available' && moreConversations !== 'failed')) return;
    const gen = this.listGen;
    this.moreGen = gen;
    this.store.update({ moreConversations: 'loading' });
    fetchWithin(
      (signal) => this.transport.listConversations(this.moreAfter, signal),
      (result) => {
        // ログイン状態が替わった後と、合わせるための取得を求めた後に届いた結果は、捨てる。会話を替えても、捨てない。
        // 置き換える前の起点の続きを当てると、起点が、古いものに替わるためである(RC-07)。
        if (this.listGen !== gen) return;
        if (isSessionInvalid(result)) {
          this.events.sessionLost();
          return;
        }
        if (result.kind !== 'ok') {
          this.store.update({ moreConversations: 'failed' });
          return;
        }
        this.moreAfter = result.value.next;
        this.events.presencesFetched(result.value.presences);
        this.events.profilesFetched([result.value.me, ...result.value.partners]);
        this.mergeConversations(result.value.items, {
          moreConversations: result.value.next === null ? 'none' : 'available',
        });
      },
    );
  }

  // 合わせるための、一覧の取得を求める(RC-D3)。結果で、一覧、続きの有無、起点を、置き換える。
  //
  // 求めた時点で、待っている、ほかの一覧の取得(最初の取得、取得し直し、続き)の結果を捨てる。
  // 取得できなかったことを示している一覧は、待っている表示に替える。
  sync(attempt: Attempt): void {
    const sync = attempt.join();
    this.listSync = sync;
    this.listGen++;
    // 先頭からの取得を待っている間と同じく、一覧にない相手から届いても、取得し直さない。置き換えた後に、当て直す。
    this.headFetching = true;
    this.arrivedDuringHead = new Set();
    this.arrivedDuringSync = new Map();
    if (this.store.state.conversationList === 'failed') this.store.update({ conversationList: 'loading' });
    fetchWithin(
      (signal) => this.transport.listConversations(null, signal),
      (result) => {
        // 手放した取得(試みが失敗した、ログイン状態が替わった)の結果は、捨てる。
        if (this.listSync !== sync) return;
        if (isSessionInvalid(result)) {
          this.events.sessionLost();
          return;
        }
        if (result.kind !== 'ok') {
          // 片付けは、試みが失敗したことの知らせを受けて、行う(abandonSync)。
          sync.fail();
          return;
        }
        this.events.presencesFetched(result.value.presences);
        this.events.profilesFetched([result.value.me, ...result.value.partners]);
        this.replaceList(result.value);
        sync.done();
      },
    );
  }

  // 合わせるための、一覧の取得を、やめる(試みが失敗した)。手放して、結果を捨てる。
  // 求めた時点で結果を捨てた、一覧の最初の取得と、続きの取得は、取得できなかったことを示す。
  abandonSync(): void {
    if (!this.listSync) return;
    this.listSync = null;
    this.headFetching = false;
    this.arrivedDuringSync = new Map();
    const patch: Patch = {};
    if (this.store.state.conversationList === 'loading') patch.conversationList = 'failed';
    if (this.store.state.moreConversations === 'loading' && this.moreGen !== this.listGen) {
      patch.moreConversations = 'failed';
    }
    this.store.update(patch);
  }

  // 届いたメッセージ(配信と、送信の完了の応答)を、一覧に合わせる。開いている会話のものに、限らない。
  //
  // 一覧にある相手であれば、位置の大きい方を採り、並べ直す。
  // 一覧にない相手であれば、覚えておき、先頭から取得し直す。開いている会話の相手でも、同じである。
  // 最初の取得が、取得できなかった間は、取得し直さない。利用者がやり直せば、結果に含まれる。
  merge(message: Message): void {
    if (this.store.state.screen !== 'chat') return;
    const id = message.partnerId;
    if (this.listSync) {
      const during = this.arrivedDuringSync.get(id);
      if (!during || message.position > during.position) this.arrivedDuringSync.set(id, message);
    }
    const current = this.store.state.conversations.find((c) => c.partnerId === id);
    if (current) {
      if (message.position <= current.lastPosition) return;
      const updated = { ...current, lastPosition: message.position, lastSentAt: message.sentAt };
      this.store.update({
        conversations: this.store.state.conversations.map((c) => (c === current ? updated : c)).sort(compareConversations),
      });
      return;
    }
    const known = this.arrived.get(id);
    if (!known || message.position > known.position) this.arrived.set(id, message);
    if (this.headFetching) {
      this.arrivedDuringHead.add(id);
      return;
    }
    if (this.store.state.conversationList === 'loaded') this.fetchHead(false);
  }

  // 一覧についての、状態に含めない値を、消す。前の取得の結果を、捨てるようにする。
  reset(): void {
    this.listGen++;
    this.moreAfter = null;
    this.headFetching = false;
    this.arrivedDuringHead = new Set();
    this.arrived.clear();
    this.listSync = null;
    this.arrivedDuringSync = new Map();
  }

  // 合わせるための、一覧の取得の結果で、置き換える。
  //
  // 置き換えた時点でも、待っている、ほかの一覧の取得の結果を捨てる。前の起点の続きが混ざると、起点が、古いものに替わる。
  // 求めてから置き換えるまでの間に届いたメッセージは、届いたときと同じ手順で、当て直す。結果にない会話は、一覧から外れ、
  // そこに届いたメッセージは、一覧にない相手から届いた場合の、取得し直しになり、欠けない。
  private replaceList(result: Page<Conversation>): void {
    this.listGen++;
    this.listSync = null;
    this.headFetching = false;
    this.arrivedDuringHead = new Set();
    this.moreAfter = result.next;
    this.mergeConversations(
      result.items,
      { conversationList: 'loaded', moreConversations: result.next === null ? 'none' : 'available' },
      [],
    );
    const replay = [...this.arrivedDuringSync.values()];
    this.arrivedDuringSync = new Map();
    let missing = false;
    for (const message of replay) {
      if (this.inList(message.partnerId)) {
        this.merge(message);
        continue;
      }
      const known = this.arrived.get(message.partnerId);
      if (!known || message.position > known.position) this.arrived.set(message.partnerId, message);
      missing = true;
    }
    if (missing) this.fetchHead(false);
  }

  // 会話の一覧を、先頭から取得する。initial は、最初の取得(やり直しを含む)であり、そのほかは、取得し直しである(ADR-0020)。
  //
  // 取得し直しでは、続きの有無と、起点を、変えず、失敗を示さない。
  // 取得の間に、一覧にない相手から届き、その相手が、結果にもない場合に限り、終わった後に、もう一度取得し直す。
  // 取得を始める前に届いた相手が、結果にない場合は、取得し直さない(サーバーの時計が戻った場合に、繰り返さないため)。
  private fetchHead(initial: boolean): void {
    const gen = this.listGen;
    this.headFetching = true;
    this.arrivedDuringHead = new Set();
    if (initial) this.store.update({ conversationList: 'loading', moreConversations: 'none' });
    fetchWithin(
      (signal) => this.transport.listConversations(null, signal),
      (result) => {
        if (this.listGen !== gen) return;
        this.headFetching = false;
        if (isSessionInvalid(result)) {
          this.events.sessionLost();
          return;
        }
        if (result.kind !== 'ok') {
          if (initial) this.store.update({ conversationList: 'failed' });
          return;
        }
        if (initial) this.moreAfter = result.value.next;
        this.events.presencesFetched(result.value.presences);
        this.events.profilesFetched([result.value.me, ...result.value.partners]);
        this.mergeConversations(
          result.value.items,
          initial
            ? { conversationList: 'loaded', moreConversations: result.value.next === null ? 'none' : 'available' }
            : {},
        );
        const missing = [...this.arrivedDuringHead].some((id) => !this.inList(id));
        if (missing) this.fetchHead(false);
      },
    );
  }

  private inList(partnerId: string): boolean {
    return this.store.state.conversations.some((c) => c.partnerId === partnerId);
  }

  // 取得の結果を、一覧に合わせる。相手ごとに、位置の大きい方を採り、並べ直す。結果の届く順には、依らない。
  // 一覧にない相手から届いて、覚えていたメッセージは、その相手が加わるときに、当てる。
  // base は、合わせる先の一覧であり、置き換える場合は、空である。
  private mergeConversations(
    incoming: Conversation[],
    patch: Patch,
    base: Conversation[] = this.store.state.conversations,
  ): void {
    const byPartner = new Map(base.map((c) => [c.partnerId, c]));
    for (const conversation of incoming) {
      let next = conversation;
      const pending = this.arrived.get(conversation.partnerId);
      if (pending) {
        this.arrived.delete(conversation.partnerId);
        if (pending.position > next.lastPosition) {
          next = { ...next, lastPosition: pending.position, lastSentAt: pending.sentAt };
        }
      }
      const current = byPartner.get(conversation.partnerId);
      if (!current || next.lastPosition > current.lastPosition) byPartner.set(conversation.partnerId, next);
    }
    this.store.update({ conversations: [...byPartner.values()].sort(compareConversations), ...patch });
  }
}

// 一覧の並び(ADR-0019)。最後のメッセージの送信の日時、相手のIDの順に、文字列のまま比べ、どちらも、大きい方を先とする。
// サーバーの問い合わせと、同じ規則である。変える場合は、両方を直す。
function compareConversations(a: Conversation, b: Conversation): number {
  if (a.lastSentAt !== b.lastSentAt) return a.lastSentAt > b.lastSentAt ? -1 : 1;
  if (a.partnerId !== b.partnerId) return a.partnerId > b.partnerId ? -1 : 1;
  return 0;
}
