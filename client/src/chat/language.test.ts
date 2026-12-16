// 表示言語のテスト。ブラウザの機能を、偽の関数に替える。

import { describe, expect, it } from 'vitest';
import { DisplayLanguage, type LanguageDeps } from './language';
import type { Language } from './types';

// 偽のブラウザ。保つ場所は、同じブラウザのタブの間で共有され、保ったタブのほかのタブに、変化が届く。
class FakeBrowser {
  stored: string | null = null;
  preferred: readonly string[] | Error = ['ja-JP'];
  loadFails = false;
  saveFails = false;
  private readonly tabs: { listener: () => void; deps: LanguageDeps }[] = [];

  // 1つのタブの、ブラウザの機能を返す。
  tab(): LanguageDeps {
    const entry: { listener: () => void; deps: LanguageDeps } = {
      listener: () => {},
      deps: {
        preferred: () => {
          if (this.preferred instanceof Error) throw this.preferred;
          return this.preferred;
        },
        load: () => {
          if (this.loadFails) throw new Error('読めない');
          return this.stored;
        },
        save: (language: Language) => {
          if (this.saveFails) throw new Error('保てない');
          this.stored = language;
          this.notify(entry);
        },
        onSavedElsewhere: (listener) => {
          entry.listener = listener;
        },
      },
    };
    this.tabs.push(entry);
    return entry.deps;
  }

  // 保ったタブのほかのタブに、変化を伝える。
  notify(from?: { deps: LanguageDeps }): void {
    for (const t of this.tabs) if (t !== from) t.listener();
  }
}

describe('ML-01: 選ぶと、替わる', () => {
  it('選ぶと、表示言語が替わり、購読する側に届く。今と同じ言語では、届かない', () => {
    const browser = new FakeBrowser();
    const lang = new DisplayLanguage(browser.tab());
    const got: Language[] = [];
    lang.subscribe((l) => got.push(l));
    expect(lang.get()).toBe('ja');
    lang.choose('en');
    expect(lang.get()).toBe('en');
    lang.choose('en');
    lang.choose('ja');
    expect(got).toEqual(['en', 'ja']);
  });

  it('購読をやめると、届かない', () => {
    const lang = new DisplayLanguage(new FakeBrowser().tab());
    const got: Language[] = [];
    const unsubscribe = lang.subscribe((l) => got.push(l));
    unsubscribe();
    lang.choose('en');
    expect(got).toEqual([]);
  });
});

describe('ML-02: 選んだ表示言語は、保たれる', () => {
  it('選ぶと、保ち、次に開いたタブでは、ブラウザの言語の設定より優先される', () => {
    const browser = new FakeBrowser();
    new DisplayLanguage(browser.tab()).choose('en');
    expect(browser.stored).toBe('en');
    expect(new DisplayLanguage(browser.tab()).get()).toBe('en');
    browser.preferred = ['ja'];
    expect(new DisplayLanguage(browser.tab()).get()).toBe('en');
  });

  it('今と同じ言語を選んでも、保つ。ブラウザの言語の設定から決めたものは、保たない', () => {
    const browser = new FakeBrowser();
    const lang = new DisplayLanguage(browser.tab());
    expect(lang.get()).toBe('ja');
    expect(browser.stored).toBeNull();
    lang.choose('ja');
    expect(browser.stored).toBe('ja');
  });
});

describe('ML-03: 選んでいない場合は、ブラウザの言語の設定から決まる', () => {
  it.each<[readonly string[], Language]>([
    [['ja-JP'], 'ja'],
    [['JA'], 'ja'],
    [['fr', 'ja', 'en'], 'ja'],
    [['enm', 'ja'], 'ja'],
    [['en-GB', 'ja'], 'en'],
    [['jam', 'en'], 'en'],
    [['fr'], 'en'],
    [[], 'en'],
  ])('%j は、%s', (preferred, want) => {
    const browser = new FakeBrowser();
    browser.preferred = preferred;
    expect(new DisplayLanguage(browser.tab()).get()).toBe(want);
  });

  it('設定を得られない場合は、英語', () => {
    const browser = new FakeBrowser();
    browser.preferred = new Error('得られない');
    expect(new DisplayLanguage(browser.tab()).get()).toBe('en');
  });
});

describe('ML-04: 保っていた値が、対応する言語でない場合', () => {
  it.each(['fr', 'JA', 'ja-JP', ''])('%j は、選んでいないものとして決まり、その後に選んだ値が、保たれる', (stored) => {
    const browser = new FakeBrowser();
    browser.stored = stored;
    browser.preferred = ['ja'];
    const lang = new DisplayLanguage(browser.tab());
    expect(lang.get()).toBe('ja');
    lang.choose('en');
    expect(browser.stored).toBe('en');
    expect(new DisplayLanguage(browser.tab()).get()).toBe('en');
  });

  it('読み出しに失敗した場合も、選んでいないものとして決まる', () => {
    const browser = new FakeBrowser();
    browser.stored = 'en';
    browser.preferred = ['ja'];
    browser.loadFails = true;
    expect(new DisplayLanguage(browser.tab()).get()).toBe('ja');
  });
});

describe('ML-05: ほかのタブへの反映', () => {
  it('一方のタブで選ぶと、もう一方のタブも替わる。順に選ぶと、後に選んだ言語に揃う', () => {
    const browser = new FakeBrowser();
    const first = new DisplayLanguage(browser.tab());
    const second = new DisplayLanguage(browser.tab());
    const got: Language[] = [];
    second.subscribe((l) => got.push(l));
    first.choose('en');
    expect(second.get()).toBe('en');
    second.choose('ja');
    expect(first.get()).toBe('ja');
    expect(second.get()).toBe('ja');
    expect(got).toEqual(['en', 'ja']);
  });

  it('届いた時点で、保っている値を読み直す', () => {
    const browser = new FakeBrowser();
    const first = new DisplayLanguage(browser.tab());
    // 古い変化が、遅れて届いても、残っている値に揃う。
    browser.stored = 'en';
    browser.notify();
    expect(first.get()).toBe('en');
  });

  it.each([null, 'fr'])('保っている値が %j になった場合は、変わらない', (stored) => {
    const browser = new FakeBrowser();
    const tab = new DisplayLanguage(browser.tab());
    tab.choose('en');
    browser.stored = stored;
    browser.notify();
    expect(tab.get()).toBe('en');
  });

  it('読み直しに失敗した場合は、変わらない', () => {
    const browser = new FakeBrowser();
    const tab = new DisplayLanguage(browser.tab());
    browser.stored = 'en';
    browser.loadFails = true;
    browser.notify();
    expect(tab.get()).toBe('ja');
  });
});

describe('ML-07: 保てない場合', () => {
  it('保つことに失敗しても、選んだタブの表示言語は、替わる。ほかのタブは、変わらない', () => {
    const browser = new FakeBrowser();
    const first = new DisplayLanguage(browser.tab());
    const second = new DisplayLanguage(browser.tab());
    browser.saveFails = true;
    expect(() => first.choose('en')).not.toThrow();
    expect(first.get()).toBe('en');
    expect(second.get()).toBe('ja');
    expect(browser.stored).toBeNull();
  });
});
