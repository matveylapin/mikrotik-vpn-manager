import en from "./locales/en.json";
import ru from "./locales/ru.json";

export const translations = { en, ru } satisfies Record<string, typeof en>;
type Language = keyof typeof translations;
type Messages = typeof en;

export function initialLanguage(): Language {
  const saved = localStorage.getItem("vpm.language");

  if (saved === "en" || saved === "ru") {
    return saved;
  }

  return navigator.language.toLowerCase().startsWith("ru") ? "ru" : "en";
}

export function reason(value: string, t: Messages) {
  for (const code of ["manual", "scheduled", "rollback"] as const) {
    if (value === code || value === ru[code]) {
      return t[code];
    }
  }

  return value;
}

export function localize(value: string, t: Messages) {
  const text = value.trim();
  const [code, ...details] = text.split(": ");

  if (!Object.hasOwn(t, code)) {
    return t.request_failed + " · " + text;
  }

  return [t[code as keyof Messages], ...details].join(": ");
}

export function subnetCount(count: number, lang: Language) {
  const form = new Intl.PluralRules(lang).select(count);
  const terms = translations[lang].subnets;

  return (
    count +
    " " +
    (form === "one" ? terms.one : form === "few" ? terms.few : terms.other)
  );
}

export function interval(hours: number, lang: Language) {
  return translations[lang].interval.replace("{hours}", String(hours));
}
