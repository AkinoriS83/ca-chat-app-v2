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
mount(App, { target, props: { chat } });

void chat.start();
