<script lang="ts">
  // メッセージの一覧。完了したメッセージを、会話の順序で示し、その後に、完了を待っている送信を示す。
  import type { ChatState, Message, Outgoing, Profile, RejectReason } from '../chat/types';

  let {
    me,
    partner,
    history,
    messages,
    outgoing,
    onretry,
    ondismiss,
  }: {
    me: Profile;
    partner: Profile;
    history: ChatState['history'];
    messages: Message[];
    outgoing: Outgoing[];
    onretry: (sendId: string) => void;
    ondismiss: (sendId: string) => void;
  } = $props();

  // 送信の日時は、年月日と、時、分を、ブラウザの時刻の基準で示す(WS-D3)。
  const dateFormat = new Intl.DateTimeFormat('ja-JP', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });

  function formatSentAt(sentAt: string): string {
    const date = new Date(sentAt);
    return Number.isNaN(date.getTime()) ? '' : dateFormat.format(date);
  }

  // 送信者の表示名は、本人と、相手のプロフィールから引く。1on1会話の送信者は、どちらかである。
  function displayName(userId: string): string {
    if (userId === me.id) return me.displayName;
    return userId === partner.id ? partner.displayName : '';
  }

  function reasonText(reason: RejectReason | undefined): string {
    switch (reason) {
      case 'body_too_long':
        return '本文が、長さの上限(4,000文字)を超えています';
      case 'body_empty':
        return '本文が、空です';
      case 'body_invalid_char':
        return '本文に、使えない文字が含まれています';
      default:
        return '送信が、拒否されました';
    }
  }
</script>

{#if history === 'failed'}
  <p role="alert">履歴を取得できませんでした。会話を開き直してください</p>
{:else if history === 'loading' && messages.length === 0 && outgoing.length === 0}
  <p>読み込んでいます</p>
{:else if history === 'loaded' && messages.length === 0 && outgoing.length === 0}
  <p>メッセージは、まだありません</p>
{/if}

<ol aria-label="メッセージ">
  {#each messages as message (message.position)}
    <li class="message" class:mine={message.senderId === me.id} data-position={message.position}>
      <div class="meta">
        <span class="sender">{displayName(message.senderId)}</span>
        <time datetime={message.sentAt}>{formatSentAt(message.sentAt)}</time>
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
        <p class="status">送信中</p>
      {:else}
        <p class="status" role="alert">
          送信できませんでした{#if item.status === 'rejected'}:{reasonText(item.reason)}{/if}
        </p>
        <div class="actions">
          {#if item.status === 'failed'}
            <button type="button" onclick={() => onretry(item.sendId)}>送り直す</button>
          {/if}
          <button type="button" onclick={() => ondismiss(item.sendId)}>消す</button>
        </div>
      {/if}
    </li>
  {/each}
</ol>

<style>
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
