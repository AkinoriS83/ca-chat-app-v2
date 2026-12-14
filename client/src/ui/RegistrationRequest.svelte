<script lang="ts">
  // 登録の申し込みの画面。
  import type { FormError } from '../chat/types';
  import { formErrorText } from './texts';

  let {
    pending,
    error,
    accepted,
    onrequest,
    onback,
  }: {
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
  <h2 id="request-heading">登録の申し込み</h2>
  <form onsubmit={submit}>
    <label>
      メールアドレス
      <input type="text" autocomplete="email" bind:value={contact} />
    </label>
    {#if error}
      <p role="alert">{formErrorText(error)}</p>
    {/if}
    {#if accepted}
      <p role="status">
        案内を送りました。案内の行き先を開いて、登録を続けてください。届かない場合は、もう一度、申し込んでください
      </p>
    {/if}
    <button type="submit" disabled={pending}>登録を申し込む</button>
  </form>
  <p class="aside">
    <button type="button" onclick={onback}>ログインの画面へ</button>
  </p>
</section>
