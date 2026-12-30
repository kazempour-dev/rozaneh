import { createContext, type ReactNode, useCallback, useContext, useState } from "react";

import { Refusal } from "../api/client";
import { type Key, useSpeech, type Values } from "../i18n";

interface Notice {
  id: number;
  text: string;
  bad: boolean;
  action?: { label: string; run: () => void };
}

interface Voice {
  say: (key: Key, values?: Values, action?: { label: string; run: () => void }) => void;
  /** Tells what went wrong and what to do. */
  complain: (error: unknown) => void;
  /** Runs a step and tells about its failure. Returns whether it worked. */
  attempt: (step: () => Promise<unknown>) => Promise<boolean>;
}

const Context = createContext<Voice | null>(null);
const life = 5000;
const lifeWithAction = 9000;
let last = 0;

export function Notices({ children }: { children: ReactNode }) {
  const { t, known } = useSpeech();
  const [notices, setNotices] = useState<Notice[]>([]);

  const drop = useCallback((id: number) => setNotices((old) => old.filter((n) => n.id !== id)), []);
  const add = useCallback(
    (text: string, bad: boolean, action?: Notice["action"]) => {
      const id = ++last;
      setNotices((old) => [...old.filter((n) => n.text !== text).slice(-2), { id, text, bad, action }]);
      setTimeout(() => drop(id), action || bad ? lifeWithAction : life);
    },
    [drop],
  );
  const complain = useCallback<Voice["complain"]>((error) => add(explain(error, known), true), [add, known]);
  const say = useCallback<Voice["say"]>((key, values, action) => add(t(key, values), false, action), [add, t]);
  const attempt = useCallback<Voice["attempt"]>(
    async (step) => {
      try {
        await step();
        return true;
      } catch (error) {
        complain(error);
        return false;
      }
    },
    [complain],
  );

  return (
    <Context value={{ say, complain, attempt }}>
      {children}
      <div className="notices" role="status" aria-live="polite">
        {notices.map((n) => (
          <div key={n.id} className={n.bad ? "notice bad" : "notice"}>
            <span>{n.text}</span>
            {n.action && (
              <button
                type="button"
                className="link"
                onClick={() => {
                  drop(n.id);
                  n.action?.run();
                }}
              >
                {n.action.label}
              </button>
            )}
          </div>
        ))}
      </div>
    </Context>
  );
}

export function explain(error: unknown, known: (prefix: string, code: string, fallback: Key) => string): string {
  return known("error", error instanceof Refusal ? error.code : "internal", "error.internal");
}

export function useNotices(): Voice {
  const voice = useContext(Context);
  if (!voice) throw new Error("no notices");
  return voice;
}
