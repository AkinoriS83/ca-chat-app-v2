// 画面の操作が、完了しなかった理由の、文言。日本語だけであり、差し替える仕組みは、ない。

import type { Field, FormError } from '../chat/types';

export function formErrorText(error: FormError): string {
  switch (error) {
    case 'contact_invalid':
      return 'メールアドレスの形式が、正しくありません';
    case 'rate_limited':
      return '回数の上限を超えました。時間を置いて、もう一度お試しください';
    case 'input_invalid':
      return '入力に、正しくない項目があります';
    case 'handle_taken':
      return 'この識別名は、使われています。別の識別名を入力してください';
    case 'login_failed':
      return 'メールアドレスか、パスワードが違います';
    case 'partner_not_found':
      return '利用者が、見つかりません';
    case 'partner_is_self':
      return '自分自身は、相手にできません';
    case 'unavailable':
      return UNAVAILABLE_TEXT;
  }
}

export const UNAVAILABLE_TEXT = '操作できませんでした。もう一度お試しください';

export function fieldErrorText(field: Field): string {
  switch (field) {
    case 'handle':
      return '識別名は、3〜20文字の、英字の小文字、数字、「_」で入力してください';
    case 'displayName':
      return '表示名は、1〜30文字で入力してください。改行などの、使えない文字は、含められません';
    case 'secret':
      return 'パスワードは、10〜128文字の、半角の英字、数字、記号で入力してください';
  }
}
