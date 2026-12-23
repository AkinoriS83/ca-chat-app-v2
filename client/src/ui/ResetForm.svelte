<script lang="ts">
  // 再設定の入力の画面。案内の行き先から開く。
  import type { FormError, GuidedStep } from '../chat/types';
  import type { Texts } from './texts';

  let {
    t,
    step,
    pending,
    error,
    oncomplete,
    ontologin,
  }: {
    t: Texts;
    step: GuidedStep;
    pending: boolean;
    error: FormError | null;
    oncomplete: (secret: string) => void;
    // ログインの画面へ移る(断片のない場所の、読み込み直し)。
    ontologin: () => void;
  } = $props();

  let secret = $state('');

  function submit(event: SubmitEvent) {
    event.preventDefault();
    oncomplete(secret);
  }
</script>

<section aria-labelledby="reset-heading">
  <h2 id="reset-heading">{t.reset.heading}</h2>
  {#if step === 'completed'}
    <p role="status">{t.reset.completed}</p>
    <button type="button" onclick={ontologin}>{t.reset.toLogin}</button>
  {:else if step === 'invalid'}
    <p role="alert">{t.reset.invalid}</p>
    <button type="button" onclick={ontologin}>{t.reset.toLogin}</button>
  {:else}
    <form onsubmit={submit}>
      <label>
        {t.reset.secret}
        <!-- 入力した文字を、隠す -->
        <input type="password" autocomplete="new-password" bind:value={secret} />
      </label>
      {#if error}
        <!-- 正しくない項目は、新しい秘密だけである。以前の秘密と同じ場合を含む、条件を示す -->
        <p role="alert">{error === 'input_invalid' ? t.reset.secretInvalid : t.formError[error]}</p>
      {/if}
      <button type="submit" disabled={pending}>{t.reset.submit}</button>
    </form>
  {/if}
</section>
