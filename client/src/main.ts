// 起動。3つの責務(表示、状態と手順、通信)を、つなぐ。

import { mount } from 'svelte';
import { createTransport } from './api/transport';
import { Chat } from './chat/chat';
import App from './ui/App.svelte';

const chat = new Chat({
  transport: createTransport(),
  newSendId: () => crypto.randomUUID(),
});

const target = document.getElementById('app');
if (!target) throw new Error('#app がない');
mount(App, {
  target,
  props: {
    chat,
    // ログインの画面へ移る。断片のない場所を、読み込み直す。
    ontologin: () => location.assign(location.pathname),
  },
});

// 場所の断片を読んで、渡す。案内の行き先から開いた場合は、確認のための資格を含む。
chat.start(location.hash);
