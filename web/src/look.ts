import { useSyncExternalStore } from "react";

import { remember, remembered } from "./memory";

export interface Look {
  theme: "system" | "light" | "dark";
  accent: "lapis" | "turquoise" | "violet";
  text: "normal" | "large";
  help: "short" | "full";
  steps: "shown" | "hidden";
}

/** What each person chooses for their own browser. The first value of each is the recommended one. */
export const looks: { [K in keyof Look]: readonly [Look[K], ...Look[K][]] } = {
  theme: ["system", "light", "dark"],
  accent: ["lapis", "turquoise", "violet"],
  text: ["normal", "large"],
  help: ["short", "full"],
  steps: ["shown", "hidden"],
};

const names = Object.keys(looks) as (keyof Look)[];
const listeners = new Set<() => void>();
let look = read();

function read(): Look {
  const saved = <K extends keyof Look>(name: K): Look[K] => looks[name].find((x) => x === remembered(name)) ?? looks[name][0];
  return { theme: saved("theme"), accent: saved("accent"), text: saved("text"), help: saved("help"), steps: saved("steps") };
}

/** The style sheet reads the choices from the root of the page. */
export function applyLook() {
  for (const name of names) document.documentElement.dataset[name] = look[name];
}

export function choose<K extends keyof Look>(name: K, value: Look[K]) {
  remember(name, value);
  look = { ...look, [name]: value };
  applyLook();
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export const useLook = () => useSyncExternalStore(subscribe, () => look);
