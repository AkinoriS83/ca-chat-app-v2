<script lang="ts">
  // 会話の一覧。会話ごとに、相手の表示名、識別名、プレゼンスを、1つのボタンで示す。表示名は、文字として示す機能だけで示す(CL-22)。
  import type { ChatState, Conversation } from '../chat/types';
  import PresenceStatus from './PresenceStatus.svelte';
  import type { Texts } from './texts';

  let {
    t,
    conversations,
    profiles,
    status,
    more,
    presence,
    currentPartnerId,
    openDisabled,
    onopen,
    onretry,
    onmore,
  }: {
    t: Texts;
    conversations: Conversation[];
    profiles: ChatState['profiles'];
    status: ChatState['conversationList'];
    more: ChatState['moreConversations'];
    presence: ChatState['presence'];
    currentPartnerId: string | null; // 開いている会話の相手
    openDisabled: boolean; // 会話を開けない(ログアウトの完了を待つ間)
    onopen: (partnerId: string) => void;
    onretry: () => void;
    onmore: () => void;
  } = $props();
</script>

<section aria-labelledby="conversations-heading" class="conversations">
  <h2 id="conversations-heading">{t.conversations.heading}</h2>
  {#if status === 'loading'}
    <p>{t.loading}</p>
  {:else if status === 'failed'}
    <p role="alert">{t.conversations.failed}</p>
    <button type="button" onclick={onretry}>{t.tryAgain}</button>
  {:else if status === 'loaded' && conversations.length === 0}
    <p>{t.conversations.empty}</p>
  {/if}

  {#if conversations.length > 0}
    <ul aria-label={t.conversations.heading}>
      {#each conversations as conversation (conversation.partnerId)}
        {@const partner = profiles[conversation.partnerId]}
        <li>
          <button
            type="button"
            class="conversation"
            aria-current={conversation.partnerId === currentPartnerId ? 'true' : undefined}
            disabled={openDisabled}
            onclick={() => onopen(conversation.partnerId)}
          >
            <span class="display-name">{partner?.displayName}</span>
            <span class="handle">{partner?.handle}</span>
            <PresenceStatus {t} online={presence[conversation.partnerId]} />
          </button>
        </li>
      {/each}
    </ul>
  {/if}

  <!-- 待つ間は、ボタンを取り除かずに、押せなくする。操作した箇所の位置を、動かさないためである。 -->
  {#if more !== 'none'}
    <button type="button" class="more" disabled={more === 'loading'} onclick={onmore}>{t.conversations.more}</button>
    {#if more === 'failed'}
      <p role="alert">{t.conversations.moreFailed}</p>
    {/if}
  {/if}
</section>

<style>
  ul {
    list-style: none;
    margin: 0 0 0.5rem;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
  }

  .conversation {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    width: 100%;
    text-align: left;
    overflow-wrap: anywhere;
  }

  /* 開いている会話を、見分けられるように示す。 */
  .conversation[aria-current='true'] {
    border-color: #0969da;
    background: #ddf4ff;
    box-shadow: inset 3px 0 0 #0969da;
  }

  .display-name {
    font-weight: 600;
  }

  .handle {
    font-size: 0.85rem;
    color: #57606a;
  }

  /* 幅が足りない画面では、一覧の高さに、上限を置き、一覧の中で送る。 */
  @media (max-width: 47.99rem) {
    ul {
      max-height: 16rem;
      overflow-y: auto;
    }
  }
</style>
