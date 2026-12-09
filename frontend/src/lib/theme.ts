// The theme the app wears: the system's, or light or dark whatever the
// system says. A choice of the view, so it lives in the webview and not in
// ethertimes.json, and every window of the app reads the same, see
// app.css.
export type Theme = "system" | "light" | "dark";

const KEY = "theme";

export function readTheme(): Theme {
  try {
    const t = localStorage.getItem(KEY);
    return t === "light" || t === "dark" ? t : "system";
  } catch {
    return "system";
  }
}

// wear puts the theme on the page, before anything is drawn in it.
export function wear(theme: Theme = readTheme()) {
  if (theme === "system") delete document.documentElement.dataset.theme;
  else document.documentElement.dataset.theme = theme;
}

export function setTheme(theme: Theme) {
  try {
    localStorage.setItem(KEY, theme);
  } catch {
    // A webview without storage wears it until it closes.
  }
  wear(theme);
}

// The other window of the app wears a theme picked in this one at once.
export function followTheme(): () => void {
  const heard = (e: StorageEvent) => {
    if (e.key === KEY) wear();
  };
  window.addEventListener("storage", heard);
  return () => window.removeEventListener("storage", heard);
}
