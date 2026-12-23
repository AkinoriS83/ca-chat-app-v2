<script lang="ts">
  // 再設定の申し込みの画面。受け付けた表示は、連絡先が登録されているかどうかに依らない。
  import type { FormError } from '../chat/types';
  import type { Texts } from './texts';

  let {
    t,
    pending,
    error,
    accepted,
    onrequest,
    onback,
  }: {
    t: Texts;
    pending: boolean;
    error: FormError | null;
    accepted: boolean;
    onrequest: (contact: string) => void;
    onback: () => void;
  } = $props();

  let contact = $state('');

  function submit(event: SubmitEvent) {
    event.preventDefault();
    onrequest(contact);
  }
</script>

<section aria-labelledby="reset-request-heading">
  <h2 id="reset-request-heading">{t.resetRequest.heading}</h2>
  <form onsubmit={submit}>
    <label>
      {t.resetRequest.contact}
      <input type="text" autocomplete="email" bind:value={contact} />
    </label>
    {#if error}
      <p role="alert">{t.formError[error]}</p>
    {/if}
    {#if accepted}
      <p role="status">{t.resetRequest.accepted}</p>
    {/if}
    <button type="submit" disabled={pending}>{t.resetRequest.submit}</button>
  </form>
  <p class="aside">
    <button type="button" onclick={onback}>{t.resetRequest.toLogin}</button>
  </p>
</section>
