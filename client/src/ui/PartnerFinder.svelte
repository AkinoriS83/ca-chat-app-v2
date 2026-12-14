<script lang="ts">
  // 相手の特定。識別名を入力して、会話を開く。
  import type { FormError } from '../chat/types';
  import { formErrorText } from './texts';

  let {
    pending,
    error,
    onfind,
  }: {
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

<form onsubmit={submit} aria-label="相手の特定">
  <label>
    相手の識別名
    <input type="text" autocomplete="off" bind:value={handle} />
  </label>
  <button type="submit" disabled={pending}>会話を開く</button>
  {#if error}
    <p role="alert">{formErrorText(error)}</p>
  {/if}
</form>
