<script lang="ts">
  // 相手がオンラインかどうか。一覧の会話と、開いている会話が、同じ形で示す。
  // 状態を持たない相手(会話が成立していない相手など)には、何も示さない(PS-09)。
  // 印だけでは伝わらない利用者がいるため、文言で示し、印は、添えるだけとする。
  // 変化を、その都度、読み上げる道具へ知らせないため、知らせの領域(role="status" など)には、しない(PS-D4)。
  import type { Texts } from './texts';

  let { t, online }: { t: Texts; online: boolean | undefined } = $props();
</script>

{#if online !== undefined}
  <span class="presence">
    <span class="mark" class:online aria-hidden="true"></span>{online ? t.presence.online : t.presence.offline}
  </span>
{/if}

<style>
  .presence {
    font-size: 0.85rem;
    color: #57606a;
    white-space: nowrap;
  }

  /* オフラインは、中が空の輪、オンラインは、塗りつぶした円とする。色だけに依らずに、見分けられるようにするためである。 */
  .mark {
    display: inline-block;
    box-sizing: border-box;
    width: 0.6rem;
    height: 0.6rem;
    margin-right: 0.3rem;
    border: 2px solid #6e7781;
    border-radius: 50%;
  }

  .mark.online {
    border-color: #1a7f37;
    background: #1a7f37;
  }
</style>
