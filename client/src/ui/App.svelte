<script lang="ts">
  // 表示。状態に応じて、画面を切り替え、利用者の操作を、状態と手順(chat/)へ渡す。
  // 本文と、表示名は、文字として示す機能だけで示す(WS-23)。
  import { untrack } from 'svelte';
  import type { Chat } from '../chat/chat';
  import type { DisplayLanguage } from '../chat/language';
  import type { ChatState, Language } from '../chat/types';
  import Composer from './Composer.svelte';
  import LoginForm from './LoginForm.svelte';
  import MessageList from './MessageList.svelte';
  import PartnerFinder from './PartnerFinder.svelte';
  import RegistrationForm from './RegistrationForm.svelte';
  import RegistrationRequest from './RegistrationRequest.svelte';
  import { textsByLanguage } from './texts';

  let {
    chat,
    displayLanguage,
    ontologin,
  }: { chat: Chat; displayLanguage: DisplayLanguage; ontologin: () => void } = $props();

  // 状態は、変わるたびに、新しい値として受け取る。
  let view: ChatState = $state.raw(untrack(() => chat.getState()));
  $effect(() => {
    const unsubscribe = chat.subscribe((next) => {
      view = next;
    });
    view = chat.getState();
    return unsubscribe;
  });

  // 表示言語。替わると、文言だけを描き直す。部品は、作り直さない(ADR-0017)。
  let language: Language = $state(untrack(() => displayLanguage.get()));
  $effect(() => {
    const unsubscribe = displayLanguage.subscribe((next) => {
      language = next;
    });
    language = displayLanguage.get();
    return unsubscribe;
  });
  const t = $derived(textsByLanguage[language]);

  // タブの題と、文言の言語として伝える値を、表示言語に合わせる。
  $effect(() => {
    document.title = t.title;
    document.documentElement.lang = language;
  });

  // 選択肢。名前は、表示言語に依らず、それぞれの言語で示す。
  const choices: { language: Language; name: string }[] = [
    { language: 'ja', name: '日本語' },
    { language: 'en', name: 'English' },
  ];
</script>

<main>
  <header>
    <h1>{t.title}</h1>
    <div role="group" aria-label={t.languageChoice} class="languages">
      {#each choices as choice (choice.language)}
        <button
          type="button"
          lang={choice.language}
          aria-pressed={language === choice.language}
          onclick={() => displayLanguage.choose(choice.language)}>{choice.name}</button
        >
      {/each}
    </div>
  </header>

  {#if view.screen === 'starting'}
    {#if view.startFailed}
      <p role="alert">{t.formError.unavailable}</p>
      <button type="button" onclick={() => chat.start()}>{t.tryAgain}</button>
    {:else}
      <p>{t.loading}</p>
    {/if}
  {:else if view.screen === 'login'}
    <LoginForm
      {t}
      pending={view.pending}
      error={view.formError}
      onlogin={(contact, secret) => chat.login(contact, secret)}
      onregister={() => chat.showRegistrationRequest()}
    />
  {:else if view.screen === 'registration-request'}
    <RegistrationRequest
      {t}
      pending={view.pending}
      error={view.formError}
      accepted={view.requestAccepted}
      onrequest={(contact) => chat.requestRegistration(contact, language)}
      onback={() => chat.showLogin()}
    />
  {:else if view.screen === 'registration-form'}
    <RegistrationForm
      {t}
      step={view.registration}
      pending={view.pending}
      error={view.formError}
      invalidFields={view.invalidFields}
      oncomplete={(handle, displayName, secret) => chat.completeRegistration(handle, displayName, secret)}
      {ontologin}
    />
  {:else if view.me}
    <section aria-labelledby="me-heading" class="me">
      <h2 id="me-heading">{t.me.heading}</h2>
      <p>
        <span class="display-name">{view.me.displayName}</span>
        <span class="handle">{view.me.handle}</span>
      </p>
      <button type="button" disabled={view.pending} onclick={() => chat.logout()}>{t.me.logout}</button>
    </section>

    <section aria-labelledby="partner-heading">
      <h2 id="partner-heading">{t.partner.heading}</h2>
      <PartnerFinder {t} pending={view.pending} error={view.formError} onfind={(handle) => chat.findPartner(handle)} />
    </section>

    {#if view.partner}
      <section aria-labelledby="conversation-heading">
        <h2 id="conversation-heading">{t.conversation.heading(view.partner.displayName)}</h2>
        <p class="handle">{view.partner.handle}</p>
        <MessageList
          {t}
          {language}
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
          {t}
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

  header {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: baseline;
    justify-content: space-between;
    margin: 0 0 0.5rem;
  }

  h1 {
    font-size: 1.25rem;
    margin: 0;
  }

  .languages {
    display: flex;
    gap: 0.25rem;
  }

  .languages button[aria-pressed='true'] {
    font-weight: 600;
    border-color: #1f2328;
    background: #eaeef2;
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
