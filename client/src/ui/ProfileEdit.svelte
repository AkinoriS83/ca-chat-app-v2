<script lang="ts">
  // プロフィールの編集の欄。チャットの画面の、ログインした利用者の中に置き、開いて使う。
  import type { Field, Profile, ProfileEditError, ProfileEditStep } from '../chat/types';
  import type { Texts } from './texts';

  let {
    t,
    me,
    step,
    pending,
    saving,
    error,
    invalidFields,
    onopen,
    onclose,
    onsubmit,
  }: {
    t: Texts;
    me: Profile | undefined; // 今の、本人のプロフィール
    step: ProfileEditStep;
    pending: boolean; // 画面の操作(ほかの操作を含む)の完了を、待っている
    saving: boolean; // 編集の完了を、待っている
    error: ProfileEditError | null;
    invalidFields: Field[];
    onopen: () => void;
    onclose: () => void;
    onsubmit: (handle: string, displayName: string) => void;
  } = $props();

  // 入力中の値は、この部品だけが持つ。
  let handle = $state('');
  let displayName = $state('');

  // 今のプロフィールを入れるのは、開く操作の、1度だけである。$effect で入れない。
  // 配信などで、プロフィールや、ほかの状態が替わるたびに、入力中の値を、上書きしうるためである(PF-09)。
  function open() {
    handle = me?.handle ?? '';
    displayName = me?.displayName ?? '';
    onopen();
  }

  function submit(event: SubmitEvent) {
    event.preventDefault();
    onsubmit(handle, displayName);
  }
</script>

{#if step === 'closed'}
  <button type="button" onclick={open}>{t.profileEdit.open}</button>
{:else}
  <section aria-labelledby="profile-edit-heading">
    <h3 id="profile-edit-heading">{t.profileEdit.heading}</h3>
    {#if step === 'saved'}
      <p role="status">{t.profileEdit.saved}</p>
    {:else}
      <form onsubmit={submit}>
        <label>
          {t.registration.handle}
          <input type="text" autocomplete="off" bind:value={handle} />
        </label>
        {#if invalidFields.includes('handle')}
          <p role="alert">{t.fieldError.handle}</p>
        {/if}
        <label>
          {t.registration.displayName}
          <input type="text" autocomplete="off" bind:value={displayName} />
        </label>
        {#if invalidFields.includes('displayName')}
          <p role="alert">{t.fieldError.displayName}</p>
        {/if}
        {#if error && !(error === 'input_invalid' && invalidFields.length > 0)}
          <p role="alert">{t.formError[error]}</p>
        {/if}
        <button type="submit" disabled={pending}>{t.profileEdit.submit}</button>
      </form>
    {/if}
    <button type="button" class="close" disabled={saving} onclick={onclose}>{t.profileEdit.close}</button>
  </section>
{/if}

<style>
  h3 {
    font-size: 0.95rem;
    margin: 0.75rem 0 0.5rem;
  }

  .close {
    margin-top: 0.5rem;
  }
</style>
