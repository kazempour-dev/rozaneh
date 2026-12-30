import { useEffect, useState } from "react";

import { remember, remembered } from "./memory";

export const themes = ["system", "light", "dark"] as const;
export type Theme = (typeof themes)[number];

export function firstTheme(): Theme {
  return themes.find((theme) => theme === remembered("theme")) ?? "system";
}

export function applyTheme(theme: Theme) {
  if (theme === "system") delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = theme;
}

export function useTheme(): [Theme, (theme: Theme) => void] {
  const [theme, setTheme] = useState(firstTheme);
  useEffect(() => applyTheme(theme), [theme]);
  return [
    theme,
    (next) => {
      remember("theme", next);
      setTheme(next);
    },
  ];
}
