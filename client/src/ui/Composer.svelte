<script lang="ts">
  // 入力。改行は、Enter キーで入れ、送信は、ボタンで行う。
  import type { ChatState } from '../chat/types';

  let {
    inputError,
    onsend,
    oninput,
  }: {
    inputError: ChatState['inputError'];
    // 受け付けた場合(入力欄を、空にしてよい場合)に、true を返す。
    onsend: (body: string) => boolean;
    oninput: () => void;
  } = $props();

  let body = $state('');

  function submit(event: SubmitEvent) {
    event.preventDefault();
    // 受け付けられなかった場合は、入力欄の内容を、残す。
    if (onsend(body)) body = '';
  }
</script>

<form onsubmit={submit} aria-label="入力">
  <textarea aria-label="本文" rows="3" bind:value={body} {oninput}></textarea>
  {#if inputError === 'body_too_long'}
    <p role="alert">本文が、長さの上限(4,000文字)を超えています</p>
  {/if}
  <button type="submit">送信</button>
</form>

<style>
  form {
    margin-top: 1rem;
    display: flex;
    flex-direction: column;
    gap: 0.4rem;
  }

  textarea {
    font: inherit;
    padding: 0.5rem;
    border: 1px solid #8c959f;
    border-radius: 0.4rem;
    resize: vertical;
  }

  p {
    margin: 0;
    font-size: 0.85rem;
    color: #cf222e;
  }

  button {
    align-self: flex-end;
    font: inherit;
    padding: 0.35rem 1.2rem;
    border: 1px solid #0969da;
    border-radius: 0.4rem;
    background: #0969da;
    color: #fff;
    cursor: pointer;
  }
</style>
