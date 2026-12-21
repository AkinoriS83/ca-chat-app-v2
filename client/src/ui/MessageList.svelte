<script lang="ts">
  // メッセージの一覧。完了したメッセージを、会話の順序で示し、その後に、完了を待っている送信を示す。
  // 先頭に、より古いメッセージへ遡る操作を置く。
  import type { ChatState, Language, Message, Outgoing, Profile } from '../chat/types';
  import { formatDateTime } from './datetime';
  import { rejectText, type Texts } from './texts';

  let {
    t,
    language,
    me,
    partner,
    history,
    older,
    messages,
    outgoing,
    onolder,
    onretry,
    ondismiss,
  }: {
    t: Texts;
    language: Language;
    me: Profile;
    partner: Profile;
    history: ChatState['history'];
    older: ChatState['older'];
    messages: Message[];
    outgoing: Outgoing[];
    onolder: () => void;
    onretry: (sendId: string) => void;
    ondismiss: (sendId: string) => void;
  } = $props();

  // 送信者の表示名は、本人と、相手のプロフィールから引く。1on1会話の送信者は、どちらかである。
  function displayName(userId: string): string {
    if (userId === me.id) return me.displayName;
    return userId === partner.id ? partner.displayName : '';
  }

  // 古いメッセージを加えても、見ていたメッセージを、見えている位置に留める(仕様「履歴を遡る」3)。
  // 加える直前に、それまで先頭にあったメッセージの、画面の中での位置を測り、加えた直後に、ずれた分だけ、ページを送る。
  // ブラウザが持つ、位置を保つ機能だけでは、ページの先頭の近くで、効かないためである。
  let list: HTMLOListElement | undefined = $state();
  let anchor: { position: number; top: number } | null = null;

  function messageElement(position: number): HTMLElement | null {
    return list?.querySelector<HTMLElement>(`li[data-position="${position}"]`) ?? null;
  }

  // 画面を更新する前。
  $effect.pre(() => {
    const first = messages[0];
    anchor = null;
    if (!list) return;
    const shown = list.querySelector<HTMLElement>('li[data-position]');
    if (!shown || !first || Number(shown.dataset.position) <= first.position) return;
    // 先頭より前に、メッセージが加わる。
    const position = Number(shown.dataset.position);
    anchor = { position, top: shown.getBoundingClientRect().top };
  });

  // 画面を更新した後。
  $effect(() => {
    void messages;
    if (!anchor) return;
    const element = messageElement(anchor.position);
    if (element) window.scrollBy(0, element.getBoundingClientRect().top - anchor.top);
    anchor = null;
  });
</script>

<!-- 遡る操作は、会話を開く取得が成功した後で、メッセージがある場合に示す。待つ間は、取り除かずに、押せなくする。 -->
{#if older !== 'unknown' && messages.length > 0}
  <div class="older">
    {#if older === 'none'}
      <p>{t.conversation.noOlder}</p>
    {:else}
      <button type="button" disabled={older === 'loading'} onclick={onolder}>{t.conversation.older}</button>
      {#if older === 'failed'}
        <p role="alert">{t.conversation.olderFailed}</p>
      {/if}
    {/if}
  </div>
{/if}

{#if history === 'failed'}
  <p role="alert">{t.conversation.historyFailed}</p>
{:else if history === 'loading' && messages.length === 0 && outgoing.length === 0}
  <p>{t.loading}</p>
{:else if history === 'loaded' && messages.length === 0 && outgoing.length === 0}
  <p>{t.conversation.empty}</p>
{/if}

<ol aria-label={t.conversation.messages} bind:this={list}>
  {#each messages as message (message.position)}
    <li class="message" class:mine={message.senderId === me.id} data-position={message.position}>
      <div class="meta">
        <span class="sender">{displayName(message.senderId)}</span>
        <time datetime={message.sentAt}>{formatDateTime(message.sentAt, language)}</time>
      </div>
      <p class="body">{message.body}</p>
    </li>
  {/each}
  {#each outgoing as item (item.sendId)}
    <li class="message mine outgoing" class:sending={item.status === 'sending'} data-status={item.status}>
      <div class="meta">
        <span class="sender">{me.displayName}</span>
      </div>
      <p class="body">{item.body}</p>
      {#if item.status === 'sending'}
        <p class="status">{t.conversation.sending}</p>
      {:else}
        <p class="status" role="alert">
          {item.status === 'rejected'
            ? t.conversation.sendRejected(t.conversation.reject[rejectText(item.reason)])
            : t.conversation.sendFailed}
        </p>
        <div class="actions">
          <!-- 送り直せるのは、送信できなかった送信と、上限を超えて拒否された送信である(状態と手順の retry と同じ条件) -->
          {#if item.status === 'failed' || item.reason === 'rate_limited'}
            <button type="button" onclick={() => onretry(item.sendId)}>{t.conversation.retry}</button>
          {/if}
          <button type="button" onclick={() => ondismiss(item.sendId)}>{t.conversation.dismiss}</button>
        </div>
      {/if}
    </li>
  {/each}
</ol>

<style>
  .older {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 0.25rem;
    margin: 0 0 0.75rem;
    font-size: 0.85rem;
    color: #57606a;
  }

  .older p {
    margin: 0;
  }

  ol {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
  }

  .message {
    align-self: flex-start;
    max-width: 85%;
    padding: 0.4rem 0.7rem;
    border: 1px solid #d0d7de;
    border-radius: 0.6rem;
    background: #fff;
  }

  /* 自分が送ったメッセージは、右に寄せる。寄せ方のほかに、送信者の表示名でも、見分けられる。 */
  .message.mine {
    align-self: flex-end;
    background: #ddf4ff;
  }

  .message.sending {
    opacity: 0.55;
  }

  .meta {
    display: flex;
    gap: 0.6rem;
    font-size: 0.8rem;
    color: #57606a;
  }

  .sender {
    font-weight: 600;
  }

  /* 改行を、改行として示す(WS-18)。 */
  .body {
    margin: 0.15rem 0 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }

  .status {
    margin: 0.2rem 0 0;
    font-size: 0.8rem;
    color: #57606a;
  }

  .status[role='alert'] {
    color: #cf222e;
  }

  .actions {
    display: flex;
    gap: 0.4rem;
    margin-top: 0.3rem;
  }

  button {
    font: inherit;
    font-size: 0.85rem;
    padding: 0.15rem 0.6rem;
    border: 1px solid #8c959f;
    border-radius: 0.4rem;
    background: #fff;
    cursor: pointer;
  }
</style>
