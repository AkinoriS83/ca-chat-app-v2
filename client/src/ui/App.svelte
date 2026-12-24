<script lang="ts">
  // 表示。状態に応じて、画面を切り替え、利用者の操作を、状態と手順(chat/)へ渡す。
  // 本文と、表示名は、文字として示す機能だけで示す(WS-23)。
  import { untrack } from 'svelte';
  import type { Chat } from '../chat/chat';
  import type { DisplayLanguage } from '../chat/language';
  import type { ChatState, Language } from '../chat/types';
  import Composer from './Composer.svelte';
  import ContactChange from './ContactChange.svelte';
  import ContactConfirm from './ContactConfirm.svelte';
  import ConversationList from './ConversationList.svelte';
  import LoginForm from './LoginForm.svelte';
  import MessageList from './MessageList.svelte';
  import PartnerFinder from './PartnerFinder.svelte';
  import PresenceStatus from './PresenceStatus.svelte';
  import ProfileEdit from './ProfileEdit.svelte';
  import RegistrationForm from './RegistrationForm.svelte';
  import RegistrationRequest from './RegistrationRequest.svelte';
  import ResetForm from './ResetForm.svelte';
  import ResetRequest from './ResetRequest.svelte';
  import SecretChange from './SecretChange.svelte';
  import { textsByLanguage } from './texts';

  let {
    chat,
    displayLanguage,
    onleave,
  }: { chat: Chat; displayLanguage: DisplayLanguage; onleave: () => void } = $props();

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

  // 本人と、開いている会話の相手のプロフィール。状態は、IDだけを持つため、タブが持つプロフィールから引く。
  const me = $derived(view.meId === null ? undefined : view.profiles[view.meId]);
  const partner = $derived(view.partnerId === null ? undefined : view.profiles[view.partnerId]);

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

