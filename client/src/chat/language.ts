// 表示言語を、決める・保つ・反映する(UC-36、R-7)。
// ブラウザの機能(言語の設定、端末で保つ場所、ほかのタブの変化)は、起動が、関数で渡す。
// Chat と Transport を、受け取らない。選ぶ操作が、会話の状態、完了を待っている送信、サーバーへの要求に、及ばないようにするためである。

import type { Language } from './types';

export type LanguageDeps = {
  // ブラウザの言語の設定(優先の順)。失敗(例外)しうる。
  preferred: () => readonly string[];
  // 端末で保っている値。なければ、null。失敗(例外)しうる。
  load: () => string | null;
  // 端末で保つ。失敗(例外)しうる。
  save: (language: Language) => void;
  // ほかのタブが、保つ値を変えたことを、受ける。
  onSavedElsewhere: (listener: () => void) => void;
};

type Listener = (language: Language) => void;

// 決められない場合の言語(ML-D1)。
const FALLBACK: Language = 'en';

// languageFromPreferences は、ブラウザの言語の設定から、表示言語を決める(ML-D1)。
// 優先の順に見て、最初の「-」より前の部分が、ja か en に当たる、最初のものとする。大文字と小文字は、区別しない。
export function languageFromPreferences(preferred: readonly string[]): Language {
  for (const tag of preferred) {
    const primary = tag.split('-')[0]?.toLowerCase();
    if (primary === 'ja' || primary === 'en') return primary;
  }
  return FALLBACK;
}

// parseSaved は、保っていた値が、対応する言語と、完全に一致する場合にだけ、言語を返す。
function parseSaved(value: string | null): Language | null {
  return value === 'ja' || value === 'en' ? value : null;
}

export class DisplayLanguage {
  private current: Language;
  private readonly listeners = new Set<Listener>();

  constructor(private readonly deps: LanguageDeps) {
    // 選んだものがあれば、それとし、なければ、ブラウザの言語の設定から決める。決めたものは、保たない(ML-D1)。
    this.current = this.loadSaved() ?? this.fromPreferences();
    // ほかのタブで選ばれたら、保っている値を、読み直す。届いた値は、使わない。後から保った値より、古いことがあるためである。
    // 値がない、対応する言語でない、読めない場合は、今のままとする。
    deps.onSavedElsewhere(() => {
      const saved = this.loadSaved();
      if (saved !== null) this.set(saved);
    });
  }

  // 今の表示言語。
  get(): Language {
    return this.current;
  }

  // 表示言語を選ぶ。今と同じ言語でも、保つ。保つことに失敗しても、替える(示さない)。
  choose(language: Language): void {
    try {
      this.deps.save(language);
    } catch {
      // 保てなかったことは、示さない。このタブでは、選んだ表示言語で示す。
    }
    this.set(language);
  }

  // 表示言語が替わったことを受ける。戻り値は、受けることをやめる関数。
  subscribe(listener: Listener): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  private set(language: Language): void {
    if (language === this.current) return;
    this.current = language;
    for (const listener of this.listeners) listener(language);
  }

  private loadSaved(): Language | null {
    try {
      return parseSaved(this.deps.load());
    } catch {
      return null;
    }
  }

  private fromPreferences(): Language {
    try {
      return languageFromPreferences(this.deps.preferred());
    } catch {
      return FALLBACK;
    }
  }
}
