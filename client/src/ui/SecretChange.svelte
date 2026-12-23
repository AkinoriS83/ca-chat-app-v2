<script lang="ts">
  // 秘密の変更の欄。チャットの画面の、ログインした利用者の中に置き、開いて使う。
  import type { SecretChangeError, SecretChangeStep } from '../chat/types';
  import type { Texts } from './texts';

  let {
    t,
    step,
    pending,
    changing,
    error,
    onopen,
    onclose,
    onsubmit,
  }: {
    t: Texts;
    step: SecretChangeStep;
    pending: boolean; // 画面の操作(ほかの操作を含む)の完了を、待っている
    changing: boolean; // 変更の完了を、待っている
    error: SecretChangeError | null;
    onopen: () => void;
    onclose: () => void;
    onsubmit: (currentSecret: string, newSecret: string) => void;
  } = $props();

  let currentSecret = $state('');
  let newSecret = $state('');

  // 入力を求めていない間は、入力した秘密を、残さない(閉じた。変更した)。
  $effect(() => {
    if (step === 'input') return;
    currentSecret = '';
    newSecret = '';
  });

  function submit(event: SubmitEvent) {
    event.preventDefault();
    onsubmit(currentSecret, newSecret);
  }

  function errorText(reason: SecretChangeError): string {
    switch (reason) {
      case 'input_invalid':
        return t.secretChange.newSecretInvalid;
      case 'secret_mismatch':
        return t.secretChange.mismatch;
      default:
        return t.formError[reason];
    }
  }
</script>

{#if step === 'closed'}
  <button type="button" onclick={onopen}>{t.secretChange.open}</button>
{:else}
  <section aria-labelledby="secret-change-heading">
    <h3 id="secret-change-heading">{t.secretChange.heading}</h3>
    {#if step === 'changed'}
      <p role="status">{t.secretChange.changed}</p>
    {:else}
      <form onsubmit={submit}>
        <!-- 入力した文字を、隠す -->
        <label>
          {t.secretChange.currentSecret}
          <input type="password" autocomplete="current-password" bind:value={currentSecret} />
        </label>
        <label>
          {t.secretChange.newSecret}
          <input type="password" autocomplete="new-password" bind:value={newSecret} />
        </label>
        {#if error}
          <p role="alert">{errorText(error)}</p>
        {/if}
        <button type="submit" disabled={pending}>{t.secretChange.submit}</button>
      </form>
    {/if}
    <button type="button" class="close" disabled={changing} onclick={onclose}>{t.secretChange.close}</button>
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
