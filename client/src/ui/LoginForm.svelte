<script lang="ts">
  // ログインの画面。
  import type { FormError } from '../chat/types';
  import type { Texts } from './texts';

  let {
    t,
    pending,
    error,
    onlogin,
    onregister,
    onreset,
  }: {
    t: Texts;
    pending: boolean;
    error: FormError | null;
    onlogin: (contact: string, secret: string) => void;
    onregister: () => void;
    onreset: () => void;
  } = $props();

  let contact = $state('');
  let secret = $state('');

  function submit(event: SubmitEvent) {
    event.preventDefault();
    onlogin(contact, secret);
  }
</script>

<section aria-labelledby="login-heading">
  <h2 id="login-heading">{t.login.heading}</h2>
  <form onsubmit={submit}>
    <label>
      {t.login.contact}
      <input type="text" autocomplete="username" bind:value={contact} />
    </label>
    <label>
      {t.login.secret}
      <!-- 入力した文字を、隠す -->
      <input type="password" autocomplete="current-password" bind:value={secret} />
    </label>
    {#if error}
      <p role="alert">{t.formError[error]}</p>
    {/if}
    <button type="submit" disabled={pending}>{t.login.submit}</button>
  </form>
  <p class="aside">
    {t.login.toRequest}
    <button type="button" onclick={onregister}>{t.login.toRequestButton}</button>
  </p>
  <p class="aside">
    {t.login.toReset}
    <button type="button" onclick={onreset}>{t.login.toResetButton}</button>
  </p>
</section>
