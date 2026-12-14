<script lang="ts">
  // 表示。状態に応じて、画面を切り替え、利用者の操作を、状態と手順(chat/)へ渡す。
  // 本文と、表示名は、文字として示す機能だけで示す(WS-23)。
  import { untrack } from 'svelte';
  import type { Chat } from '../chat/chat';
  import type { ChatState } from '../chat/types';
  import Composer from './Composer.svelte';
  import LoginForm from './LoginForm.svelte';
  import MessageList from './MessageList.svelte';
  import PartnerFinder from './PartnerFinder.svelte';
  import RegistrationForm from './RegistrationForm.svelte';
  import RegistrationRequest from './RegistrationRequest.svelte';
  import { UNAVAILABLE_TEXT } from './texts';

  let { chat, ontologin }: { chat: Chat; ontologin: () => void } = $props();

  // 状態は、変わるたびに、新しい値として受け取る。
  let view: ChatState = $state.raw(untrack(() => chat.getState()));
  $effect(() => {
    const unsubscribe = chat.subscribe((next) => {
      view = next;
    });
    view = chat.getState();
    return unsubscribe;
  });
</script>

<main>
  <h1>チャット</h1>

  {#if view.screen === 'starting'}
    {#if view.startFailed}
      <p role="alert">{UNAVAILABLE_TEXT}</p>
      <button type="button" onclick={() => chat.start()}>もう一度試す</button>
    {:else}
      <p>読み込んでいます</p>
    {/if}
  {:else if view.screen === 'login'}
    <LoginForm
      pending={view.pending}
      error={view.formError}
      onlogin={(contact, secret) => chat.login(contact, secret)}
      onregister={() => chat.showRegistrationRequest()}
    />
  {:else if view.screen === 'registration-request'}
    <RegistrationRequest
      pending={view.pending}
      error={view.formError}
      accepted={view.requestAccepted}
      onrequest={(contact) => chat.requestRegistration(contact)}
      onback={() => chat.showLogin()}
    />
  {:else if view.screen === 'registration-form'}
    <RegistrationForm
      step={view.registration}
      pending={view.pending}
      error={view.formError}
      invalidFields={view.invalidFields}
      oncomplete={(handle, displayName, secret) => chat.completeRegistration(handle, displayName, secret)}
      {ontologin}
    />
  {:else if view.me}
    <section aria-labelledby="me-heading" class="me">
      <h2 id="me-heading">ログインした利用者</h2>
      <p>
        <span class="display-name">{view.me.displayName}</span>
        <span class="handle">{view.me.handle}</span>
      </p>
      <button type="button" disabled={view.pending} onclick={() => chat.logout()}>ログアウト</button>
    </section>

    <section aria-labelledby="partner-heading">
      <h2 id="partner-heading">相手の特定</h2>
      <PartnerFinder pending={view.pending} error={view.formError} onfind={(handle) => chat.findPartner(handle)} />
    </section>

    {#if view.partner}
      <section aria-labelledby="conversation-heading">
        <h2 id="conversation-heading">{view.partner.displayName} との会話</h2>
        <p class="handle">{view.partner.handle}</p>
        <MessageList
          me={view.me}
          partner={view.partner}
          history={view.history}
          messages={view.messages}
          outgoing={view.outgoing}
          onretry={(sendId) => chat.retry(sendId)}
          ondismiss={(sendId) => chat.dismiss(sendId)}
        />
      </section>

      <!-- 相手を替えたときに、入力欄を、作り直す -->
      {#key view.partner.id}
        <Composer
          inputError={view.inputError}
          onsend={(body) => chat.send(body)}
          oninput={() => chat.inputChanged()}
        />
      {/key}
    {/if}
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

  :global(:where(main) h2) {
    font-size: 1rem;
    margin: 1rem 0 0.5rem;
  }

  .me p {
    margin: 0 0 0.5rem;
  }

  .display-name {
    font-weight: 600;
  }

  .handle {
    margin: 0 0 0.5rem;
    font-size: 0.85rem;
    color: #57606a;
  }

  /* 画面ごとの部品の、入力欄とボタンに、共通の見た目。 */
  :global(:where(main) form) {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    align-items: flex-start;
  }

  :global(:where(main) label) {
    display: flex;
    flex-direction: column;
    gap: 0.2rem;
    font-size: 0.9rem;
  }

  :global(:where(main) input) {
    font: inherit;
    padding: 0.35rem 0.5rem;
    border: 1px solid #8c959f;
    border-radius: 0.4rem;
    min-width: 16rem;
  }

  :global(:where(main) button) {
    font: inherit;
    padding: 0.35rem 0.9rem;
    border: 1px solid #8c959f;
    border-radius: 0.4rem;
    background: #fff;
    cursor: pointer;
  }

  :global(:where(main) button:disabled) {
    opacity: 0.55;
    cursor: default;
  }

  :global(:where(main) p[role='alert']) {
    margin: 0;
    font-size: 0.85rem;
    color: #cf222e;
  }

  :global(:where(main) p[role='status']) {
    margin: 0;
    font-size: 0.9rem;
  }

  :global(:where(main) p.aside) {
    margin: 1rem 0 0;
    font-size: 0.9rem;
  }
</style>
