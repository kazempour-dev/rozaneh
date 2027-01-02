import { createContext, type ReactNode, useContext, useEffect, useMemo, useState } from "react";

import { remember, remembered } from "../memory";
import { type Key, type Language, load, textsOf } from "./load";

export type { Key, Language };
export type Values = Record<string, string | number>;

interface Speech {
  language: Language;
  switchTo: (language: Language) => void;
  /** Returns a text with its values. Numbers get the digits of the language. */
  t: (key: Key, values?: Values) => string;
  number: (n: number, options?: Intl.NumberFormatOptions) => string;
  date: (moment: string | Date, withTime?: boolean) => string;
  /** How long a moment is over, and its date after a week. */
  ago: (moment: string) => string;
  /** The text for a code of the server, or a fallback for codes that a newer server may know. */
  known: (prefix: string, code: string, fallback: Key) => string;
  size: (bytes: number) => string;
}

const Context = createContext<Speech | null>(null);

export function firstLanguage(): Language {
  const saved = remembered("language");
  if (saved === "fa" || saved === "en") return saved;
  return navigator.language.startsWith("en") ? "en" : "fa";
}

const units = ["unit.kb", "unit.mb", "unit.gb", "unit.tb"] as const;

function speak(language: Language, switchTo: (language: Language) => void): Speech {
  const texts = textsOf(language);
  const locale = language === "fa" ? "fa-IR" : "en-GB";
  const number: Speech["number"] = (n, options) => new Intl.NumberFormat(locale, options).format(n);
  const t: Speech["t"] = (key, values = {}) =>
    texts[key].replace(/\{(\w+)\}/g, (_, name: string) => {
      const value = values[name] ?? "";
      return typeof value === "number" ? number(value) : value;
    });
  const date: Speech["date"] = (moment, withTime = false) =>
    new Intl.DateTimeFormat(locale, withTime ? { dateStyle: "medium", timeStyle: "short" } : { dateStyle: "medium" }).format(new Date(moment));
  return {
    language,
    switchTo,
    t,
    number,
    date,
    ago: (moment) => {
      const minutes = Math.max(0, Math.floor((Date.now() - new Date(moment).getTime()) / 60000));
      const relative = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
      if (minutes < 60) return relative.format(-minutes, "minute");
      if (minutes < 24 * 60) return relative.format(-Math.floor(minutes / 60), "hour");
      if (minutes < 7 * 24 * 60) return relative.format(-Math.floor(minutes / 60 / 24), "day");
      return date(moment);
    },
    known: (prefix, code, fallback) => {
      const key = `${prefix}.${code}`;
      return key in texts ? t(key as Key) : t(fallback);
    },
    size: (bytes) => {
      let n = bytes / 1024;
      let unit = 0;
      while (n >= 1000 && unit < units.length - 1) {
        n /= 1024;
        unit++;
      }
      return t(units[unit] as Key, { n: number(n, { maximumFractionDigits: n < 10 ? 1 : 0 }) });
    },
  };
}

export function Languages({ children }: { children: ReactNode }) {
  const [language, setLanguage] = useState(firstLanguage);
  const speech = useMemo(
    () =>
      speak(language, (next) => {
        remember("language", next);
        void load(next).then(() => setLanguage(next));
      }),
    [language],
  );
  useEffect(() => {
    document.documentElement.lang = language;
    document.documentElement.dir = language === "fa" ? "rtl" : "ltr";
  }, [language]);
  return <Context value={speech}>{children}</Context>;
}

export function useSpeech(): Speech {
  const speech = useContext(Context);
  if (!speech) throw new Error("no language");
  return speech;
}
