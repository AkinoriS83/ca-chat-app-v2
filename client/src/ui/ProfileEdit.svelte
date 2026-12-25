<script lang="ts">
  // プロフィールの編集の欄。チャットの画面の、ログインした利用者の中に置き、開いて使う。
  import { untrack } from 'svelte';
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
    me: Profile;
    step: ProfileEditStep;
    pending: boolean; // 画面の操作(ほかの操作を含む)の完了を、待っている
    saving: boolean; // 編集の完了を、待っている
    error: ProfileEditError | null;
    invalidFields: Field[];
    onopen: () => void;
    onclose: () => void;
    onsubmit: (handle: string, displayName: string) => void;
  } = $props();

  let displayName = $state('');
  let handle = $state('');

  // 入力欄は、入力を求め始めた時点の、本人のプロフィールで始める。その後は、プロフィールが替わっても、変えない(PF-09)。
  // step を、直に読むと、状態が変わるたびに、入力欄が戻る。値が替わったときにだけ動くように、$derived を挟む。
  const editing = $derived(step === 'input');
  $effect.pre(() => {
    if (!editing) return;
    untrack(() => {
      displayName = me.displayName;
      handle = me.handle;
    });
  });

  function submit(event: SubmitEvent) {
    event.preventDefault();
    onsubmit(handle, displayName);
  }
</script>

{#if step === 'closed'}
  <button type="button" onclick={onopen}>{t.profileEdit.open}</button>
{:else}
  <section aria-labelledby="profile-edit-heading">
    <h3 id="profile-edit-heading">{t.profileEdit.heading}</h3>
    {#if step === 'saved'}
      <p role="status">{t.profileEdit.saved}</p>
    {:else}
      <form onsubmit={submit}>
        <label>
          {t.registration.displayName}
          <input type="text" autocomplete="off" bind:value={displayName} />
        </label>
        {#if invalidFields.includes('displayName')}
          <p role="alert">{t.fieldError.displayName}</p>
        {/if}
        <label>
          {t.registration.handle}
          <input type="text" autocomplete="off" bind:value={handle} />
        </label>
        {#if invalidFields.includes('handle')}
          <p role="alert">{t.fieldError.handle}</p>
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
