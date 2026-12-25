// 状態の置き場。1つのタブの状態を、1つ持ち、変わるたびに、新しい値を知らせる。

import type { ChatState } from './types';

type Listener = (state: ChatState) => void;

// 会話についての状態の、空の値。
export const noConversation = {
  partner: null,
  history: 'none',
  older: 'unknown',
  messages: [],
  outgoing: [],
  inputError: null,
} satisfies Partial<ChatState>;

// 会話の一覧についての状態の、空の値。
export const noList = {
  conversations: [],
  conversationList: 'none',
  moreConversations: 'none',
} satisfies Partial<ChatState>;

// プレゼンスについての状態の、空の値。
export const noPresence = { presence: {} } satisfies Partial<ChatState>;

// プロフィールについての状態の、空の値。
export const noProfiles = { profiles: {} } satisfies Partial<ChatState>;

// 秘密の変更の欄についての状態の、空の値(閉じている)。
export const noSecretChange = {
  secretChange: 'closed',
  secretChangeError: null,
  changingSecret: false,
} satisfies Partial<ChatState>;

// 連絡先の変更の欄についての状態の、空の値(閉じている)。
export const noContactChange = {
  contactChange: 'closed',
  contactChangeError: null,
  requestingContactChange: false,
} satisfies Partial<ChatState>;

// プロフィールの編集の欄についての状態の、空の値(閉じている)。
export const noProfileEdit = {
  profileEdit: 'closed',
  profileEditError: null,
  invalidProfileFields: [],
  savingProfile: false,
} satisfies Partial<ChatState>;

const initialState: ChatState = {
  screen: 'starting',
  startFailed: false,
  me: null,
  pending: false,
  formError: null,
  invalidFields: [],
  requestAccepted: false,
  registration: 'input',
  reset: 'input',
  contactConfirm: 'input',
  loggingOut: false,
  ...noSecretChange,
  ...noContactChange,
  ...noProfileEdit,
  ...noList,
  ...noPresence,
  ...noProfiles,
  ...noConversation,
  connection: 'none',
};

export class Store {
  private current: ChatState = initialState;
  private readonly listeners = new Set<Listener>();

  get state(): ChatState {
    return this.current;
  }

  // 状態が変わるたびに、新しい値を知らせる。戻り値は、知らせを止める関数。
  subscribe(listener: Listener): () => void {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  }

  // 1回の呼び出しが、1回の知らせになる。
  update(patch: Partial<ChatState>): void {
    this.current = { ...this.current, ...patch };
    for (const listener of this.listeners) listener(this.current);
  }
}

// 状態と手順の、1つの部分から見た、置き場。全体を読めるが、書けるのは、持ち分(K)の項目だけである。
//
// 型の検査が止めるのは、項目を、直に書いた更新である。変数に入れた変更と、展開した変更は、変数の型を、持ち分に絞って書く。
export type StoreFor<K extends keyof ChatState> = {
  readonly state: ChatState;
  update(patch: Partial<Pick<ChatState, K>>): void;
};
