// 日時の表記(ML-D4)。年月日と、時、分を、ブラウザの時刻の基準で示す(WS-D3)。表示言語では、時刻の基準を替えない。

import type { Language } from '../chat/types';

const options: Record<Language, [locale: string, Intl.DateTimeFormatOptions]> = {
  // 2026/01/05 09:03。時は、24時間制(00〜23)。
  ja: [
    'ja-JP',
    { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' },
  ],
  // Jan 5, 2026, 9:03 AM。時は、12時間制(1〜12)。
  en: [
    'en-US',
    { year: 'numeric', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit', hourCycle: 'h12' },
  ],
};

// formatDateTime は、協定世界時の、RFC 3339 の形の日時を、表示言語の形で返す。読めない場合は、空を返す。
// 書式は、呼ぶたびに作る。作った時点の時刻の基準が、書式に残るためである。
export function formatDateTime(value: string, language: Language): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  const [locale, opts] = options[language];
  return new Intl.DateTimeFormat(locale, opts).format(date);
}
