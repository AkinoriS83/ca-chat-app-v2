// 状態と手順の窓口。1つのタブの状態を持ち、利用者の操作と、通信の結果に応じて、状態を進める。
// Svelte と、ブラウザの通信の機能に依らない。ui/ と api/ を、import しない(ADR-0004)。
//
// 手順は、6つの部分(画面の操作、接続、一覧、開いている会話、プレゼンス、プロフィール)が持つ。窓口は、公開のメソッドを、部分へ取り次ぎ、
// 部分をまたがる出来事を配る。部分どうしは、互いの操作を呼ばず、互いの値を読まない(試みへ結果を返す呼び出しを除く。
// attempt.ts)。状態の置き場は、1つであり、部分が書けるのは、持ち分の項目だけである。me と、画面を替えるときの、
// すべての項目は、窓口だけが書く。

import { Connection } from './connection';
import { OpenConversation } from './conversation';
import { ConversationList } from './list';
import { Operations } from './operations';
import { PresenceBoard } from './presence';
import { ProfileBook } from './profiles';
import { noContactChange, noConversation, noList, noPresence, noProfileEdit, noSecretChange, Store } from './store';
import type { ChatState, DatedProfile, Language, Transport } from './types';

// 公開している定数。置き場所は、使う部分と、共通の補助である。
export { ALIVE_WAIT_MS, RETRY_DELAYS_MS } from './connection';
export { MAX_BODY_LENGTH } from './conversation';
export { WAIT_MS } from './request';

export type ChatDeps = {
  transport: Transport;
  // 送信の識別子を作る関数。起動のときに、ブラウザの標準の機能を渡す。
  newSendId: () => string;
};

export class Chat {
  private readonly store = new Store();
  private readonly operations: Operations;
  private readonly connection: Connection;
  private readonly list: ConversationList;
  private readonly conversation: OpenConversation;
  private readonly presence: PresenceBoard;
  private readonly profiles: ProfileBook;

  // 部分を作って、つなぐ。部分に渡す関数が、またがる出来事の配り方である。行う順を、変えない。
  constructor(private readonly deps: ChatDeps) {
    const { transport, newSendId } = deps;
    const sessionLost = () => this.sessionLost();
    this.presence = new PresenceBoard(this.store);
    this.profiles = new ProfileBook(this.store);
    this.operations = new Operations(this.store, transport, {
      enterChat: (me) => this.enterChat(me),
      // 相手を特定した。プロフィールを採ってから、会話を開く。IDがあって、プロフィールがない状態を、示さないためである。
      partnerFound: (partner) => {
        this.profiles.apply([partner]);
        this.conversation.open(partner.id);
      },
      // プロフィールの編集が完了した。
      profileSaved: (profile) => this.profiles.apply([profile]),
      sessionLost,
    });
    this.connection = new Connection(this.store, transport, {
      // 接続が成り立った。プレゼンスの番号を捨ててから、一覧、会話の順に、試みを渡す。
      // 番号を比べられるのは、この後に求めた取得と、この接続で届いた変化の間だけである。成り立つ前に求めた取得の結果は、
      // 一覧と、会話が、自分の目印で捨てる(ADR-0026)。プロフィールは、捨てない(ADR-0030)。
      established: (attempt) => {
        this.presence.forgetSeqs();
        this.list.sync(attempt);
        this.conversation.sync(attempt);
      },
      // 試みが失敗した。一覧、会話の順に、合わせるための取得を、やめさせる。
      failed: () => {
        this.list.abandonSync();
        this.conversation.abandonSync();
      },
      // メッセージが届いた。開いている会話に当て、続けて、一覧に当てる。
      arrived: (message) => {
        this.conversation.merge(message);
        this.list.merge(message);
      },
      // プレゼンスの変化が届いた。
      presenceChanged: (presence) => this.presence.apply([presence]),
      // プロフィールの変更が届いた。
      profileChanged: (profile) => this.profiles.apply([profile]),
      sessionLost,
    });
    this.list = new ConversationList(this.store, transport, {
      // 一覧の取得の結果に、プレゼンスが添えられていた。
      presencesFetched: (presences) => this.presence.apply(presences),
      // 一覧の取得の結果に、本人と、会話の相手のプロフィールが添えられていた。
      profilesFetched: (profiles) => this.profiles.apply(profiles),
      sessionLost,
    });
    this.conversation = new OpenConversation(this.store, transport, {
      // 送信が完了した。一覧に当てる。
      sent: (message) => this.list.merge(message),
      // 会話を開く取得の結果に、プレゼンスが添えられていた。
      presenceFetched: (presence) => this.presence.apply([presence]),
      // 会話を開く取得の結果に、相手のプロフィールが添えられていた。
      profileFetched: (profile) => this.profiles.apply([profile]),
      sessionLost,
      newSendId,
    });
  }

  getState(): ChatState {
    return this.store.state;
  }

  // 状態が変わるたびに、新しい値を知らせる。戻り値は、知らせを止める関数。
  subscribe(listener: (state: ChatState) => void): () => void {
    return this.store.subscribe(listener);
  }

  // 画面の操作(operations.ts)。

  // 起動。fragment は、開いた場所の断片である。省くと、前に受け取った断片で、やり直す。
  start(fragment?: string): void {
    this.operations.start(fragment);
  }

  showRegistrationRequest(): void {
    this.operations.showRegistrationRequest();
  }

  showLogin(): void {
    this.operations.showLogin();
  }

