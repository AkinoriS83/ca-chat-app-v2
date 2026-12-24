<script lang="ts">
  // 連絡先の変更の、確認の画面。案内の行き先から開く。置き換えは、利用者の操作で求める。
  import type { FormError, GuidedStep } from '../chat/types';
  import type { Texts } from './texts';

  let {
    t,
    step,
    pending,
    error,
    onconfirm,
    ontochat,
  }: {
    t: Texts;
    step: GuidedStep;
    pending: boolean;
    error: FormError | null;
    onconfirm: () => void;
    // チャットの画面へ移る(断片のない場所の、読み込み直し)。
    ontochat: () => void;
  } = $props();
</script>

<section aria-labelledby="contact-confirm-heading">
  <h2 id="contact-confirm-heading">{t.contactConfirm.heading}</h2>
  {#if step === 'completed'}
    <p role="status">{t.contactConfirm.completed}</p>
    <button type="button" onclick={ontochat}>{t.contactConfirm.toChat}</button>
  {:else if step === 'invalid'}
    <p role="alert">{t.contactConfirm.invalid}</p>
    <button type="button" onclick={ontochat}>{t.contactConfirm.toChat}</button>
  {:else}
    <p>{t.contactConfirm.description}</p>
    {#if error}
      <p role="alert">{t.formError[error]}</p>
    {/if}
    <button type="button" disabled={pending} onclick={onconfirm}>{t.contactConfirm.submit}</button>
  {/if}
</section>
