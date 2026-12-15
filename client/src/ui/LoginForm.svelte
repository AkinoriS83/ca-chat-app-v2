<script lang="ts">
  // ログインの画面。
  import type { FormError } from '../chat/types';
  import { formErrorText } from './texts';

  let {
    pending,
    error,
    onlogin,
    onregister,
  }: {
    pending: boolean;
    error: FormError | null;
    onlogin: (contact: string, secret: string) => void;
    onregister: () => void;
  } = $props();

  let contact = $state('');
  let secret = $state('');

  function submit(event: SubmitEvent) {
    event.preventDefault();
    onlogin(contact, secret);
  }
</script>

<section aria-labelledby="login-heading">
  <h2 id="login-heading">ログイン</h2>
  <form onsubmit={submit}>
    <label>
      メールアドレス
      <input type="text" autocomplete="username" bind:value={contact} />
    </label>
    <label>
      パスワード
      <!-- 入力した文字を、隠す -->
      <input type="password" autocomplete="current-password" bind:value={secret} />
    </label>
    {#if error}
      <p role="alert">{formErrorText(error)}</p>
    {/if}
    <button type="submit" disabled={pending}>ログイン</button>
  </form>
  <p class="aside">
    アカウントがない場合は、登録を申し込んでください。
    <button type="button" onclick={onregister}>登録の申し込みへ</button>
  </p>
</section>
