<script lang="ts">
  // 連絡先の変更の欄。チャットの画面の、ログインした利用者の中に置き、開いて使う。
  import type { ContactChangeError, ContactChangeStep } from '../chat/types';
  import type { Texts } from './texts';

  let {
    t,
    step,
    pending,
    requesting,
    error,
    onopen,
    onclose,
    onsubmit,
  }: {
    t: Texts;
    step: ContactChangeStep;
    pending: boolean; // 画面の操作(ほかの操作を含む)の完了を、待っている
    requesting: boolean; // 変更の求めの完了を、待っている
    error: ContactChangeError | null;
    onopen: () => void;
    onclose: () => void;
    onsubmit: (currentSecret: string, newContact: string) => void;
  } = $props();

  let currentSecret = $state('');
  let newContact = $state('');

  // 入力を求めていない間は、入力した秘密と、連絡先を、残さない(閉じた。求めが受け付けられた)。
  $effect(() => {
    if (step === 'input') return;
    currentSecret = '';
    newContact = '';
  });

  function submit(event: SubmitEvent) {
    event.preventDefault();
    onsubmit(currentSecret, newContact);
  }

  function errorText(reason: ContactChangeError): string {
    switch (reason) {
      case 'contact_unchanged':
        return t.contactChange.unchanged;
      case 'secret_mismatch':
        // 秘密の変更の欄と、同じ文言である。
        return t.secretChange.mismatch;
      default:
        return t.formError[reason];
    }
  }
</script>

{#if step === 'closed'}
  <button type="button" onclick={onopen}>{t.contactChange.open}</button>
{:else}
  <section aria-labelledby="contact-change-heading">
    <h3 id="contact-change-heading">{t.contactChange.heading}</h3>
    {#if step === 'requested'}
      <p role="status">{t.contactChange.requested}</p>
    {:else}
      <form onsubmit={submit}>
        <!-- 入力した文字を、隠す -->
        <label>
          {t.contactChange.currentSecret}
          <input type="password" autocomplete="current-password" bind:value={currentSecret} />
        </label>
        <label>
          {t.contactChange.newContact}
          <input type="text" autocomplete="email" bind:value={newContact} />
        </label>
        {#if error}
          <p role="alert">{errorText(error)}</p>
        {/if}
        <button type="submit" disabled={pending}>{t.contactChange.submit}</button>
      </form>
    {/if}
    <button type="button" class="close" disabled={requesting} onclick={onclose}>{t.contactChange.close}</button>
  </section>
{/if}

<style>
  h3 {
    font-size: 0.95rem;
    margin: 0.75rem 0 0.5rem;
  }

  .close {
    margin-top: 0.5rem;
  }
</style>