<main class:wide={view.screen === 'chat'}>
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
      onreset={() => chat.showResetRequest()}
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
      ontologin={onleave}
    />
  {:else if view.screen === 'reset-request'}
    <ResetRequest
      {t}
      pending={view.pending}
      error={view.formError}
      accepted={view.requestAccepted}
      onrequest={(contact) => chat.requestSecretReset(contact, language)}
      onback={() => chat.showLogin()}
    />
  {:else if view.screen === 'reset-form'}
    <ResetForm
      {t}
      step={view.reset}
      pending={view.pending}
      error={view.formError}
      oncomplete={(secret) => chat.completeSecretReset(secret)}
      ontologin={onleave}
    />
  {:else if view.screen === 'contact-change-confirm'}
    <ContactConfirm
      {t}
      step={view.contactConfirm}
      pending={view.pending}
      error={view.formError}
      onconfirm={() => chat.completeContactChange()}
      ontochat={onleave}
    />
  {:else if view.meId !== null}
    <!-- 配信の接続の表示。知らせの領域は、チャットの画面にいる間、常に置き、中身だけを替える。
         領域を、中身と同時に加えると、読み上げる道具に、伝わらないことがあるためである。
         切れている間は、文言を示し、復帰した後は、画面には見えない文言を、読み上げる道具にだけ伝える。
         ページを送っても、見える位置に留める。表示言語を選ぶ操作は、この領域の外にある -->
    <div role="status" class="connection" class:lost={view.connection === 'lost'}>
      {#if view.connection === 'lost'}
        <p>{t.connection.lost}</p>
      {:else if view.connection === 'restored'}
        <p class="visually-hidden">{t.connection.restored}</p>
      {/if}
    </div>

    <section aria-labelledby="me-heading" class="me">
      <h2 id="me-heading">{t.me.heading}</h2>
      <p>
        <span class="display-name">{me?.displayName}</span>
        <span class="handle">{me?.handle}</span>
      </p>
      <button type="button" disabled={view.pending} onclick={() => chat.logout()}>{t.me.logout}</button>
      <ProfileEdit
        {t}
        {me}
        step={view.profileEdit}
        pending={view.pending}
        saving={view.editingProfile}
        error={view.profileEditError}
        invalidFields={view.profileEditInvalidFields}
        onopen={() => chat.openProfileEdit()}
        onclose={() => chat.closeProfileEdit()}
        onsubmit={(handle, displayName) => chat.editProfile(handle, displayName)}
      />
      <SecretChange
        {t}
        step={view.secretChange}
        pending={view.pending}
        changing={view.changingSecret}
        error={view.secretChangeError}
        onopen={() => chat.openSecretChange()}
        onclose={() => chat.closeSecretChange()}
        onsubmit={(currentSecret, newSecret) => chat.changeSecret(currentSecret, newSecret)}
      />
      <ContactChange
        {t}
        step={view.contactChange}
        pending={view.pending}
        requesting={view.requestingContactChange}
        error={view.contactChangeError}
        onopen={() => chat.openContactChange()}
        onclose={() => chat.closeContactChange()}
        onsubmit={(currentSecret, newContact) => chat.requestContactChange(currentSecret, newContact, language)}
      />
    </section>

    <!-- 幅が足りる画面では、左に、相手の特定と、会話の一覧を、右に、会話を置く。足りない画面では、縦に並べる。 -->
    <div class="columns">
      <div class="side">
        <section aria-labelledby="partner-heading">
          <h2 id="partner-heading">{t.partner.heading}</h2>
          <PartnerFinder
            {t}
            pending={view.pending}
            error={view.formError}
            onfind={(handle) => chat.findPartner(handle)}
          />
        </section>

        <ConversationList
          {t}
          conversations={view.conversations}
          profiles={view.profiles}
          status={view.conversationList}
          more={view.moreConversations}
          presence={view.presence}
          currentPartnerId={view.partnerId}
          openDisabled={view.loggingOut}
          onopen={(partnerId) => chat.openFromList(partnerId)}
          onretry={() => chat.retryConversations()}
          onmore={() => chat.loadMoreConversations()}
        />
      </div>

      <div class="conversation">
        {#if view.partnerId !== null}
          <section aria-labelledby="conversation-heading">
            <h2 id="conversation-heading">{t.conversation.heading(partner?.displayName ?? '')}</h2>
            <p class="partner">
              <span class="handle">{partner?.handle}</span>
              <PresenceStatus {t} online={view.presence[view.partnerId]} />
            </p>
            <MessageList
              {t}
              {language}
              meId={view.meId}
              profiles={view.profiles}
              history={view.history}
              older={view.older}
              messages={view.messages}
              outgoing={view.outgoing}
              onolder={() => chat.loadOlder()}
              onretry={(sendId) => chat.retry(sendId)}
              ondismiss={(sendId) => chat.dismiss(sendId)}
            />
          </section>

          <!-- 相手を替えたときに、入力欄を、作り直す -->
          {#key view.partnerId}
            <Composer
              {t}
              inputError={view.inputError}
              onsend={(body) => chat.send(body)}
              oninput={() => chat.inputChanged()}
            />
          {/key}
        {/if}
      </div>
    </div>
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

  main.wide {
    max-width: 68rem;
  }

  .columns {
    display: flex;
    flex-direction: column;
  }

  .conversation {
    min-width: 0;
  }

  /* 幅が足りる画面。一覧の列は、ページを送っても、見える位置に留め、一覧が長い場合は、列の中で送る。 */
  @media (min-width: 48rem) {
    .columns {
      display: grid;
      grid-template-columns: 18rem minmax(0, 1fr);
      gap: 2rem;
      align-items: start;
    }

    .side {
      position: sticky;
      top: 0;
      max-height: 100vh;
      overflow-y: auto;
      padding-bottom: 1rem;
    }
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

  .connection {
    position: sticky;
    top: 0;
    z-index: 1;
  }

  .connection.lost {
    margin: 0 0 0.5rem;
    padding: 0.4rem 0.7rem;
    border: 1px solid #d4a72c;
    border-radius: 0.4rem;
    background: #fff8c5;
  }

  .connection p {
    margin: 0;
    font-size: 0.9rem;
  }

  /* 画面には見えず、読み上げる道具には伝わる。 */
  .visually-hidden {
    position: absolute;
    width: 1px;
    height: 1px;
    margin: -1px;
    padding: 0;
    overflow: hidden;
    clip: rect(0 0 0 0);
    white-space: nowrap;
    border: 0;
  }

  .me p,
  .partner {
    margin: 0 0 0.5rem;
  }

  .display-name {
    font-weight: 600;
  }

  .handle {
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
