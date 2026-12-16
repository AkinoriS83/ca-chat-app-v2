<script lang="ts">
  // 登録の申し込みの画面。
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

<section aria-labelledby="request-heading">
  <h2 id="request-heading">{t.request.heading}</h2>
  <form onsubmit={submit}>
    <label>
      {t.request.contact}
      <input type="text" autocomplete="email" bind:value={contact} />
    </label>
    {#if error}
      <p role="alert">{t.formError[error]}</p>
    {/if}
    {#if accepted}
      <p role="status">{t.request.accepted}</p>
    {/if}
    <button type="submit" disabled={pending}>{t.request.submit}</button>
  </form>
  <p class="aside">
    <button type="button" onclick={onback}>{t.request.toLogin}</button>
  </p>
</section>
