import { describe, expect, it } from 'vitest';
import type { FormError, RejectReason } from '../../chat/types';
import { en } from './en';
import { rejectText, textsByLanguage } from './index';
import { ja } from './ja';
import type { Texts } from './types';

// 差し込む値の例。英字だけとし、差し込んだ値が、日本語の文字を持ち込まないようにする。
const SAMPLE = 'Alice';

// leaves は、対応表のすべての文言を、名前の経路とともに返す。値を差し込む文言は、例の値を差し込んだものとする。
function leaves(value: unknown, path = ''): [string, string][] {
  if (typeof value === 'string') return [[path, value]];
  if (typeof value === 'function') return [[path, (value as (v: string) => string)(SAMPLE)]];
  return Object.entries(value as Record<string, unknown>).flatMap(([k, v]) => leaves(v, path ? `${path}.${k}` : k));
}

const JAPANESE = /[\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Han}]/u;

describe('ML-08: 文言は、表示言語で書かれる', () => {
  it('英語の対応表の、すべての文言に、ひらがな、カタカナ、漢字がない', () => {
    for (const [path, text] of leaves(en)) {
      expect(text, path).not.toMatch(JAPANESE);
      expect(text.trim(), path).not.toBe('');
    }
  });

  it('日本語の対応表の、すべての文言に、ひらがな、カタカナ、漢字のどれかがある', () => {
    for (const [path, text] of leaves(ja)) {
      expect(text, path).toMatch(JAPANESE);
    }
  });

  it('2つの対応表の、文言の名前は、同じである', () => {
    expect(leaves(en).map(([p]) => p)).toEqual(leaves(ja).map(([p]) => p));
  });
});

describe('ML-09: 理由の区別と、文言の中の値', () => {
  const formErrors: FormError[] = [
    'contact_invalid',
    'rate_limited',
    'input_invalid',
    'handle_taken',
    'login_failed',
    'partner_not_found',
    'partner_is_self',
    'unavailable',
  ];

  it.each(Object.entries(textsByLanguage))('%s: 区別する理由の文言は、それぞれの中で、互いに異なる', (_, t: Texts) => {
    const distinct = (texts: string[]) => expect(new Set(texts).size).toBe(texts.length);
    distinct(formErrors.map((e) => t.formError[e]));
    distinct(Object.values(t.fieldError));
    distinct(Object.values(t.conversation.reject));
    // 送信の拒否は、本文の3つの理由と、そのほかを区別する。
    const reasons: RejectReason[] = ['body_empty', 'body_too_long', 'body_invalid_char', 'other'];
    distinct(reasons.map((r) => t.conversation.reject[rejectText(r)]));
  });

  it('送信の拒否の、本文の3つのほかの理由は、そのほかの文言を引く', () => {
    expect(rejectText('partner_is_self')).toBe('other');
    expect(rejectText('partner_not_found')).toBe('other');
    expect(rejectText(undefined)).toBe('other');
  });

  it('すべての文言で、含まれる数字の並びが、2つの言語で一致する', () => {
    const numbers = (text: string) => (text.replaceAll(',', '').match(/\d+/g) ?? []).sort();
    const enTexts = new Map(leaves(en));
    for (const [path, text] of leaves(ja)) {
      expect(numbers(enTexts.get(path) ?? ''), path).toEqual(numbers(text));
    }
  });
});
