import type texts from "./fa.json";

export type Language = "fa" | "en";
export type Key = keyof typeof texts;

const loaders: Record<Language, () => Promise<{ default: Record<Key, string> }>> = {
  fa: () => import("./fa.json"),
  en: () => import("./en.json"),
};
const loaded: Partial<Record<Language, Record<Key, string>>> = {};

/** Fetches the texts of a language. Nobody downloads the language they do not read. */
export async function load(language: Language): Promise<void> {
  loaded[language] ??= (await loaders[language]()).default;
}

/** The texts of a language that has been loaded. */
export function textsOf(language: Language): Record<Key, string> {
  const texts = loaded[language];
  if (!texts) throw new Error(`${language} is not loaded`);
  return texts;
}
