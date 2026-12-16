<script lang="ts">
  // 相手の特定。識別名を入力して、会話を開く。
  import type { FormError } from '../chat/types';
  import type { Texts } from './texts';

  let {
    t,
    pending,
    error,
    onfind,
  }: {
    t: Texts;
    pending: boolean;
    error: FormError | null;
    onfind: (handle: string) => void;
  } = $props();

  let handle = $state('');

  function submit(event: SubmitEvent) {
    event.preventDefault();
    onfind(handle);
  }
</script>

<form onsubmit={submit} aria-label={t.partner.heading}>
  <label>
    {t.partner.handle}
    <input type="text" autocomplete="off" bind:value={handle} />
  </label>
  <button type="submit" disabled={pending}>{t.partner.submit}</button>
  {#if error}
    <p role="alert">{t.formError[error]}</p>
  {/if}
</form>