  requestRegistration(contact: string, language: Language): void {
    this.operations.requestRegistration(contact, language);
  }

  completeRegistration(handle: string, displayName: string, secret: string): void {
    this.operations.completeRegistration(handle, displayName, secret);
  }

  login(contact: string, secret: string): void {
    this.operations.login(contact, secret);
  }

  logout(): void {
    this.operations.logout();
  }

  showResetRequest(): void {
    this.operations.showResetRequest();
  }

  requestSecretReset(contact: string, language: Language): void {
    this.operations.requestSecretReset(contact, language);
  }

  completeSecretReset(secret: string): void {
    this.operations.completeSecretReset(secret);
  }

  openSecretChange(): void {
    this.operations.openSecretChange();
  }

  closeSecretChange(): void {
    this.operations.closeSecretChange();
  }

  changeSecret(currentSecret: string, newSecret: string): void {
    this.operations.changeSecret(currentSecret, newSecret);
  }

  openContactChange(): void {
    this.operations.openContactChange();
  }

  closeContactChange(): void {
    this.operations.closeContactChange();
  }

  requestContactChange(currentSecret: string, newContact: string, language: Language): void {
    this.operations.requestContactChange(currentSecret, newContact, language);
  }

  completeContactChange(): void {
    this.operations.completeContactChange();
  }

  openProfileEdit(): void {
    this.operations.openProfileEdit();
  }

  closeProfileEdit(): void {
    this.operations.closeProfileEdit();
  }

  updateProfile(handle: string, displayName: string): void {
    this.operations.updateProfile(handle, displayName);
  }

  findPartner(handle: string): void {
    this.operations.findPartner(handle);
  }

  // 一覧(list.ts)。

  retryConversations(): void {
    this.list.retry();
  }

  loadMoreConversations(): void {
    this.list.loadMore();
  }

  // 一覧から、会話を開く。一覧の相手として、相手の特定の成功と、同じ手順で開く(相手の特定を、呼ばない)。
  //
  // 相手の特定の完了を待つ間も、開ける。待ちを終え、後から届いた特定の結果は、捨てる。特定の失敗の表示は、消す。
  // ログアウトの完了を待つ間は、開けない(仕様「会話の一覧を見る」5)。
  // 秘密の変更、連絡先の変更の求め、プロフィールの編集の、完了を待つ間も、開ける。その待ちは、終えない。結果を、画面に示すためである。
  openFromList(partnerId: string): void {
    if (this.store.state.screen !== 'chat' || this.store.state.loggingOut) return;
    if (!this.store.state.conversations.some((c) => c.partnerId === partnerId)) return;
    this.operations.cancel();
    this.conversation.open(partnerId);
  }

  // 開いている会話(conversation.ts)。

  loadOlder(): void {
    this.conversation.loadOlder();
  }

  inputChanged(): void {
    this.conversation.inputChanged();
  }

  // 送信する。受け付けた場合(入力欄を、空にしてよい場合)に、true を返す。
  send(body: string): boolean {
    return this.conversation.send(body);
  }

  retry(sendId: string): void {
    this.conversation.retry(sendId);
  }

  dismiss(sendId: string): void {
    this.conversation.dismiss(sendId);
  }

  // チャットの画面に替え、配信の接続を開き、続けて、会話の一覧を、先頭から取得する。
  // 配信の接続が成り立つのを、待たない。接続が成り立たない場合にも、一覧を示すためである。
  // 接続が成り立つと、この取得の結果を捨てて、合わせるための取得を求める(成り立つ前に求めた結果を、後から当てると、
  // 古い内容が、新しい内容に重なりうる)。
  //
  // 部分は、状態に含めない値だけを消し、状態は、窓口が、1回の更新で替える。
  // プロフィールは、部分が、状態の項目も持つ。捨てて、本人のものを採ってから、画面を替える。
  private enterChat(me: DatedProfile): void {
    this.connection.reset();
    this.conversation.reset();
    this.list.reset();
    this.presence.forgetSeqs();
    this.profiles.forget();
    this.profiles.apply([me]);
    this.store.update({
      screen: 'chat',
      me: me.id,
      pending: false,
      loggingOut: false,
      ...noSecretChange,
      ...noContactChange,
      ...noProfileEdit,
      formError: null,
      invalidFields: [],
      ...noList,
      ...noPresence,
      ...noConversation,
      connection: 'none',
    });
    this.connection.startAttempt();
    this.list.fetchFirst();
  }

  // ログイン状態を失ったとき(ログアウト、操作の拒否、配信の知らせ。RL-18、RL-38)。
  //
  // 配信の接続を閉じ、再接続の試みと、その待ちを、すべてやめる(RC-08)。
  // 見分ける値と、会話の一覧と、会話についての状態を、すべて消して、ログインの画面に替える。
  // この後に届いた、前の要求の結果は、捨てる。
  private sessionLost(): void {
    this.connection.reset();
    this.deps.transport.forgetSession();

    this.operations.discard();
    this.conversation.reset();
    this.list.reset();
    this.presence.forgetSeqs();
    this.store.update({
      screen: 'login',
      me: null,
      pending: false,
      loggingOut: false,
      ...noSecretChange,
      ...noContactChange,
      ...noProfileEdit,
      formError: null,
      invalidFields: [],
      requestAccepted: false,
      ...noList,
      ...noPresence,
      ...noConversation,
      connection: 'none',
    });
    // 画面を替えた後に、捨てる。IDがあって、プロフィールがない状態を、示さないためである。
    this.profiles.forget();
  }
}
