<script lang="ts">
  // 登録の入力の画面。案内の行き先から開く。
  import type { Field, FormError, RegistrationStep } from '../chat/types';
  import { fieldErrorText, formErrorText } from './texts';

  let {
    step,
    pending,
    error,
    invalidFields,
    oncomplete,
    ontologin,
  }: {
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
  <h2 id="registration-heading">登録</h2>
  {#if step === 'completed'}
    <p role="status">登録が完了しました。ログインしてください</p>
    <button type="button" onclick={ontologin}>ログインの画面へ</button>
  {:else if step === 'invalid'}
    <p role="alert">
      この案内は、使えません。もう一度、登録を申し込んでください。登録を済ませている場合は、ログインできます
    </p>
    <button type="button" onclick={ontologin}>ログインの画面へ</button>
  {:else}
    <form onsubmit={submit}>
      <label>
        識別名
        <input type="text" autocomplete="off" bind:value={handle} />
      </label>
      {#if invalidFields.includes('handle')}
        <p role="alert">{fieldErrorText('handle')}</p>
      {/if}
      <label>
        表示名
        <input type="text" autocomplete="off" bind:value={displayName} />
      </label>
      {#if invalidFields.includes('displayName')}
        <p role="alert">{fieldErrorText('displayName')}</p>
      {/if}
      <label>
        パスワード
        <!-- 入力した文字を、隠す -->
        <input type="password" autocomplete="new-password" bind:value={secret} />
      </label>
      {#if invalidFields.includes('secret')}
        <p role="alert">{fieldErrorText('secret')}</p>
      {/if}
      {#if error && !(error === 'input_invalid' && invalidFields.length > 0)}
        <p role="alert">{formErrorText(error)}</p>
      {/if}
      <button type="submit" disabled={pending}>登録する</button>
    </form>
  {/if}
</section>
