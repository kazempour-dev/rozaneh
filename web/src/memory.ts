/** Small choices of this browser, such as its language. Private windows may refuse to store them. */
export function remembered(name: string): string | null {
  try {
    return localStorage.getItem(name);
  } catch {
    return null;
  }
}

export function remember(name: string, value: string) {
  try {
    localStorage.setItem(name, value);
  } catch {
    // The choice then lasts until the page closes.
  }
}
