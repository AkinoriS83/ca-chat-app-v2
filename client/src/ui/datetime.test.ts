import { afterEach, describe, expect, it, vi } from 'vitest';
import { formatDateTime } from './datetime';

// 時刻の基準は、環境変数 TZ を替えて、替える。
const setTimeZone = (tz: string) => vi.stubEnv('TZ', tz);

afterEach(() => {
  vi.unstubAllEnvs();
});

// AM、PM の前の空白は、種類を問わない(ML-D4)。比べる前に、空白を、半角の空白に揃える。
const normalize = (s: string) => s.replace(/\s/gu, ' ');

describe('ML-11: 日時の表記', () => {
  it.each([
    // 協定世界時、日本標準時での、日本語、英語
    ['2026-01-05T00:03:00Z', '2026/01/05 09:03', 'Jan 5, 2026, 9:03 AM'],
    ['2026-12-16T05:05:00Z', '2026/12/16 14:05', 'Dec 16, 2026, 2:05 PM'],
    ['2026-12-15T15:00:00Z', '2026/12/16 00:00', 'Dec 16, 2026, 12:00 AM'],
    ['2026-12-16T03:00:00Z', '2026/12/16 12:00', 'Dec 16, 2026, 12:00 PM'],
  ])('時刻の基準が日本標準時の端末で、%s', (value, ja, en) => {
    setTimeZone('Asia/Tokyo');
    expect(formatDateTime(value, 'ja')).toBe(ja);
    expect(normalize(formatDateTime(value, 'en'))).toBe(en);
  });

  it('時刻の基準は、表示言語ではなく、端末の設定に従う', () => {
    setTimeZone('UTC');
    expect(formatDateTime('2026-01-05T00:03:00Z', 'ja')).toBe('2026/01/05 00:03');
    expect(normalize(formatDateTime('2026-01-05T00:03:00Z', 'en'))).toBe('Jan 5, 2026, 12:03 AM');
    setTimeZone('America/New_York');
    expect(formatDateTime('2026-01-05T00:03:00Z', 'ja')).toBe('2026/01/04 19:03');
    expect(normalize(formatDateTime('2026-01-05T00:03:00Z', 'en'))).toBe('Jan 4, 2026, 7:03 PM');
  });

  it('読めない値は、空を示す', () => {
    expect(formatDateTime('not a date', 'ja')).toBe('');
    expect(formatDateTime('not a date', 'en')).toBe('');
  });
});
