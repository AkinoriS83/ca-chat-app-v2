<script lang="ts">
  // 登録の入力の画面。案内の行き先から開く。
  import type { Field, FormError, RegistrationStep } from '../chat/types';
  import type { Texts } from './texts';

  let {
    t,
    step,
    pending,
    error,
    invalidFields,
    oncomplete,
    ontologin,
  }: {
    t: Texts;
    step: RegistrationStep;
    pending: boolean;
    error: FormError | null;
    invalidFields: Field[];
    oncomplete: (handle: string, displayName: string, secret: string) => void;
    // ログインの画面へ移る(断片のない場所の、読み込み直し)。
    ontologin: () => void;
  } = $props();

  let handle = $state('');
  let displayName = $state('');
  let secret = $state('');

  function submit(event: SubmitEvent) {
    event.preventDefault();
    oncomplete(handle, displayName, secret);
  }
</script>

<section aria-labelledby="registration-heading">
  <h2 id="registration-heading">{t.registration.heading}</h2>
  {#if step === 'completed'}
    <p role="status">{t.registration.completed}</p>
    <button type="button" onclick={ontologin}>{t.registration.toLogin}</button>
  {:else if step === 'invalid'}
    <p role="alert">{t.registration.invalid}</p>
    <button type="button" onclick={ontologin}>{t.registration.toLogin}</button>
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
      <label>
        {t.registration.secret}
        <!-- 入力した文字を、隠す -->
        <input type="password" autocomplete="new-password" bind:value={secret} />
      </label>
      {#if invalidFields.includes('secret')}
        <p role="alert">{t.fieldError.secret}</p>
      {/if}
      {#if error && !(error === 'input_invalid' && invalidFields.length > 0)}
        <p role="alert">{t.formError[error]}</p>
      {/if}
      <button type="submit" disabled={pending}>{t.registration.submit}</button>
    </form>
  {/if}
</section>
