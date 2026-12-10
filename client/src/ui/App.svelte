<script lang="ts">
  // 表示。状態を示し、利用者の操作を、状態と手順(chat/)へ渡す。
  // 本文と、表示名は、文字として示す機能だけで示す(WS-23)。
  import { untrack } from 'svelte';
  import type { Chat } from '../chat/chat';
  import type { ChatState } from '../chat/types';
  import Composer from './Composer.svelte';
  import MessageList from './MessageList.svelte';

  let { chat }: { chat: Chat } = $props();

  // 状態は、変わるたびに、新しい値として受け取る。
  let view: ChatState = $state.raw(untrack(() => chat.getState()));
  $effect(() => {
    const unsubscribe = chat.subscribe((next) => {
      view = next;
    });
    view = chat.getState();
    return unsubscribe;
  });

  const users = $derived(Array.isArray(view.users) ? view.users : []);
  const candidates = $derived(users.filter((u) => u.id !== view.me?.id));
</script>

<main>
  <h1>チャット</h1>

  <section aria-labelledby="user-heading">
    <h2 id="user-heading">利用者の選択</h2>
    {#if view.users === 'loading'}
      <p>読み込んでいます</p>
    {:else if view.users === 'failed'}
      <p role="alert">利用者の一覧を取得できませんでした。ページを読み込み直してください</p>
    {:else}
      <div class="choices">
        {#each users as user (user.id)}
          <button type="button" aria-pressed={view.me?.id === user.id} onclick={() => chat.selectUser(user.id)}>
            {user.displayName}
          </button>
        {/each}
      </div>
    {/if}
  </section>

  {#if view.me}
    <section aria-labelledby="partner-heading">
      <h2 id="partner-heading">相手の候補</h2>
      <div class="choices">
        {#each candidates as user (user.id)}
          <button
            type="button"
            aria-pressed={view.partner?.id === user.id}
            onclick={() => chat.selectPartner(user.id)}
          >
            {user.displayName}
          </button>
        {/each}
      </div>
    </section>
  {/if}

  {#if view.me && view.partner}
    <section aria-labelledby="conversation-heading">
      <h2 id="conversation-heading">{view.partner.displayName} との会話</h2>
      <MessageList
        {users}
        me={view.me}
        history={view.history}
        messages={view.messages}
        outgoing={view.outgoing}
        onretry={(sendId) => chat.retry(sendId)}
        ondismiss={(sendId) => chat.dismiss(sendId)}
      />
    </section>

    <!-- 相手を替えたときに、入力欄を、作り直す -->
    {#key `${view.me.id}/${view.partner.id}`}
      <Composer
        inputError={view.inputError}
        onsend={(body) => chat.send(body)}
        oninput={() => chat.inputChanged()}
      />
    {/key}
  {/if}
</main>

<style>
  :global(body) {
    margin: 0;
    font-family: system-ui, sans-serif;
    line-height: 1.5;
    color: #1f2328;
    background: #f6f8fa;
  }

  main {
    max-width: 44rem;
    margin: 0 auto;
    padding: 1rem;
  }

  h1 {
    font-size: 1.25rem;
    margin: 0 0 0.5rem;
  }

  h2 {
    font-size: 1rem;
    margin: 1rem 0 0.5rem;
  }

  .choices {
    display: flex;
    gap: 0.5rem;
    flex-wrap: wrap;
  }

  button {
    font: inherit;
    padding: 0.35rem 0.9rem;
    border: 1px solid #8c959f;
    border-radius: 0.4rem;
    background: #fff;
    cursor: pointer;
  }

  button[aria-pressed='true'] {
    background: #0969da;
    border-color: #0969da;
    color: #fff;
  }
</style>
