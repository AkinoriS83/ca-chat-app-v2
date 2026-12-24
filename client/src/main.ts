// 起動。3つの責務(表示、状態と手順、通信)を、つなぐ。

import { mount } from 'svelte';
import { createTransport } from './api/transport';
import { Chat } from './chat/chat';
import { DisplayLanguage } from './chat/language';
import App from './ui/App.svelte';

// 選んだ表示言語を、端末で保つ場所の名前。値は、ja か en である。
const LANGUAGE_KEY = 'chat_display_language';

const chat = new Chat({
  transport: createTransport(),
  newSendId: () => crypto.randomUUID(),
});

// 表示言語。ブラウザの機能を渡す。どれも、失敗(例外)しうる。受け止めるのは、DisplayLanguage である。
const displayLanguage = new DisplayLanguage({
  preferred: () => navigator.languages,
  load: () => localStorage.getItem(LANGUAGE_KEY),
  save: (language) => localStorage.setItem(LANGUAGE_KEY, language),
  // 同じブラウザの、ほかのタブが、保つ値を変えた。関わりのない値の変化は、伝えない。
  onSavedElsewhere: (listener) =>
    window.addEventListener('storage', (event) => {
      if (event.key === LANGUAGE_KEY) listener();
    }),
});

const target = document.getElementById('app');
if (!target) throw new Error('#app がない');
mount(App, {
  target,
  props: {
    chat,
    displayLanguage,
    // 案内の行き先から開いた画面を離れ、ログインの画面か、チャットの画面へ移る。断片のない場所を、読み込み直す。
    onleave: () => location.assign(location.pathname),
  },
});

// 場所の断片を読んで、渡す。案内の行き先から開いた場合は、確認のための資格を含む。
chat.start(location.hash);
