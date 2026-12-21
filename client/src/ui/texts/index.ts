// 表示言語ごとの、画面の文言の対応表。

import type { Language, RejectReason } from '../../chat/types';
import { en } from './en';
import { ja } from './ja';
import type { RejectText, Texts } from './types';

export type { Texts } from './types';

export const textsByLanguage: Record<Language, Texts> = { ja, en };

// 送信の拒否の理由から、文言を区別する理由を返す。本文の3つと、上限の超過のほかは、other とする。
export function rejectText(reason: RejectReason | undefined): RejectText {
  switch (reason) {
    case 'body_empty':
    case 'body_too_long':
    case 'body_invalid_char':
    case 'rate_limited':
      return reason;
    default:
      return 'other';
  }
}
