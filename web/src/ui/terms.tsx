import { createContext, type ReactNode, useContext, useEffect, useId, useMemo, useState } from "react";

import { type Key, useSpeech, type Values } from "../i18n";

/** Remembers which place on a page explains a technical word: the first one. */
class Places {
  private owners = new Map<string, string>();
  private listeners = new Set<() => void>();

  claim(term: string, place: string): boolean {
    if (!this.owners.has(term)) this.owners.set(term, place);
    return this.owners.get(term) === place;
  }

  release(term: string, place: string) {
    if (this.owners.get(term) !== place) return;
    this.owners.delete(term);
    for (const listener of this.listeners) listener();
  }

  watch(listener: () => void) {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }
}

const Context = createContext(new Places());

export function TermPage({ children }: { children: ReactNode }) {
  const places = useMemo(() => new Places(), []);
  return <Context value={places}>{children}</Context>;
}

export function Term({ id }: { id: string }) {
  const { t } = useSpeech();
  const places = useContext(Context);
  const place = useId();
  const [open, setOpen] = useState(false);
  const [first, setFirst] = useState(false);
  useEffect(() => {
    const claim = () => setFirst(places.claim(id, place));
    claim();
    const stop = places.watch(claim);
    return () => {
      stop();
      places.release(id, place);
    };
  }, [places, id, place]);

  const word = t(`term.${id}` as Key);
  if (!first) return <>{word}</>;
  return (
    <>
      <span className="word">
        {word}
        <button type="button" className="ask" aria-expanded={open} aria-controls={place} aria-label={t("term.ask", { word })} onClick={() => setOpen(!open)}>
          {t("term.mark")}
        </button>
      </span>
      <span id={place} className="meaning" hidden={!open}>
        {t(`term.${id}.is` as Key)}
      </span>
    </>
  );
}

/** A text in which [[port]] becomes the word with its explanation. */
export function Words({ k, values }: { k: Key; values?: Values }) {
  const { t } = useSpeech();
  return t(k, values)
    .split(/(\[\[\w+\]\])/)
    .map((part, i) => (part.startsWith("[[") ? <Term key={i} id={part.slice(2, -2)} /> : part));
}
