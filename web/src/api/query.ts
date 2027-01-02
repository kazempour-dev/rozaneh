import { useCallback, useEffect, useRef, useState } from "react";

import type { Refusal } from "./client";

export interface Query<T> {
  data: T | undefined;
  error: Refusal | undefined;
  reload: () => Promise<void>;
}

const answers = new Map<string, unknown>();

/** Nothing of an account stays behind when it signs out. */
export function forgetAnswers() {
  answers.clear();
}

interface Options {
  /** Asks again after every pause, in milliseconds. */
  pause?: number;
  /**
   * With a name, the last answer shows at once while the new one is on its way.
   * Not for forms: they would start with old values.
   */
  name?: string;
}

/** Asks the server something. The question must be stable. */
export function useQuery<T>(question: () => Promise<T>, { pause = 0, name }: Options = {}): Query<T> {
  const [data, setData] = useState<T | undefined>(() => (name ? (answers.get(name) as T | undefined) : undefined));
  const [error, setError] = useState<Refusal>();
  const turn = useRef(0);

  const reload = useCallback(async () => {
    const mine = ++turn.current;
    try {
      const answer = await question();
      if (mine === turn.current) {
        if (name) answers.set(name, answer);
        setData(answer);
        setError(undefined);
      }
    } catch (problem) {
      if (mine === turn.current) setError(problem as Refusal);
    }
  }, [question, name]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- The state changes after the answer only.
    void reload();
    const timer = pause > 0 ? setInterval(() => document.hidden || void reload(), pause) : undefined;
    const turns = turn;
    return () => {
      turns.current++;
      clearInterval(timer);
    };
  }, [reload, pause]);

  return { data, error, reload };
}
